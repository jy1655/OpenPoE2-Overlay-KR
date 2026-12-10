package tradehistory

import (
	"cmp"
	"iter"
	"slices"
	"time"

	"poe2filter/internal/trade"
)

type Period struct {
	Date       string  `json:"date"`
	Value      float64 `json:"value"`
	Cumulative float64 `json:"cumulative"`
}

type RankedItem struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type Report struct {
	Leagues  []string     `json:"leagues"`
	League   string       `json:"league"`
	Unit     string       `json:"unit"`
	Days     []Period     `json:"days"`
	Weeks    []Period     `json:"weeks"`
	Top      []RankedItem `json:"top"`
	Unpriced int          `json:"unpriced"`
}

func periods(values map[string]float64) []Period {
	out := make([]Period, 0, len(values))
	for date, value := range values {
		out = append(out, Period{Date: date, Value: value})
	}
	slices.SortFunc(out, func(a, b Period) int { return cmp.Compare(a.Date, b.Date) })
	total := 0.0
	for i := range out {
		total += out[i].Value
		out[i].Cumulative = total
	}
	return out
}

// Aggregate uses local calendar dates (inclusive) and Monday-based weeks.
func aggregate(sales iter.Seq[trade.HistorySale], from, to string, loc *time.Location, convert func(float64, string) (float64, bool)) Report {
	var r Report
	days, weeks, items := map[string]float64{}, map[string]float64{}, map[string]float64{}
	for sale := range sales {
		at := sale.Time.In(loc)
		date := at.Format(time.DateOnly)
		if (from != "" && date < from) || (to != "" && date > to) {
			continue
		}
		value, ok := convert(sale.Amount, sale.Currency)
		if !ok {
			r.Unpriced++
			continue
		}
		days[date] += value
		week := at.AddDate(0, 0, -(int(at.Weekday())+6)%7).Format(time.DateOnly)
		weeks[week] += value
		name := sale.Item.Name
		if name == "" {
			name = sale.Item.TypeLine
		}
		if name == "" {
			name = sale.Item.BaseType
		}
		if name != "" {
			items[name] += value
		}
	}
	r.Days, r.Weeks = periods(days), periods(weeks)
	for name, value := range items {
		r.Top = append(r.Top, RankedItem{name, value})
	}
	slices.SortFunc(r.Top, func(a, b RankedItem) int {
		if a.Value != b.Value {
			return cmp.Compare(b.Value, a.Value)
		}
		return cmp.Compare(a.Name, b.Name)
	})
	r.Top = r.Top[:min(5, len(r.Top))]
	return r
}

// Report reads only the fields used by the chart. Tooltip mods and icons
// can occupy most of a large archive and belong to the item list.
func (s *Store) Report(league, from, to string, loc *time.Location, convert func(float64, string) (float64, bool)) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	db, err := s.open()
	if err != nil {
		return Report{}, err
	}
	defer db.Close()
	leagues, err := listLeagues(db)
	if err != nil {
		return Report{}, err
	}
	rows, err := db.Query(`SELECT at,amount,currency,coalesce(nullif(json_extract(CAST(item AS TEXT),'$.name'),''),
 nullif(json_extract(CAST(item AS TEXT),'$.typeLine'),''),json_extract(CAST(item AS TEXT),'$.baseType'),'')
 FROM sales WHERE league=? ORDER BY at`, league)
	if err != nil {
		return Report{}, err
	}
	defer rows.Close()
	var scanErr error
	report := aggregate(func(yield func(trade.HistorySale) bool) {
		for rows.Next() {
			var sale trade.HistorySale
			var at int64
			scanErr = rows.Scan(&at, &sale.Amount, &sale.Currency, &sale.Item.Name)
			if scanErr != nil {
				return
			}
			sale.Time = time.Unix(0, at)
			if !yield(sale) {
				return
			}
		}
	}, from, to, loc, convert)
	report.League, report.Leagues = league, leagues
	if scanErr != nil {
		return Report{}, scanErr
	}
	return report, rows.Err()
}
