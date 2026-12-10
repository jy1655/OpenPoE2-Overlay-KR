package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	_ "modernc.org/sqlite"
	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
	"poe2filter/internal/trade"
)

const observationLimit = 200000

const observationSchema = `CREATE TABLE IF NOT EXISTS observations (
 listing_id TEXT PRIMARY KEY, league TEXT NOT NULL, host TEXT NOT NULL,
 class TEXT NOT NULL, base TEXT NOT NULL, ilvl INTEGER NOT NULL, rarity TEXT NOT NULL, identified INTEGER NOT NULL,
 stats TEXT NOT NULL, price_ex REAL NOT NULL, listed INTEGER NOT NULL, version TEXT NOT NULL);
 CREATE INDEX IF NOT EXISTS observation_cohort ON observations(host,league,class,rarity,ilvl);`

func (s *AppService) observationPath() string {
	return filepath.Join(s.meta.DataDir, "listing-observations.sqlite")
}

func observationHost(host string) string {
	return edition.ForListingHost(host).ObservationLabel()
}

func (s *AppService) observeListings(host, lang string, project func() []trade.Observation) {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	if !s.overlaySettings.ObserveListings {
		return
	}
	s.observationsMu.Lock()
	defer s.observationsMu.Unlock()
	rows := project()
	if len(rows) == 0 {
		return
	}
	var rates *prices.Snapshot
	if s.eng != nil {
		rates = s.eng.Prices()
	}
	if err := saveObservations(s.observationPath(), observationHost(host), s.meta.Version, lang, rows, rates, observationLimit); err != nil {
		log.Printf("local listing observations: %v", err)
	}
}

func saveObservations(path, host, version, lang string, rows []trade.Observation, rates *prices.Snapshot, limit int) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(observationSchema); err != nil {
		return err
	}
	insert, err := tx.Prepare(`INSERT INTO observations(listing_id,league,host,class,base,ilvl,rarity,identified,stats,price_ex,listed,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(listing_id) DO NOTHING`)
	if err != nil {
		return err
	}
	defer insert.Close()
	loc := overlay.LocaleByLang(lang)
	for _, o := range rows {
		o.Base, o.Class = loc.ObservationBase(o.Base, o.Class)
		o.Rarity = loc.TradeRarity(o.Rarity)
		if o.Class == "" || o.League == "" {
			continue
		}
		ex := o.Amount
		if o.Currency != "exalted" {
			if rates == nil || rates.League != o.League {
				continue
			}
			var ok bool
			ex, ok = rates.ToEx(o.Amount, o.Currency)
			if !ok {
				continue
			}
		}
		if ex <= 0 || math.IsInf(ex, 0) || math.IsNaN(ex) {
			continue
		}
		stats, err := json.Marshal(o.Stats)
		if err != nil {
			return err
		}
		if _, err = insert.Exec(o.ID, o.League, host, o.Class, o.Base, o.Level, o.Rarity, o.Identified, string(stats), ex, o.Listed, version); err != nil {
			return err
		}
	}
	var count int
	if err = tx.QueryRow("SELECT COUNT(*) FROM observations").Scan(&count); err != nil {
		return err
	}
	if count > limit {
		if _, err = tx.Exec("DELETE FROM observations WHERE rowid IN (SELECT rowid FROM observations ORDER BY rowid LIMIT ?)", count-limit); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *AppService) ObservationCount() (int, error) {
	s.observationsMu.Lock()
	defer s.observationsMu.Unlock()
	path := s.observationPath()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var count int
	err = db.QueryRow("SELECT count(*) FROM observations").Scan(&count)
	return count, err
}

func (s *AppService) ClearObservations() error {
	s.observationsMu.Lock()
	defer s.observationsMu.Unlock()
	path := s.observationPath()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec("PRAGMA secure_delete=ON; DELETE FROM observations; VACUUM;")
	if err == nil && s.app != nil {
		s.app.Event.Emit("observations-cleared")
	}
	return err
}

type LocalImpactRow struct {
	ImpactRow
	Samples int `json:"samples"`
}

func (s *AppService) LocalModImpact(ctx context.Context, class, base, rarity, lang string, level int, ids []string) ([]LocalImpactRow, error) {
	s.observationsMu.Lock()
	defer s.observationsMu.Unlock()
	path := s.observationPath()
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	league := s.overlayClient.League()
	if s.eng != nil {
		if configured := s.eng.Config().LeagueName; configured != "" {
			league = configured
		}
	}
	return localImpact(ctx, db, observationHost(s.overlayClient.ListingHost(lang)), league, class, base, rarity, level, ids)
}

type comparison struct{ with, without []float64 }

func (c comparison) estimate() LocalImpactRow {
	if len(c.with) < 10 || len(c.without) < 10 {
		return LocalImpactRow{}
	}
	median := func(values []float64) float64 {
		slices.Sort(values)
		return (values[(len(values)-1)/2] + values[len(values)/2]) / 2
	}
	return LocalImpactRow{ImpactRow: impactRow(median(c.with) / median(c.without)), Samples: len(c.with) + len(c.without)}
}

func localImpact(ctx context.Context, db *sql.DB, host, league, class, base, rarity string, level int, ids []string) ([]LocalImpactRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	low := level / 10 * 10
	rows, err := db.QueryContext(ctx, `SELECT base,stats,price_ex FROM observations WHERE host=? AND league=? AND class=? AND rarity=? AND identified=1 AND ilvl BETWEEN ? AND ?`, host, league, class, strings.ToLower(rarity), low, low+9)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all, exact := make([]comparison, len(ids)), make([]comparison, len(ids))
	for rows.Next() {
		var b, raw string
		var price float64
		if err := rows.Scan(&b, &raw, &price); err != nil {
			return nil, err
		}
		var stats map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &stats); err != nil {
			return nil, err
		}
		for i, id := range ids {
			_, present := stats[id]
			add := func(c *comparison) {
				if present {
					c.with = append(c.with, price)
				} else {
					c.without = append(c.without, price)
				}
			}
			add(&all[i])
			if b == base {
				add(&exact[i])
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]LocalImpactRow, len(ids))
	for i := range ids {
		out[i] = exact[i].estimate()
		if out[i].Samples == 0 {
			out[i] = all[i].estimate()
		}
	}
	return out, nil
}
