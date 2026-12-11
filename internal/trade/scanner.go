package trade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"poe2filter/internal/i18n"
	"poe2filter/internal/prices"
)

// Classes whose normal socket maximum is 2 (exceptional = 3+) and 1 (exceptional = 2+).
var (
	threeSocketClasses = map[string]bool{
		"Body Armours": true, "Bows": true, "Crossbows": true, "Quarterstaves": true,
		"Staves": true, "Talismans": true, "Traps": true, "Two Hand Maces": true,
		"Two Hand Swords": true,
	}
	twoSocketClasses = map[string]bool{
		"Boots": true, "Bucklers": true, "Crest Shields": true, "Daggers": true, "Foci": true,
		"Gloves": true, "Helmets": true, "One Hand Maces": true, "One Hand Swords": true,
		"Sceptres": true, "Spears": true, "Targes": true, "Tower Shields": true, "Wands": true,
	}
)

// legacyShields is the one Shield class from before 1.0, which split it into
// Tower Shields, Targes and Crest Shields with the same socket rule. A trade
// listing or an older file can still name it; it is left out of the tables
// above because the loot filter must not name a class the game lacks.
const legacyShields = "Shields"

// tradeClassNames maps the item class a trade listing names in its first
// property to the class the game (and the loot filter) uses. The listing
// says "Body Armour", "Helmet", "[Shield]", "[Mace|Two Hand Mace]"; the
// socket tables above are keyed by "Body Armours", "Helmets", "Tower Shields".
var tradeClassNames = map[string]string{
	"Body Armour": "Body Armours", "Helmet": "Helmets", "Boot": "Boots", "Glove": "Gloves",
	"Shield": legacyShields, "Tower Shield": "Tower Shields", "Targe": "Targes", "Crest Shield": "Crest Shields",
	"Buckler": "Bucklers", "Focus": "Foci", "Quiver": "Quivers",
	"Bow": "Bows", "Crossbow": "Crossbows", "Quarterstaff": "Quarterstaves", "Staff": "Staves",
	"Talisman": "Talismans", "Two Hand Mace": "Two Hand Maces", "One Hand Mace": "One Hand Maces",
	"Spear": "Spears", "Sceptre": "Sceptres", "Wand": "Wands", "Claw": "Claws", "Dagger": "Daggers",
	"Flail": "Flails", "One Hand Sword": "One Hand Swords", "Two Hand Sword": "Two Hand Swords",
	"Trap":         "Traps",
	"One Hand Axe": "One Hand Axes", "Two Hand Axe": "Two Hand Axes",
}

// NormalizeClass turns a trade listing's class name into the game's item
// class: "[Mace|Two Hand Mace]" -> "Two Hand Maces", "Helmet" -> "Helmets".
// Names already in the game's form pass through.
func NormalizeClass(name string) string {
	name = strings.TrimSpace(name)
	if strings.HasPrefix(name, "[") && strings.HasSuffix(name, "]") {
		name = strings.TrimSuffix(strings.TrimPrefix(name, "["), "]")
		if i := strings.LastIndex(name, "|"); i >= 0 {
			name = name[i+1:]
		}
	}
	if plural, ok := tradeClassNames[name]; ok {
		return plural
	}
	return name
}

// ExceptionalQualityMin is the lowest quality a base can only drop with as exceptional.
const ExceptionalQualityMin = 21

// ExceptionalSocketMin returns the socket count that makes a base of the given
// class exceptional, or 0 when the class has no exceptional socket variant.
func ExceptionalSocketMin(class string) int {
	switch {
	case threeSocketClasses[class]:
		return 3
	case twoSocketClasses[class], class == legacyShields:
		return 2
	}
	return 0
}

// Candidate is a base type the scanner should price.
type Candidate struct {
	Base     string
	Priority int // lower scans first
}

type keyState struct {
	prices.ExceptionalPrice
	LastAttempt time.Time `json:"last_attempt"`
	LastError   string    `json:"last_error,omitempty"`
	// QueryVersion is the scanQueryVersion the price was searched with. A
	// price from an older search is due again at once, keeping its value
	// until the new one arrives.
	QueryVersion int `json:"query_version,omitempty"`
	// IntervalMin is how long the key stays fresh under the smart policy, in
	// minutes; 0 is its group's interval.
	IntervalMin int `json:"interval_min,omitempty"`
	// Boosted keys are due at once: another key of the base jumped in price.
	Boosted bool `json:"boosted,omitempty"`
}

type scanState struct {
	Version int                  `json:"version"`
	League  string               `json:"league"`
	Classes map[string]string    `json:"classes"`
	Keys    map[string]*keyState `json:"keys"`
}

const scanStateVersion = 1

// scanQueryVersion changes whenever the search or the sum behind a price
// changes: 1 left out corrupted listings and listings older than three days,
// 2 dropped listings above three times the median.
const scanQueryVersion = 2

// Scanner prices exceptional bases in the background.
type Scanner struct {
	client    *Client
	statePath string
	log       func(string)

	mu         sync.Mutex
	st         scanState
	candidates []Candidate
	market     *prices.Snapshot
	hotEx      float64
	current    string        // key waiting for / in its search
	last       string        // last finished key with its result
	wake       chan struct{} // nudges Run when market or candidates arrive
	onChange   func()        // called after each scan (outside the lock)
	buckets    []IlvlBucket  // item level ranges scanned apart; none = any level
	shard      func(key string) bool
	refresh    RefreshPolicy
	smart      *SmartPolicy                       // nil: the app's plain schedule
	prior      map[string]prices.ExceptionalPrice // the previous league's prices by key
	priorBases map[string]bool
	lastSearch time.Time // when the last search started, for the smart pace
	searches   int       // searches started, for the exploring share
}

// IlvlBucket is an item level range priced as its own key; 0 leaves a bound
// open. The app scans without buckets (any level); the shared scan servers
// price 79-81 and 82+ apart.
type IlvlBucket struct{ Min, Max int }

func (b IlvlBucket) suffix() string {
	switch {
	case b.Min == 0 && b.Max == 0:
		return ""
	case b.Max == 0:
		return fmt.Sprintf("|ilvl%d+", b.Min)
	default:
		return fmt.Sprintf("|ilvl%d-%d", b.Min, b.Max)
	}
}

func (b IlvlBucket) label() string {
	switch {
	case b.Min == 0 && b.Max == 0:
		return ""
	case b.Max == 0:
		return fmt.Sprintf(" · ilvl %d+", b.Min)
	default:
		return fmt.Sprintf(" · ilvl %d-%d", b.Min, b.Max)
	}
}

// RefreshPolicy is how long a result stays fresh before it is searched again.
type RefreshPolicy struct {
	Error, Empty, Hot, Normal time.Duration
}

// DefaultRefresh suits a player's own PC: its share of the quota is small.
var DefaultRefresh = RefreshPolicy{Error: time.Hour, Empty: 72 * time.Hour, Hot: 6 * time.Hour, Normal: 48 * time.Hour}

// SetIlvlBuckets makes every base and kind a key per item level range.
func (s *Scanner) SetIlvlBuckets(b []IlvlBucket) {
	s.mu.Lock()
	s.buckets = append([]IlvlBucket(nil), b...)
	s.mu.Unlock()
	s.nudge()
}

// SetShard limits the scanner to the keys the filter accepts, so several
// machines can split the work without talking to each other.
func (s *Scanner) SetShard(accept func(key string) bool) {
	s.mu.Lock()
	s.shard = accept
	s.mu.Unlock()
	s.nudge()
}

// SetRefresh changes how often results are searched again.
func (s *Scanner) SetRefresh(p RefreshPolicy) {
	s.mu.Lock()
	s.refresh = p
	s.mu.Unlock()
}

// SetOnChange registers a callback run after every scan attempt.
func (s *Scanner) SetOnChange(f func()) {
	s.mu.Lock()
	s.onChange = f
	s.mu.Unlock()
}

// NewScanner loads (or starts) the persistent scan state.
func NewScanner(client *Client, statePath string, log func(string)) *Scanner {
	s := &Scanner{client: client, statePath: statePath, log: log, hotEx: 25, wake: make(chan struct{}, 1), refresh: DefaultRefresh}
	s.st = scanState{Version: scanStateVersion, League: client.League(),
		Classes: map[string]string{}, Keys: map[string]*keyState{}}
	if data, err := os.ReadFile(statePath); err == nil {
		var loaded scanState
		if json.Unmarshal(data, &loaded) == nil && loaded.Version == scanStateVersion && loaded.League == client.League() {
			if loaded.Classes == nil {
				loaded.Classes = map[string]string{}
			}
			// Classes learned before NormalizeClass existed ("Helmet")
			// never matched the socket tables.
			for base, class := range loaded.Classes {
				loaded.Classes[base] = NormalizeClass(class)
			}
			if loaded.Keys == nil {
				loaded.Keys = map[string]*keyState{}
			}
			s.st = loaded
		}
	}
	return s
}

func (s *Scanner) logf(format string, args ...any) {
	if s.log != nil {
		s.log(fmt.Sprintf(format, args...))
	}
}

// SetCandidates replaces the list of bases to scan. Results for bases no
// longer on it are dropped, so they are not published or priced from.
func (s *Scanner) SetCandidates(c []Candidate) {
	s.mu.Lock()
	s.candidates = c
	pruned := 0
	if len(c) > 0 {
		for key, v := range s.st.Keys {
			if !s.isCandidate(keyBase(key, v)) {
				delete(s.st.Keys, key)
				pruned++
			}
		}
	}
	s.mu.Unlock()
	if pruned > 0 {
		s.logf("%d results dropped for bases no longer scanned", pruned)
		s.save()
	}
	s.nudge()
}

// isCandidate reports whether base is on the scan list (locked); with no list
// yet, every base is.
func (s *Scanner) isCandidate(base string) bool {
	if len(s.candidates) == 0 {
		return true
	}
	for _, c := range s.candidates {
		if c.Base == base {
			return true
		}
	}
	return false
}

func keyBase(key string, v *keyState) string {
	if v != nil && v.Base != "" {
		return v.Base
	}
	base, _, _ := strings.Cut(key, "|")
	return base
}

func (s *Scanner) nudge() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// SetMarket provides exchange rates for converting listing prices.
func (s *Scanner) SetMarket(m *prices.Snapshot) {
	s.mu.Lock()
	s.market = m
	s.mu.Unlock()
	s.nudge()
}

// SetBudget changes the share of the trade rate limit the scanner may use.

func (s *Scanner) SetBudget(b float64) {
	s.client.Search.SetBudget(b)
	s.client.Fetch.SetBudget(b)
}

// SetHotThreshold sets the value (in Exalted) above which a base is rescanned often.
func (s *Scanner) SetHotThreshold(ex float64) {
	s.mu.Lock()
	if ex > 0 {
		s.hotEx = ex
	}
	s.mu.Unlock()
}

func keyOf(base string, kind prices.ExceptionalKind) string { return base + "|" + string(kind) }

type target struct {
	key      string
	base     string
	kind     prices.ExceptionalKind
	min      int
	bucket   IlvlBucket
	priority int
	state    *keyState
}

// refreshAfter returns how long a result stays fresh.
func (s *Scanner) refreshAfter(k *keyState) time.Duration {
	switch {
	case k.LastError != "":
		return s.refresh.Error
	case k.Listings == 0:
		return s.smartInterval(k, s.refresh.Empty)
	case k.ValueEx >= s.hotEx:
		return s.smartInterval(k, s.refresh.Hot)
	default:
		return s.smartInterval(k, s.refresh.Normal)
	}
}

// bucketList is the item level ranges to scan (locked); one open range when
// none are set, which keeps the app's keys as they always were.
func (s *Scanner) bucketList() []IlvlBucket {
	if len(s.buckets) == 0 {
		return []IlvlBucket{{}}
	}
	return s.buckets
}

// next picks the most urgent due target (locked). Under the smart policy
// every few searches go to the cheap or empty key seen longest ago instead.
func (s *Scanner) next(now time.Time) *target {
	var due []target
	var explore *target
	for _, c := range s.candidates {
		class := s.st.Classes[c.Base]
		kinds := []struct {
			kind prices.ExceptionalKind
			min  int
		}{{prices.KindQuality, ExceptionalQualityMin}}
		switch {
		case class == "":
			kinds = append(kinds, struct {
				kind prices.ExceptionalKind
				min  int
			}{prices.KindSockets, 2}) // probe; the class is learned from results
		case ExceptionalSocketMin(class) > 0:
			kinds = append(kinds, struct {
				kind prices.ExceptionalKind
				min  int
			}{prices.KindSockets, ExceptionalSocketMin(class)})
		}
		for _, k := range kinds {
			for _, b := range s.bucketList() {
				key := keyOf(c.Base, k.kind) + b.suffix()
				if s.shard != nil && !s.shard(key) {
					continue
				}
				ks := s.st.Keys[key]
				t := target{key: key, base: c.Base, kind: k.kind, min: k.min, bucket: b, priority: c.Priority, state: ks}
				if ks != nil && ks.Min == k.min && (ks.QueryVersion == scanQueryVersion || ks.LastError != "") && now.Sub(ks.LastAttempt) < s.refreshAfter(ks) && !ks.Boosted {
					if s.smart != nil && ks.LastError == "" && (ks.Listings == 0 || ks.ValueEx < s.hotEx) &&
						now.Sub(ks.LastAttempt) >= s.smart.ExploreAge && (explore == nil || ks.LastAttempt.Before(explore.state.LastAttempt)) {
						explore = &t
					}
					continue
				}
				due = append(due, t)
			}
		}
	}
	if len(due) == 0 {
		return nil
	}
	if explore != nil && s.exploring() {
		return explore
	}
	sort.SliceStable(due, func(i, j int) bool {
		a, b := due[i], due[j]
		if (a.state == nil) != (b.state == nil) {
			return a.state == nil // never scanned first
		}
		if a.state == nil {
			ra, va := s.priorRank(a)
			rb, vb := s.priorRank(b)
			if ra != rb {
				return ra < rb
			}
			if va != vb {
				return va > vb
			}
			if a.priority != b.priority {
				return a.priority < b.priority
			}
			return a.base < b.base
		}
		if s.smart != nil {
			if a.state.Boosted != b.state.Boosted {
				return a.state.Boosted
			}
			return s.urgency(a, now) > s.urgency(b, now)
		}
		if a.priority != b.priority {
			return a.priority < b.priority
		}
		return a.state.LastAttempt.Before(b.state.LastAttempt)
	})
	return &due[0]
}

// Run scans until ctx is cancelled.
func (s *Scanner) Run(ctx context.Context) {
	for {
		s.mu.Lock()
		wait := s.pace(time.Now())
		s.mu.Unlock()
		if wait > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			continue
		}

		s.mu.Lock()
		ready := s.market != nil && len(s.candidates) > 0
		var t *target
		if ready {
			t = s.next(time.Now())
		}
		if t != nil {
			s.lastSearch = time.Now()
			s.searches++
		}
		s.mu.Unlock()

		if t == nil {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			case <-time.After(5 * time.Minute):
			}
			continue
		}

		s.mu.Lock()
		s.current = keyLabel(t.base, t.kind, t.min) + t.bucket.label()
		notify := s.onChange
		s.mu.Unlock()
		if notify != nil {
			notify() // show what is queued and when it runs
		}

		err := s.scan(ctx, t)
		if errors.Is(err, context.Canceled) {
			return
		}
		if err != nil {
			s.logf(i18n.T("log.scanFailed"), t.base, t.kind, err)
		}
		s.mu.Lock()
		s.last = s.current
		switch ks := s.st.Keys[t.key]; {
		case err != nil:
			s.last += i18n.T("scan.last.error")
		case ks == nil:
			s.last += i18n.T("scan.last.classLearned")
		case ks.Listings == 0:
			s.last += i18n.T("scan.last.noListings")
		case ks.Samples == 0:
			s.last += i18n.T("scan.last.listings", ks.Listings)
		default:
			s.last += fmt.Sprintf(" — %.0f ex", ks.ValueEx)
		}
		s.current = ""
		notify = s.onChange
		s.mu.Unlock()
		s.save()
		if notify != nil {
			notify()
		}
	}
}

func (s *Scanner) scan(ctx context.Context, t *target) error {
	q := NewBaseQuery(t.base, "normal")
	// The filter's exceptional rules show only uncorrupted items, so the
	// price must come from those too: a Vaal Orb's cheap extra socket is not
	// the item on the ground. Listings older than three days are left out
	// too, so long-forgotten (or banned sellers') prices do not set it.
	q.SetOption("misc_filters", "corrupted", "false")
	q.SetOption("trade_filters", "indexed", "3days")
	if t.kind == prices.KindQuality {
		q.SetMin("type_filters", "quality", t.min)
	} else {
		q.SetMin("equipment_filters", "rune_sockets", t.min)
	}
	if t.bucket.Min > 0 || t.bucket.Max > 0 {
		q.SetRange("type_filters", "ilvl", t.bucket.Min, t.bucket.Max)
	}
	blank := prices.ExceptionalPrice{Base: t.base, Kind: t.kind, Min: t.min, MinIlvl: t.bucket.Min, MaxIlvl: t.bucket.Max}

	record := func(p prices.ExceptionalPrice, err error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		ks := &keyState{ExceptionalPrice: p, LastAttempt: time.Now().UTC(), QueryVersion: scanQueryVersion}
		old := s.st.Keys[t.key]
		if err != nil {
			ks.QueryVersion = 0
			// Keep the last good price; only note the failure.
			if old != nil {
				ks.ExceptionalPrice = old.ExceptionalPrice
				ks.IntervalMin = old.IntervalMin
			} else {
				ks.ExceptionalPrice = blank
			}
			ks.LastError = err.Error()
		} else if s.smart != nil {
			s.adapt(old, ks)
			if s.jumped(old, p) {
				if n := s.boostSiblings(t.base, t.key); n > 0 {
					s.logf("%s: %.0f -> %.0f ex, %d related keys brought forward", t.key, old.ValueEx, p.ValueEx, n)
				}
			}
		}
		s.st.Keys[t.key] = ks
	}

	res, err := s.client.RunSearch(ctx, q)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			record(blank, err)
		}
		return err
	}
	// Timestamp the result when the search actually ran, not when it was queued.
	price := blank
	price.Listings, price.ScannedAt = res.Total, time.Now().UTC()
	if res.Total == 0 || len(res.Result) == 0 {
		record(price, nil)
		return nil
	}

	listings, err := s.client.FetchListings(ctx, res.ID, res.Result)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			record(price, err)
		}
		return err
	}

	s.mu.Lock()
	market := s.market
	class := s.st.Classes[t.base]
	for _, l := range listings {
		if l.Class != "" {
			class = l.Class
			s.st.Classes[t.base] = class
			break
		}
	}
	s.mu.Unlock()
	if market == nil {
		// The rates were taken away while the search ran (SetMarket(nil)):
		// its listings cannot be valued, and the base is searched again later.
		return nil
	}
	price.Class = class

	// A socket probe on a class that normally has 2 sockets found ordinary
	// items; drop it and let the next pass search with the right minimum.
	if t.kind == prices.KindSockets && ExceptionalSocketMin(class) != t.min {
		s.mu.Lock()
		delete(s.st.Keys, t.key)
		s.mu.Unlock()
		return nil
	}

	var values []float64
	for _, l := range listings {
		if l.Rarity != "Normal" {
			continue
		}
		if t.kind == prices.KindSockets && l.Sockets < t.min {
			continue
		}
		if t.kind == prices.KindQuality && l.Quality < t.min {
			continue
		}
		if ex, ok := market.ToEx(l.Amount, l.Currency); ok && ex > 0 {
			values = append(values, ex)
		}
	}
	price.ValueEx, price.Samples = TrimmedMean(values)
	record(price, nil)
	return nil
}

// TrimmedMean averages the cheapest listings after dropping the lowest one or
// two, which are often mispriced or subtly different items, and any listing
// above three times the median of the rest: one troll price (a Mirror among
// three chaos-priced Full Plates) would otherwise set the average.
func TrimmedMean(values []float64) (float64, int) {
	if len(values) == 0 {
		return 0, 0
	}
	v := append([]float64(nil), values...)
	sort.Float64s(v)
	switch {
	case len(v) >= 8:
		v = v[2:]
	case len(v) >= 5:
		v = v[1:]
	}
	med := v[len(v)/2]
	if len(v)%2 == 0 {
		med = (v[len(v)/2-1] + v[len(v)/2]) / 2
	}
	for len(v) > 1 && v[len(v)-1] > 3*med {
		v = v[:len(v)-1]
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v)), len(v)
}

func (s *Scanner) save() {
	s.mu.Lock()
	data, err := json.MarshalIndent(s.st, "", " ")
	s.mu.Unlock()
	if err == nil {
		if err := prices.WriteFileAtomic(s.statePath, data); err != nil {
			s.logf(i18n.T("log.scanSaveFailed"), err)
		}
	}
}

// Results returns every successfully scanned exceptional price.
func (s *Scanner) Results() []prices.ExceptionalPrice {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []prices.ExceptionalPrice
	for _, k := range s.st.Keys {
		if !k.ScannedAt.IsZero() {
			out = append(out, k.ExceptionalPrice)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Base != out[j].Base {
			return out[i].Base < out[j].Base
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

func keyLabel(base string, kind prices.ExceptionalKind, min int) string {
	if kind == prices.KindQuality {
		return fmt.Sprintf("%s · %%%d+ kalite", base, min)
	}
	return fmt.Sprintf("%s · %d soket", base, min)
}

// Status summarises scanner progress for the UI.
type Status struct {
	Candidates int     `json:"candidates"`
	Keys       int     `json:"keys"`
	Scanned    int     `json:"scanned"`
	Valuable   int     `json:"valuable"`
	Current    string  `json:"current"`
	Last       string  `json:"last"`
	NextAt     int64   `json:"next_at"` // unix ms of the next search slot
	EtaSec     float64 `json:"eta_sec"` // time to scan everything not yet scanned
}

// Status returns current progress.
func (s *Scanner) Status() Status {
	next := s.client.Search.NextIn()
	spacing := s.client.Search.Spacing()
	s.mu.Lock()
	defer s.mu.Unlock()
	spacing = max(spacing, s.paceSpacing())
	next = max(next, s.pace(time.Now()))
	st := Status{Candidates: len(s.candidates), Current: s.current, Last: s.last,
		NextAt: time.Now().Add(next).UnixMilli()}
	for _, c := range s.candidates {
		kinds := []prices.ExceptionalKind{prices.KindQuality}
		if class := s.st.Classes[c.Base]; class == "" || ExceptionalSocketMin(class) > 0 {
			kinds = append(kinds, prices.KindSockets)
		}
		for _, kind := range kinds {
			for _, b := range s.bucketList() {
				if key := keyOf(c.Base, kind) + b.suffix(); s.shard == nil || s.shard(key) {
					st.Keys++
				}
			}
		}
	}
	for _, k := range s.st.Keys {
		if !k.ScannedAt.IsZero() {
			st.Scanned++
			if k.ValueEx >= s.hotEx {
				st.Valuable++
			}
		}
	}
	if remaining := st.Keys - st.Scanned; remaining > 0 {
		st.EtaSec = float64(remaining) * spacing.Seconds()
	}
	return st
}

// SocketClasses returns the item classes whose exceptional socket minimum is min.
func SocketClasses(min int) []string {
	src := twoSocketClasses
	if min == 3 {
		src = threeSocketClasses
	}
	out := make([]string, 0, len(src))
	for c := range src {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// ShareVersion is the format version of an exported scan file. Importing a file
// from a newer version is refused rather than half-understood.
const ShareVersion = 1

// Share is what "export scan results" writes. The point is that a scan costs
// hours of rate-limited searches, so a player can hand their results to someone
// starting out instead of everyone rediscovering the same prices.
type Share struct {
	Version    int                  `json:"version"`
	League     string               `json:"league"`
	ExportedAt time.Time            `json:"exported_at"`
	Classes    map[string]string    `json:"classes"`
	Keys       map[string]*keyState `json:"keys"`
}

// ImportResult reports what an import changed.
type ImportResult struct {
	League  string `json:"league"`
	Added   int    `json:"added"`
	Updated int    `json:"updated"`
	Skipped int    `json:"skipped"`
}

// Export returns the current results in shareable form.
func (s *Scanner) Export() ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := Share{
		Version:    ShareVersion,
		League:     s.st.League,
		ExportedAt: time.Now().UTC(),
		Classes:    make(map[string]string, len(s.st.Classes)),
		Keys:       make(map[string]*keyState, len(s.st.Keys)),
	}
	for k, v := range s.st.Classes {
		out.Classes[k] = v
	}
	for k, v := range s.st.Keys {
		// Failures carry nothing worth sharing, and the error text is local.
		if v == nil || v.ScannedAt.IsZero() {
			continue
		}
		cp := *v
		cp.LastError = ""
		out.Keys[k] = &cp
	}
	return json.MarshalIndent(out, "", " ")
}

// Import merges someone else's results into ours. Prices are league specific,
// so a file from another league is refused; within a league the newer scan of
// each key wins, which means importing can only ever bring us forward.
func (s *Scanner) Import(data []byte) (ImportResult, error) {
	return s.importShare(data, false)
}

// ImportOwn is Import limited to this machine's share of the keys: a scan
// server takes over what the others published for the keys it now owns.
func (s *Scanner) ImportOwn(data []byte) (ImportResult, error) {
	return s.importShare(data, true)
}

// PruneForeign drops the keys outside this machine's share, which an earlier
// split left behind; their owners publish them now. It returns how many.
func (s *Scanner) PruneForeign() int {
	s.mu.Lock()
	n := 0
	if s.shard != nil {
		for key := range s.st.Keys {
			if !s.shard(key) {
				delete(s.st.Keys, key)
				n++
			}
		}
	}
	s.mu.Unlock()
	if n > 0 {
		s.save()
	}
	return n
}

func (s *Scanner) importShare(data []byte, own bool) (ImportResult, error) {
	var in Share
	if err := json.Unmarshal(data, &in); err != nil {
		return ImportResult{}, fmt.Errorf(i18n.T("err.importBroken"), err)
	}
	if in.Version != ShareVersion {
		return ImportResult{}, fmt.Errorf(i18n.T("err.importVersion"), in.Version, ShareVersion)
	}
	res := ImportResult{League: in.League}

	s.mu.Lock()
	if !strings.EqualFold(strings.TrimSpace(in.League), strings.TrimSpace(s.st.League)) {
		league := s.st.League
		s.mu.Unlock()
		return res, fmt.Errorf(i18n.T("err.importLeague"), in.League, league)
	}
	for key, v := range in.Keys {
		if v == nil || v.ScannedAt.IsZero() || own && s.shard != nil && !s.shard(key) || !s.isCandidate(keyBase(key, v)) {
			continue
		}
		cur := s.st.Keys[key]
		switch {
		case cur == nil:
			res.Added++
		case v.ScannedAt.After(cur.ScannedAt):
			res.Updated++
		default:
			res.Skipped++
			continue
		}
		cp := *v
		cp.LastError = ""
		// Their last attempt is not ours: keep our own retry schedule.
		if cur != nil && cur.LastAttempt.After(cp.LastAttempt) {
			cp.LastAttempt = cur.LastAttempt
		}
		s.st.Keys[key] = &cp
	}
	for base, class := range in.Classes {
		if _, ok := s.st.Classes[base]; !ok {
			s.st.Classes[base] = class
		}
	}
	s.mu.Unlock()

	s.save()
	s.nudge()
	return res, nil
}
