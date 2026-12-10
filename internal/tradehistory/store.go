// Package tradehistory keeps each trade host's merchant sales on this PC.
package tradehistory

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
	"poe2filter/internal/trade"
)

// SQLite's main file is compacted at commit. Journal space is temporary.
const archiveBytes = 64 << 20

type Store struct {
	mu    sync.Mutex
	dir   string
	limit int
}

func New(dataDir string) *Store {
	return &Store{dir: filepath.Join(dataDir, "data"), limit: archiveBytes}
}

func (s *Store) open() (*sql.DB, error) {
	if err := os.MkdirAll(s.dir, 0755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(s.dir, "trade_history.sqlite"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err = s.prepare(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (s *Store) prepare(db *sql.DB) error {
	_, err := db.Exec(`PRAGMA busy_timeout=5000; PRAGMA auto_vacuum=FULL;
 CREATE TABLE IF NOT EXISTS sales(league TEXT NOT NULL,id TEXT NOT NULL,at INTEGER NOT NULL,item BLOB NOT NULL,amount REAL NOT NULL,currency TEXT NOT NULL, UNIQUE(league,id,at));
 CREATE INDEX IF NOT EXISTS sale_time ON sales(at);
 CREATE TABLE IF NOT EXISTS fetches(league TEXT PRIMARY KEY,at INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS imports(stamp TEXT PRIMARY KEY);`)
	if err != nil {
		return err
	}
	legacy := filepath.Join(s.dir, "trade_history.json")
	info, err := os.Stat(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	stamp := fmt.Sprintf("%d/%d", info.ModTime().UnixNano(), info.Size())
	var imported bool
	if err = db.QueryRow("SELECT EXISTS(SELECT 1 FROM imports WHERE stamp=?)", stamp).Scan(&imported); err != nil || imported {
		return err
	}
	raw, err := os.ReadFile(legacy)
	if err != nil {
		return err
	}
	var old struct {
		Version int
		Leagues map[string][]trade.HistorySale
		Fetched map[string]time.Time
	}
	if err = json.Unmarshal(raw, &old); err != nil {
		return err
	}
	if old.Version != 1 {
		return fmt.Errorf("unsupported sales history version %d", old.Version)
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for league, sales := range old.Leagues {
		if _, err = insertSales(tx, league, sales); err != nil {
			return err
		}
	}
	for league, at := range old.Fetched {
		if err = saveFetch(tx, league, at); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("INSERT OR IGNORE INTO imports VALUES(?)", stamp); err != nil {
		return err
	}
	return s.commit(tx)
}

func insertSales(tx *sql.Tx, league string, sales []trade.HistorySale) (int, error) {
	stmt, err := tx.Prepare("INSERT INTO sales(league,id,at,item,amount,currency) VALUES(?,?,?,?,?,?) ON CONFLICT(league,id,at) DO NOTHING")
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	added := 0
	for _, sale := range sales {
		raw, err := json.Marshal(sale.Item)
		if err != nil {
			return 0, err
		}
		result, err := stmt.Exec(league, sale.ItemID, sale.Time.UnixNano(), raw, sale.Amount, sale.Currency)
		if err != nil {
			return 0, err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		added += int(n)
	}
	return added, nil
}

func saveFetch(tx *sql.Tx, league string, at time.Time) error {
	_, err := tx.Exec("INSERT INTO fetches VALUES(?,?) ON CONFLICT(league) DO UPDATE SET at=max(at,excluded.at)", league, at.UnixNano())
	return err
}

func (s *Store) commit(tx *sql.Tx) error {
	for {
		var used int64
		if err := tx.QueryRow("SELECT (page_count-freelist_count)*page_size FROM pragma_page_count,pragma_freelist_count,pragma_page_size").Scan(&used); err != nil {
			return err
		}
		if used <= int64(s.limit) {
			return tx.Commit()
		}
		result, err := tx.Exec("DELETE FROM sales WHERE rowid IN (SELECT rowid FROM sales ORDER BY at,rowid LIMIT (SELECT min(100,max(1,count(*)/10)) FROM sales))")
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errors.New("sales archive metadata exceeds size limit")
		}
	}
}

func (s *Store) Merge(league string, sales []trade.HistorySale, fetched time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.open()
	if err != nil {
		return 0, err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n, err := insertSales(tx, league, sales)
	if err != nil {
		return 0, err
	}
	if err = saveFetch(tx, league, fetched); err != nil {
		return 0, err
	}
	if err = s.commit(tx); err != nil {
		return 0, err
	}
	return n, nil
}

// Read returns one league in newest-first order and its last successful fetch.
func (s *Store) Read(league string) ([]trade.HistorySale, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.open()
	if err != nil {
		return nil, time.Time{}, err
	}
	defer db.Close()
	var fetched time.Time
	var ns int64
	err = db.QueryRow("SELECT at FROM fetches WHERE league=?", league).Scan(&ns)
	if err == nil {
		fetched = time.Unix(0, ns)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, fetched, err
	}
	rows, err := db.Query("SELECT id,at,item,amount,currency FROM sales WHERE league=? ORDER BY at DESC,rowid DESC", league)
	if err != nil {
		return nil, fetched, err
	}
	defer rows.Close()
	var sales []trade.HistorySale
	for rows.Next() {
		var sale trade.HistorySale
		var item []byte
		if err = rows.Scan(&sale.ItemID, &ns, &item, &sale.Amount, &sale.Currency); err != nil {
			return nil, fetched, err
		}
		if err = json.Unmarshal(item, &sale.Item); err != nil {
			return nil, fetched, err
		}
		sale.Time = time.Unix(0, ns).UTC()
		sales = append(sales, sale)
	}
	return sales, fetched, rows.Err()
}

func listLeagues(db *sql.DB) ([]string, error) {
	rows, err := db.Query("SELECT DISTINCT league FROM sales ORDER BY league")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var leagues []string
	for rows.Next() {
		var l string
		if err = rows.Scan(&l); err != nil {
			return nil, err
		}
		leagues = append(leagues, l)
	}
	return leagues, rows.Err()
}

func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range []string{"trade_history.json", "trade_history.sqlite"} {
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
