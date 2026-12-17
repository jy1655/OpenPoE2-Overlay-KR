// Package engine runs the filter pipeline: it keeps prices fresh, drives the
// exceptional scanner and writes the loot filter on a schedule. It knows
// nothing about the UI; front ends observe it through State and OnChange.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"poe2filter/internal/collector"
	"poe2filter/internal/edition"
	"poe2filter/internal/filter"
	"poe2filter/internal/i18n"
	"poe2filter/internal/insights"
	"poe2filter/internal/neversink"
	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
	"poe2filter/internal/provider"
	"poe2filter/internal/shared"
	"poe2filter/internal/trade"
	"poe2filter/internal/useragent"
)

// Options configures an Engine.
type Options struct {
	Edition  edition.Provider
	Dir      string                   // folder for config and data
	OutPath  string                   // write the filter here instead of the game folder
	GameDir  string                   // explicit game folder for isolated runs
	OnChange func()                   // called (possibly often) when State changes
	Notify   func(title, body string) // desktop notification, may be nil
	// OnConfig is called when the engine changes the settings by itself (the
	// automatic league), so open windows can drop their copy. May be nil.
	OnConfig func(filter.Config)
}

// RunResult summarises the last successful filter write.
type RunResult struct {
	FilterPath       string  `json:"filterPath"`
	PriceSource      string  `json:"priceSource"`
	PricesAtMs       int64   `json:"pricesAtMs"`
	ThresholdEx      float64 `json:"thresholdEx"`
	DivineEx         float64 `json:"divineEx"`
	ChaosEx          float64 `json:"chaosEx"`
	ValuableCurrency int     `json:"valuableCurrency"`
	CheapCurrency    int     `json:"cheapCurrency"`
	ValuableUniques  int     `json:"valuableUniques"`
	CheapUniques     int     `json:"cheapUniques"`
	ValuableExcept   int     `json:"valuableExcept"`
	CheapExcept      int     `json:"cheapExcept"`
}

// ScanState is the exceptional scanner progress.
type ScanState struct {
	Enabled    bool    `json:"enabled"`
	Candidates int     `json:"candidates"`
	Keys       int     `json:"keys"` // roughly candidates x 2 (sockets, quality)
	Scanned    int     `json:"scanned"`
	Valuable   int     `json:"valuable"`
	Current    string  `json:"current"` // key waiting for its search
	Last       string  `json:"last"`    // last finished key and result
	NextAtMs   int64   `json:"nextAtMs"`
	EtaSec     float64 `json:"etaSec"` // until every base has been scanned once
}

// State is everything a front end needs to render.
type State struct {
	Running     bool    `json:"running"`
	Step        string  `json:"step"`
	Progress    float64 `json:"progress"` // 0..1
	LastRunAtMs int64   `json:"lastRunAtMs"`
	NextRunAtMs int64   `json:"nextRunAtMs"` // 0 when auto update is off
	LastError   string  `json:"lastError"`
	// LastOkAtMs is when the filter was last written; it stays put when a run
	// fails, so the panel can say the file in the game folder is stale.
	LastOkAtMs int64 `json:"lastOkAtMs"`
	// NextRetryAtMs is the automatic retry after a failed run (0 when none).
	NextRetryAtMs int64      `json:"nextRetryAtMs"`
	FailCount     int        `json:"failCount"`
	Last          *RunResult `json:"last"`
	Scan          ScanState  `json:"scan"`
	// Shared is the scan servers' prices; SharedUsed means they cover the
	// league and are what the filter uses (the own scanner then idles).
	Shared     shared.Status `json:"shared"`
	SharedUsed bool          `json:"sharedUsed"`
	Warnings   []string      `json:"warnings"`
	Log        []string      `json:"log"`
	// ConfigPending means the settings differ from those the filter in the
	// game folder was last written with: an update is needed to apply them.
	// Reverting a change clears it, as does writing the filter.
	ConfigPending bool `json:"configPending"`
}

// Engine owns the pipeline, scanner and schedule.
type Engine struct {
	opt     Options
	dataDir string

	cfgMu sync.Mutex
	cfg   filter.Config
	// commitMu orders the saves of the settings (commitConfig). started
	// tells whether Start launched the schedule and the scanner.
	commitMu sync.Mutex
	started  atomic.Bool
	// writtenKey is the FilterKey of the settings the filter was last
	// written with (kept in datailter_key so it survives a restart).
	writtenKey string

	regenQueued atomic.Bool
	runMu       sync.Mutex // held for the duration of a run

	stMu sync.Mutex
	st   State
	// leagueMoves are hand-picked leagues moved while a run is in progress,
	// for that run's end to announce (leagueMovedBy). retrySeq counts the
	// retries asked for from outside a run (retrySoon), so a run that ends
	// well clears only the ones it had seen.
	leagueMoves []*leagueMove
	retrySeq    int
	lastRunAt   time.Time
	lastOkAt    time.Time
	retryAt     time.Time // set after a failed run, cleared on success
	failCount   int

	leagueMu  sync.Mutex
	leagues   []string
	leaguesAt time.Time
	// leaguesTried is the last fetch attempt; a failed one waits
	// leagueRetryDelay before the next.
	leaguesTried time.Time
	// autoLeague is the last collector.AppLeague pick, the league an
	// automatic config follows. goneNotified is the hand-picked league whose
	// leaving the list was already announced. leagueSwitched names the league
	// just switched to, for the next "filter updated" notification.
	autoLeague     string
	goneNotified   string
	leagueSwitched string

	profileMu sync.Mutex

	shared *shared.Store

	scanMu     sync.Mutex
	scanner    *trade.Scanner
	scanCancel context.CancelFunc
	scanLeague string

	ns nsCache

	snapMu     sync.Mutex
	snap       *prices.Snapshot
	validBases map[string]string

	stop chan struct{}
}

// New loads (and migrates) the config from opt.Dir.
func New(opt Options) *Engine {
	if opt.Edition == nil {
		opt.Edition = edition.Kakao()
	}
	e := &Engine{opt: opt, dataDir: filepath.Join(opt.Dir, "data"), stop: make(chan struct{})}
	e.shared = shared.New(filepath.Join(e.dataDir, "shared"))
	e.cfg = filter.LoadConfig(e.configPath())
	// Defaults and a loaded file must look alike, or the filter key of the
	// same settings would differ between the first start and the next.
	e.cfg.Normalize()
	e.loadLeagues()
	if e.autoLeague == "" && e.cfg.LeagueAuto {
		e.autoLeague = e.cfg.LeagueName
	}
	if len(e.leagues) > 0 {
		e.autoLeague = collector.AutoLeague(e.leagues, e.leagues, e.autoLeague)
		if e.cfg.LeagueAuto && e.autoLeague != "" {
			e.cfg.LeagueName = e.autoLeague
		}
	}
	e.shared.LoadCached(e.cfg.LeagueName)
	_ = e.cfg.Save(e.configPath()) // persist migrated format and automatic league
	if b, err := os.ReadFile(e.filterKeyPath()); err == nil {
		e.writtenKey = strings.TrimSpace(string(b))
	}
	e.st.Step = i18n.T("step.ready")
	return e
}

func (e *Engine) configPath() string    { return filepath.Join(e.opt.Dir, "config.json") }
func (e *Engine) snapshotPath() string  { return filepath.Join(e.dataDir, "prices.json") }
func (e *Engine) filterKeyPath() string { return filepath.Join(e.dataDir, "filter_key") }

func (e *Engine) changed() {
	if e.opt.OnChange != nil {
		e.opt.OnChange()
	}
}

// Logf writes a line to the activity log (shown in the panel).
func (e *Engine) Logf(format string, args ...any) { e.logf(format, args...) }

func (e *Engine) logf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	e.stMu.Lock()
	e.st.Log = append(e.st.Log, time.Now().Format("15:04:05 ")+msg)
	if n := len(e.st.Log); n > 200 {
		e.st.Log = e.st.Log[n-200:]
	}
	e.stMu.Unlock()
	fmt.Println(msg)
	e.changed()
}

func (e *Engine) setStep(progress float64, step string) {
	e.stMu.Lock()
	e.st.Progress, e.st.Step = progress, step
	e.stMu.Unlock()
	e.changed()
}

// Config returns the current settings.
func (e *Engine) Config() filter.Config {
	e.cfgMu.Lock()
	defer e.cfgMu.Unlock()
	return e.cfg
}

// SetConfig validates, saves and applies new settings.
// leagueListTTL is how long a fetched league list is considered fresh. The
// schedule checks it between filter updates too, so a new league is picked up
// within the hour.
const leagueListTTL = time.Hour

// fetchLeagues is collector.FetchLeagues; tests replace it.
var fetchLeagues = collector.FetchLeagues

// leagueRetryDelay spaces out fetches while the league list cannot be had.
const leagueRetryDelay = 10 * time.Minute

// recentPrices is how old shared or cached prices may be before the app
// collects its own. The server publishes hourly.
const recentPrices = 6 * time.Hour

type leagueCache struct {
	FetchedAt    time.Time `json:"fetched_at"`
	Leagues      []string  `json:"leagues"`
	Auto         string    `json:"auto,omitempty"`
	GoneNotified string    `json:"gone_notified,omitempty"`
}

func (e *Engine) leaguesPath() string { return filepath.Join(e.dataDir, "leagues.json") }

// loadLeagues restores the last fetched league list, so the picker is populated
// before (and without) any network call.
func (e *Engine) loadLeagues() {
	data, err := os.ReadFile(e.leaguesPath())
	if err != nil {
		return
	}
	var lc leagueCache
	if json.Unmarshal(data, &lc) != nil || len(lc.Leagues) == 0 {
		return
	}
	e.leagueMu.Lock()
	e.leagues, e.leaguesAt = lc.Leagues, lc.FetchedAt
	e.autoLeague, e.goneNotified = lc.Auto, lc.GoneNotified
	if lc.Auto != "" && !containsFold(lc.Leagues, lc.Auto) {
		// Saved by a version that kept an ended league: fetch again at once,
		// so the automatic league moves on without waiting for the TTL.
		e.leaguesAt = time.Time{}
	}
	e.leagueMu.Unlock()
}

// leagueListStale reports whether the league list is due for a refresh.
func (e *Engine) leagueListStale() bool {
	e.leagueMu.Lock()
	defer e.leagueMu.Unlock()
	if time.Since(e.leaguesTried) < leagueRetryDelay {
		return false
	}
	return len(e.leagues) == 0 || time.Since(e.leaguesAt) >= leagueListTTL
}

// refreshLeagues fetches the live league list when the cached one is stale
// and moves an automatic config to the current league. A league picked by
// hand under the current league is never changed; one left over from before
// this season moves too (adoptCurrentLeague). When a hand-picked league that
// stays leaves the list the player is told once. A failed
// fetch keeps whatever we already have. It reports whether the league changed.
func (e *Engine) refreshLeagues(ctx context.Context) bool {
	if !e.leagueListStale() {
		return false
	}
	e.leagueMu.Lock()
	e.leaguesTried = time.Now()
	e.leagueMu.Unlock()
	host := e.opt.Edition.Current().Host()
	list, err := fetchLeagues(ctx, nil, host)
	if err != nil {
		e.logf("%s", i18n.T("log.leaguesFailed", err))
		return false
	}
	cfg := e.Config()
	now := time.Now()
	e.leagueMu.Lock()
	known := e.leagues // nil before the first fetch: nothing counts as new
	prev := e.autoLeague
	if prev == "" && cfg.LeagueAuto {
		prev = cfg.LeagueName
	}
	e.autoLeague = collector.AppLeague(list, known, prev)
	e.leagues, e.leaguesAt = list, now
	pick := e.autoLeague
	e.leagueMu.Unlock()

	// A hand-picked league from before this season moves first: one that
	// moved has not "left the list" for the player to be told about.
	switched, unsaved := false, false
	if !cfg.LeagueAuto {
		moved, err := e.adoptCurrentLeague()
		if err != nil {
			e.logf("[HATA] %v", err)
			e.retrySoon()
			unsaved = true
		}
		if moved {
			switched = true
		}
		cfg = e.Config()
	}
	e.leagueMu.Lock()
	if e.goneNotified != "" && containsFold(list, e.goneNotified) {
		e.goneNotified = "" // back on the list: its next leaving is news again
	}
	// A league whose move could not be saved is not "gone": the retry moves
	// it and says so.
	gone := !unsaved && !cfg.LeagueAuto && !containsFold(list, cfg.LeagueName) && !strings.EqualFold(e.goneNotified, cfg.LeagueName)
	if gone {
		e.goneNotified = cfg.LeagueName
	}
	lc := leagueCache{FetchedAt: now, Leagues: list, Auto: e.autoLeague, GoneNotified: e.goneNotified}
	e.leagueMu.Unlock()
	if data, err := json.MarshalIndent(lc, "", "  "); err == nil {
		_ = prices.WriteFileAtomic(e.leaguesPath(), data)
	}

	switch {
	case switched:
	case cfg.LeagueAuto && pick != "" && !strings.EqualFold(pick, cfg.LeagueName):
		// The commit puts the pick in. A league picked by hand since cfg was
		// read stays, and a switch another run has already made is not made
		// (or logged) again: the edit looks at the settings in force.
		old, still := cfg.LeagueName, false
		saved, err := e.commitConfig(func(c filter.Config) (filter.Config, bool) {
			old = c.LeagueName
			still = c.LeagueAuto && !strings.EqualFold(c.LeagueName, e.currentAutoLeague())
			return c, still
		})
		switch {
		case err != nil:
			// The run that follows the retry puts the pick in
			// (adoptCurrentLeague) though the list is fresh by then.
			e.logf("[HATA] %v", err)
			e.retrySoon()
		case still:
			switched = true
			e.autoSwitched(old, saved.LeagueName)
			if e.opt.OnConfig != nil {
				e.opt.OnConfig(e.Config()) // the settings in force now
			}
		}
	case gone:
		e.logf("%s", i18n.T("log.leagueGone", cfg.LeagueName))
		if cfg.NotifyEnabled && e.opt.Notify != nil {
			e.opt.Notify(i18n.T("notify.leagueGoneTitle"), i18n.T("notify.leagueGoneBody", cfg.LeagueName))
		}
	}
	e.changed()
	return switched
}

func containsFold(list []string, name string) bool {
	for _, l := range list {
		if strings.EqualFold(l, name) {
			return true
		}
	}
	return false
}

// Leagues returns the leagues on offer: the live list when one was fetched,
// the built-in list otherwise. It is a suggestion list only — nothing here
// writes LeagueName, so the user's choice survives an ended league, a renamed
// one or a failed fetch. Front ends keep the configured league selectable even
// when this list no longer carries it.
// currentAutoLeague is the league an automatic config follows: the last pick,
// or the head of the known list when nothing was picked yet (the player just
// switched from a hand-picked league). "" when no list was ever fetched.
func (e *Engine) currentAutoLeague() string {
	e.leagueMu.Lock()
	defer e.leagueMu.Unlock()
	if e.autoLeague == "" {
		e.autoLeague = collector.AppLeague(e.leagues, nil, "")
	}
	return e.autoLeague
}

func (e *Engine) Leagues() []string {
	e.leagueMu.Lock()
	list := append([]string(nil), e.leagues...)
	e.leagueMu.Unlock()
	if len(list) == 0 {
		list = append(list, filter.DefaultLeagues...)
	}
	return list
}

func (e *Engine) SetConfig(c filter.Config) (filter.Config, error) {
	return e.commitConfig(func(filter.Config) (filter.Config, bool) { return c, true })
}

// SetConfigKeepLeague is SetConfig for a save that must not change the
// league (a settings window, a filter edit): c takes the league in force at
// the commit, whatever league it was built on.
func (e *Engine) SetConfigKeepLeague(c filter.Config) (filter.Config, error) {
	return e.commitConfig(func(cur filter.Config) (filter.Config, bool) {
		c.LeagueName, c.LeagueAuto, c.LeagueSeason = cur.LeagueName, cur.LeagueAuto, cur.LeagueSeason
		return c, true
	})
}

// EditConfig saves and applies edit's change to the settings in force. Use
// it rather than Config followed by SetConfig when the change builds on the
// settings in force: another save may land between the two.
func (e *Engine) EditConfig(edit func(cur filter.Config) filter.Config) (filter.Config, error) {
	return e.commitConfig(func(c filter.Config) (filter.Config, bool) { return edit(c), true })
}

// commitConfig saves and applies the settings edit returns for the ones in
// force; when edit reports false nothing is saved or touched. Commits happen
// one at a time, so an edit that depends on the settings in force (the
// league moving, a league pick) cannot write over a change that landed in
// between.
func (e *Engine) commitConfig(edit func(cur filter.Config) (filter.Config, bool)) (filter.Config, error) {
	e.commitMu.Lock()
	c, save := edit(e.Config())
	if !save {
		e.commitMu.Unlock()
		return e.Config(), nil
	}
	c = e.lockFollowed(c)
	// A window or a profile may hold an older league: a hand-picked one from
	// before this season moves on, and an automatic config always means the
	// current league.
	c, from := e.resolveLeague(c)
	if c.LeagueAuto {
		c.LeagueSeason = ""
		if l := e.currentAutoLeague(); l != "" {
			c.LeagueName = l
		}
	}
	c.Normalize()
	if err := c.Save(e.configPath()); err != nil {
		e.commitMu.Unlock()
		return e.Config(), fmt.Errorf(i18n.T("err.settingsSave"), err)
	}
	e.cfgMu.Lock()
	e.cfg = c
	e.cfgMu.Unlock()
	e.commitMu.Unlock()
	// The scanner runs only once Start has launched it: a one-shot run
	// (RunOnce without Start) must not begin scanning because the league
	// moved.
	e.ensureScanner(e.started.Load())
	e.syncActiveProfile()
	if from != "" {
		e.leagueMovedBy(from, c.LeagueName)
	}
	e.changed()
	return c, nil
}

// Start launches the scanner and the schedule; the first run starts at once.
func (e *Engine) Start() {
	e.started.Store(true)
	e.ensureScanner(true)
	go e.loop()
}

// Stop ends background work.
func (e *Engine) Stop() {
	select {
	case <-e.stop:
	default:
		close(e.stop)
	}
	e.scanMu.Lock()
	if e.scanCancel != nil {
		e.scanCancel()
	}
	e.scanMu.Unlock()
}

// RunOnce updates prices and writes the filter on a create request or CLI run.
func (e *Engine) RunOnce(ctx context.Context) error {
	e.ensureScanner(false)
	if !e.runMu.TryLock() {
		return errors.New(i18n.T("err.updateRunning"))
	}
	defer e.runMu.Unlock()
	return e.runLocked(ctx, true)
}

// UpdateNow starts a run in the background.
func (e *Engine) UpdateNow() error {
	e.stMu.Lock()
	busy := e.st.Running
	e.stMu.Unlock()
	if busy {
		return errors.New(i18n.T("err.updateRunning"))
	}
	go func() {
		if err := e.run(context.Background()); err != nil {
			e.logf("[HATA] %v", err)
		}
	}()
	return nil
}

// Retry schedule after a failed run: a filter that could not be written is
// worth another try in minutes, not in AutoUpdateHours hours.
const (
	retryFirstDelay = 5 * time.Minute
	retryMaxDelay   = 30 * time.Minute
)

// retrySoon makes the schedule run the update again in a few minutes, when
// something outside a run could not be saved.
func (e *Engine) retrySoon() {
	e.stMu.Lock()
	e.retrySeq++
	if e.retryAt.IsZero() {
		e.retryAt = time.Now().Add(retryFirstDelay)
	}
	e.stMu.Unlock()
}

// retryDelay backs off 5, 10, 20 then 30 minutes.
func retryDelay(fails int) time.Duration {
	d := retryFirstDelay
	for i := 1; i < fails && d < retryMaxDelay; i++ {
		d *= 2
	}
	return min(d, retryMaxDelay)
}

func (e *Engine) loop() {
	if err := e.run(context.Background()); err != nil {
		e.logf("[HATA] %v", err)
	}
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-e.stop:
			return
		case <-tick.C:
		}
		cfg := e.Config()
		e.stMu.Lock()
		last, retryAt, fails := e.lastRunAt, e.retryAt, e.failCount
		e.stMu.Unlock()
		switch {
		case e.leagueListStale() && e.refreshLeagues(context.Background()):
			if err := e.run(context.Background()); err != nil {
				e.logf("[HATA] %v", err)
			}
		case !retryAt.IsZero() && !time.Now().Before(retryAt):
			e.logf("%s", i18n.T("log.retry", fails+1))
			if err := e.run(context.Background()); err != nil {
				e.logf("[HATA] %v", err)
			}
		case cfg.AutoUpdateEnabled && time.Since(last) >= time.Duration(cfg.AutoUpdateHours)*time.Hour:
			e.logf("%s", i18n.T("log.scheduled", cfg.AutoUpdateHours))
			if err := e.run(context.Background()); err != nil {
				e.logf("[HATA] %v", err)
			}
		}
		e.changed() // refresh scan progress for listeners
	}
}

func (e *Engine) ensureScanner(run bool) {
	cfg := e.Config()
	var msg string
	defer func() {
		if msg != "" {
			e.logf("%s", msg) // outside scanMu: logf notifies listeners that call State
		}
	}()
	e.scanMu.Lock()
	defer e.scanMu.Unlock()

	if e.scanner == nil || e.scanLeague != cfg.LeagueName {
		if e.scanCancel != nil {
			e.scanCancel()
			e.scanCancel = nil
		}
		client := trade.NewClient(e.opt.Edition, cfg.LeagueName, float64(cfg.ScanBudgetPct)/100)
		client.KakaoSearchName = overlay.KakaoSearchName
		client.KakaoBaseClass = func(base string) string { return overlay.LocaleByLang("ko").BaseClass(base) }
		e.scanner = trade.NewScanner(client, filepath.Join(e.dataDir, "exceptional_scan.json"),
			func(s string) { e.logf("%s", s) })
		e.scanner.SetOnChange(e.changed)
		e.scanLeague = cfg.LeagueName
	} else {
		e.scanner.SetBudget(float64(cfg.ScanBudgetPct) / 100)
	}

	covered := cfg.SharedScan && e.shared.Covers(cfg.LeagueName)
	want := cfg.ExceptionalScan && !covered
	switch {
	case !want && e.scanCancel != nil:
		e.scanCancel()
		e.scanCancel = nil
		msg = i18n.T("log.scanStopped")
		if covered {
			msg = i18n.T("log.scanShared")
		}
	case want && run && e.scanCancel == nil:
		ctx, cancel := context.WithCancel(context.Background())
		e.scanCancel = cancel
		go e.scanner.Run(ctx)
	}
}

func (e *Engine) gameDir() string {
	if e.opt.GameDir != "" {
		return e.opt.GameDir
	}
	return filter.GetPoE2GameDir()
}

func (e *Engine) localBase() string {
	return filter.SelectedGameFilter(e.gameDir())
}

func (e *Engine) readBase(ctx context.Context, cfg filter.Config, createFilter bool) (string, []byte, error) {
	if path := e.localBase(); path != "" {
		data, err := os.ReadFile(path)
		if err == nil {
			return path, data, nil
		}
		if createFilter {
			return "", nil, fmt.Errorf(i18n.T("err.originalFilterMissing"), filepath.Base(path))
		}
	}
	path, err := neversink.Ensure(ctx, cfg.Strictness, filepath.Join(e.dataDir, "neversink"), 20*time.Minute, useragent.Value())
	var data []byte
	if err == nil {
		data, err = os.ReadFile(path)
	}
	if err != nil && !createFilter {
		// Market data can still be refreshed without a local rules preview.
		e.logf("%s", err)
		return "", nil, nil
	}
	return path, data, err
}

// run refreshes prices and the in-memory preview. Only one run at a time.
func (e *Engine) run(ctx context.Context) (err error) {
	if !e.runMu.TryLock() {
		return errors.New(i18n.T("err.updateRunning"))
	}
	defer e.runMu.Unlock()
	return e.runLocked(ctx, false)
}

// Regenerate waits for an in-flight price refresh before reading the edited config.
func (e *Engine) Regenerate() {
	if e.regenQueued.Swap(true) {
		return
	}
	go func() {
		e.runMu.Lock()
		defer e.runMu.Unlock()
		e.regenQueued.Store(false)
		select {
		case <-e.stop:
			return
		default:
		}
		if err := e.runLocked(context.Background(), false); err != nil {
			e.logf("[HATA] %v", err)
		}
	}()
}

func (e *Engine) runLocked(ctx context.Context, createFilter bool) (err error) {
	servedRetry := -1 // the retry requests this run has taken care of

	e.stMu.Lock()
	e.st.Running, e.st.LastError = true, ""
	e.stMu.Unlock()
	defer func() {
		e.stMu.Lock()
		e.st.Running = false
		e.lastRunAt = time.Now()
		e.st.LastRunAtMs = e.lastRunAt.UnixMilli()
		if err != nil {
			e.st.LastError, e.st.Step, e.st.Progress = err.Error(), "Hata", 0
			e.failCount++
			e.retryAt = e.lastRunAt.Add(retryDelay(e.failCount))
		} else {
			e.failCount = 0
			if e.retrySeq == servedRetry {
				e.retryAt = time.Time{}
			} else if e.retryAt.IsZero() {
				// Asked for while this run was under way: it did not serve it.
				e.retryAt = e.lastRunAt.Add(retryFirstDelay)
			}
			e.lastOkAt = e.lastRunAt
			e.st.LastOkAtMs = e.lastOkAt.UnixMilli()
		}
		e.st.FailCount = e.failCount
		e.st.NextRetryAtMs = 0
		if !e.retryAt.IsZero() {
			e.st.NextRetryAtMs = e.retryAt.UnixMilli()
		}
		// With Running cleared under the same lock, a move from now on is
		// announced by its own commit (leagueMovedBy).
		moves := e.leagueMoves
		e.leagueMoves = nil
		e.stMu.Unlock()
		for _, m := range moves {
			if e.Config().NotifyEnabled && e.opt.Notify != nil {
				e.opt.Notify(i18n.T("notify.leagueOffTitle", m.To), leagueMoveBody(m))
			}
		}
		e.changed()
	}()
	// A profile store that could not be written does not stop the prices
	// of the league in force from being fetched: the run goes on and is
	// tried again. A run that was asked to write the filter and did so is
	// not reported as failed for it; the retry is asked for instead.
	var profilesErr error
	defer func() {
		switch {
		case err != nil || profilesErr == nil:
		case createFilter:
			e.logf("[HATA] %v", profilesErr)
			e.retrySoon()
		default:
			err = profilesErr
		}
	}()

	// Retries asked for from here on are not this run's to clear.
	e.stMu.Lock()
	servedRetry = e.retrySeq
	e.stMu.Unlock()

	e.refreshLeagues(ctx) // first: it may move an automatic config to a new league
	// And a hand-picked league left over from before this season, which the
	// list on hand may already show without a fetch.
	if _, err := e.adoptCurrentLeague(); err != nil {
		return err
	}
	// Again on every run, for a profile store that could not be written.
	profilesErr = e.moveProfileLeagues()
	cfg := e.Config()
	e.setStep(0.1, i18n.T("step.neversink"))
	basePath, baseRaw, err := e.readBase(ctx, cfg, createFilter)
	if err != nil {
		return err
	}
	// A base filter older than the game's last big patch still names what the
	// patch renamed; those names are brought up to date before anything reads
	// them (see filter.GameNames).
	names := filter.BuiltInGameNames()
	baseContent, adapted := names.AdaptBase(string(baseRaw))
	if len(adapted.Changed) > 0 {
		list := adapted.Changed
		if len(list) > 8 {
			list = append(list[:8:8], "…")
		}
		e.logf("%s", i18n.T("log.baseAdapted", len(adapted.Changed), strings.Join(list, ", "), adapted.Dropped))
	}
	validBases := neversink.BaseTypes(baseContent)

	e.setStep(0.3, i18n.T("step.prices"))
	e.scanMu.Lock()
	scanner, scanLeague := e.scanner, e.scanLeague
	e.scanMu.Unlock()

	// The scan servers' prices, when they cover the league, replace the own
	// scanner's; the scanner is then paused so it stops spending quota.
	var exceptional provider.ExceptionalSource
	if scanner != nil {
		exceptional = scanner
	}
	if cfg.SharedScan {
		sctx, cancel := context.WithTimeout(ctx, time.Minute)
		if err := e.shared.Refresh(sctx, cfg.LeagueName); err != nil {
			e.logf("%s", i18n.T("log.sharedFailed", err))
		}
		cancel()
		if e.shared.Covers(cfg.LeagueName) {
			exceptional = e.shared
		}
		e.ensureScanner(e.started.Load())
	}

	// The shared prices (or the last download of them), then the last prices
	// at hand, while either is recent; past that the prices are collected
	// here, the exchange included, and after that come the league's own last
	// prices of any age. A league that has only just opened has prices
	// nowhere yet: the stand-in league's are used then, collected here and
	// kept while recent, rather than those of a league that has ended. The
	// last prices at hand, whatever their league, stay the final fallback so
	// the filter is never written without prices.
	var chain provider.Chain
	if cfg.SharedScan {
		chain = append(chain,
			provider.SharedPrices{Store: e.shared, League: cfg.LeagueName, MaxAge: recentPrices,
				CachePath: e.snapshotPath(), Exceptional: exceptional, Rename: names.CurrentName},
			provider.Cache{Path: e.snapshotPath(), MaxAge: recentPrices, League: cfg.LeagueName})
	}
	local := provider.Local{
		Options: collector.Options{League: cfg.LeagueName, Log: func(s string) { e.logf("%s", strings.TrimSpace(s)) },
			CX: collector.NewAppCXSource(filepath.Join(e.dataDir, "cx")), Rename: names.CurrentName},
		CachePath: e.snapshotPath(),
	}
	if exceptional != nil {
		local.Exceptional = exceptional
	}
	chain = append(chain, local, provider.Cache{Path: e.snapshotPath(), League: cfg.LeagueName})
	if standIn := standInLeague(cfg.LeagueName); standIn != "" {
		chain = append(chain,
			provider.Cache{Path: e.snapshotPath(), MaxAge: recentPrices, League: standIn},
			provider.Named{As: "stand-in league", Provider: provider.Local{
				Options:   collector.Options{League: standIn, Log: local.Options.Log, CX: local.Options.CX, Rename: names.CurrentName},
				CachePath: e.snapshotPath(),
			}})
	}
	chain = append(chain, provider.Cache{Path: e.snapshotPath()})

	snap, source, err := chain.Get(ctx)
	if err != nil {
		return err
	}
	snap = names.AdaptPrices(snap)
	if snap.League != "" && !strings.EqualFold(strings.TrimSpace(snap.League), strings.TrimSpace(cfg.LeagueName)) {
		e.logf("%s", i18n.T("log.otherLeaguePrices", cfg.LeagueName, snap.League))
	}
	// The base filter is one source of valid base names, the trade item list is
	// the other and it is complete: a base NeverSink never mentions used to be
	// unknown to us, which meant it could not be priced and could not be named
	// in a rule, so it fell through to the catch-all and was always shown.
	tradeBases, berr := trade.EquipmentBaseTypes(ctx, filepath.Join(e.dataDir, "trade_items.json"))
	if berr != nil {
		e.logf("%s", i18n.T("log.basesFailed", berr))
	}
	for _, b := range tradeBases {
		if _, ok := validBases[strings.ToLower(b)]; !ok {
			validBases[strings.ToLower(b)] = b
		}
	}
	names.DropGone(validBases) // the trade list can lag behind the game

	var ex trade.Exceptions
	ex.Valuable, ex.Chance = neversink.ExceptionalBaseLists(baseContent)
	var lowLevel []string
	if len(tradeBases) > 0 {
		lowLevel = trade.LowLevelBases(tradeBases, ex)
		// A price for a base no longer scanned (from a scan server not yet
		// updated, or an older local scan) would go stale unseen.
		keep := map[string]bool{}
		for _, c := range trade.BuildCandidates(tradeBases, ex) {
			keep[c.Base] = true
		}
		cp := *snap
		cp.Exceptional = keptExceptional(snap.Exceptional, keep, ex, names, validBases)
		snap = &cp
	}

	e.snapMu.Lock()
	e.snap, e.validBases = snap, validBases
	e.snapMu.Unlock()

	if scanner != nil {
		scanner.SetMarket(scanMarket(snap, scanLeague))
		scanner.SetHotThreshold(cfg.ThresholdEx(snap.Rates) / 2)
		if len(tradeBases) > 0 {
			scanner.SetCandidates(trade.BuildCandidates(tradeBases, ex))
		}
	}

	var dest string
	soundDir := e.gameDir()
	if createFilter {
		dest, err = e.outputPath(cfg, basePath)
		if err != nil {
			return err
		}
		soundDir = filepath.Dir(dest)
	}
	cfg, missingSounds := cfg.WithoutMissingSoundFiles(soundDir)
	if len(missingSounds) > 0 {
		e.logf("%s", i18n.T("log.soundMissing", strings.Join(missingSounds, ", ")))
	}

	e.setStep(0.7, i18n.T("step.rules"))
	ns := e.ns.set(basePath, baseContent)
	cfg.Stacked = filter.StackedBases(neversink.StackedBases(baseContent))
	cfg.Exotics = neversink.ExoticBlocks(baseContent)
	cfg.LowLevelExceptional = lowLevel
	block, st := filter.GenerateDynamicFilterBlock(cfg, snap, validBases, ns)
	// A value the game does not know makes it refuse the whole filter; one a
	// patch removed is taken out here instead (see filter.SelfCheck).
	// Known classes: the base filter's own and the game's (the base filter
	// names only the classes its rules need).
	block, check := filter.SelfCheck(block, names.AddClasses(neversink.Classes(baseContent)), validBases,
		neversink.LooseBaseTypes(baseContent))
	if len(check.Unknown) > 0 {
		names := check.Unknown
		if len(names) > 8 {
			names = append(names[:8:8], "…")
		}
		msg := i18n.T("warn.filterUnknown", strings.Join(names, ", "), check.Dropped)
		st.Warnings = append(st.Warnings, msg)
		e.logf("%s", msg)
	}

	if createFilter {
		e.setStep(0.85, i18n.T("step.writing"))
		if err := filter.WriteFilterSnapshot(basePath, []byte(filter.RestyleBase(baseContent, cfg, ns)), block, dest); err != nil {
			return err
		}
		key := cfg.FilterKey()
		e.cfgMu.Lock()
		e.writtenKey = key
		e.cfgMu.Unlock()
		_ = prices.WriteFileAtomic(e.filterKeyPath(), []byte(key))
	}

	res := &RunResult{
		FilterPath: dest, PriceSource: source, PricesAtMs: snap.GeneratedAt.UnixMilli(),
		ThresholdEx: st.ThresholdEx, DivineEx: snap.Rates.DivineEx, ChaosEx: snap.Rates.ChaosEx,
		ValuableCurrency: st.ValuableCurrency, CheapCurrency: st.CheapCurrency,
		ValuableUniques: st.ValuableUniques, CheapUniques: st.CheapUniques,
		ValuableExcept: st.ValuableExcept, CheapExcept: st.CheapExcept,
	}
	e.stMu.Lock()
	if !createFilter && e.st.Last != nil {
		res.FilterPath = e.st.Last.FilterPath
	}
	e.st.Last, e.st.Warnings = res, st.Warnings
	e.st.Step, e.st.Progress = i18n.T("step.done"), 1
	e.stMu.Unlock()
	if !createFilter {
		return nil
	}
	e.logf("%s", i18n.T("log.written", st.ValuableCurrency, st.ValuableUniques, st.ValuableExcept))

	e.leagueMu.Lock()
	switched := e.leagueSwitched
	e.leagueSwitched = ""
	e.leagueMu.Unlock()
	// A league moved in this run is told with the filter it wrote, in one
	// notification (the run's end tells it when no filter is written).
	moved := e.takeLeagueMove()
	if cfg.NotifyEnabled && e.opt.Notify != nil {
		name := strings.TrimSuffix(filepath.Base(dest), filepath.Ext(dest))
		body := i18n.T("notify.body", name)
		if moved != nil {
			e.opt.Notify(i18n.T("notify.leagueOffTitle", moved.To), leagueMoveBody(moved)+" "+body)
		} else if switched != "" {
			e.opt.Notify(i18n.T("notify.leagueTitle", switched), body)
		} else {
			e.opt.Notify(i18n.T("notify.title"), body)
		}
	}
	return nil
}

// State returns a snapshot of the current state.
func (e *Engine) State() State {
	cfg := e.Config()
	e.scanMu.Lock()
	scanner, scanning := e.scanner, e.scanCancel != nil
	e.scanMu.Unlock()

	e.stMu.Lock()
	s := e.st
	s.Log = append([]string(nil), e.st.Log...)
	s.Warnings = append([]string(nil), e.st.Warnings...)
	if cfg.AutoUpdateEnabled && !e.lastRunAt.IsZero() {
		s.NextRunAtMs = e.lastRunAt.Add(time.Duration(cfg.AutoUpdateHours) * time.Hour).UnixMilli()
	}
	e.stMu.Unlock()

	e.cfgMu.Lock()
	s.ConfigPending = e.writtenKey != "" && e.writtenKey != cfg.FilterKey()
	e.cfgMu.Unlock()
	s.Shared = e.shared.Status()
	s.SharedUsed = cfg.SharedScan && e.shared.Covers(cfg.LeagueName)
	if scanner != nil {
		ss := scanner.Status()
		s.Scan = ScanState{Enabled: scanning, Candidates: ss.Candidates, Keys: ss.Keys,
			Scanned: ss.Scanned, Valuable: ss.Valuable, Current: ss.Current, Last: ss.Last,
			NextAtMs: ss.NextAt, EtaSec: ss.EtaSec}
	}
	return s
}

// storedPrices reads the last prices kept on disk, or nil without any. A file
// from before a patch that renamed items is read under the new names, as a run
// does (see filter.GameNames.AdaptPrices).
func (e *Engine) storedPrices() *prices.Snapshot {
	snap, err := prices.Load(e.snapshotPath())
	if err != nil || snap == nil {
		return nil
	}
	return filter.BuiltInGameNames().AdaptPrices(snap)
}

// Prices returns the latest price snapshot (from disk before the first update
// of this session), or nil when none has been written yet.
func (e *Engine) Prices() *prices.Snapshot {
	e.snapMu.Lock()
	snap := e.snap
	e.snapMu.Unlock()
	if snap == nil {
		snap = e.storedPrices()
	}
	return snap
}

// SearchItems returns items matching query for the custom lists (max limit).
func (e *Engine) SearchItems(query string, limit int) []insights.SearchItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	e.snapMu.Lock()
	snap, valid := e.snap, e.validBases
	e.snapMu.Unlock()
	if snap == nil {
		snap = e.storedPrices()
	}
	var out []insights.SearchItem
	for _, it := range insights.SearchItems(snap, valid) {
		if strings.Contains(strings.ToLower(it.Name), q) {
			out = append(out, it)
		}
	}
	// Prefix matches first, then by value.
	sort.SliceStable(out, func(i, j int) bool {
		pi := strings.HasPrefix(strings.ToLower(out[i].Name), q)
		pj := strings.HasPrefix(strings.ToLower(out[j].Name), q)
		if pi != pj {
			return pi
		}
		return out[i].PriceExalt > out[j].PriceExalt
	})
	if len(out) > limit {
		out = out[:limit]
	}
	// "Catalyst (all)" and the like come first, on top of the limit.
	return append(insights.Families(q, valid), out...)
}

// ExportScan returns the exceptional scan results in shareable form, so a
// player who has already spent the search budget can pass them on.
func (e *Engine) ExportScan() ([]byte, error) {
	e.scanMu.Lock()
	sc := e.scanner
	e.scanMu.Unlock()
	if sc == nil {
		return nil, errors.New(i18n.T("err.scanOff"))
	}
	return sc.Export()
}

// ImportScan merges someone else's results into ours and reports what changed.
func (e *Engine) ImportScan(data []byte) (trade.ImportResult, error) {
	e.scanMu.Lock()
	sc := e.scanner
	e.scanMu.Unlock()
	if sc == nil {
		return trade.ImportResult{}, errors.New(i18n.T("err.scanOff"))
	}
	res, err := sc.Import(data)
	if err != nil {
		return res, err
	}
	e.logf(i18n.T("log.imported"), res.Added, res.Updated, res.Skipped)
	e.changed()
	return res, nil
}

// FilterPath resolves the game selection for explanations.
func (e *Engine) FilterPath() (string, error) {
	if e.opt.OutPath != "" {
		return e.opt.OutPath, nil
	}
	if path := filter.ActiveGameFilterPath(e.gameDir()); path != "" {
		return path, nil
	}
	return "", errors.New(i18n.T("err.noActiveFilter"))
}

func (e *Engine) outputPath(cfg filter.Config, source string) (string, error) {
	if e.opt.OutPath != "" {
		return e.opt.OutPath, nil
	}
	if e.opt.GameDir != "" {
		return filter.OutputPath(e.opt.GameDir, cfg.FilterName, source)
	}
	return filter.FilterPath(cfg.FilterName, source)
}

// keptExceptional drops the prices of bases no longer scanned: one from a
// scan server not yet updated, or an older local scan, would go stale unseen.
// The trade site's list, which the candidates come from, leaves out some
// bases the game has (1.0's Traps, the higher Swords and Daggers); a price
// for one of those comes from a scan that knew the base, and stays. Only such
// a base joins the known ones (bases), never the game's whole table.
func keptExceptional(all []prices.ExceptionalPrice, candidates map[string]bool, ex trade.Exceptions, names *filter.GameNames, bases map[string]string) []prices.ExceptionalPrice {
	kept := make([]prices.ExceptionalPrice, 0, len(all))
	for _, p := range all {
		if !candidates[p.Base] {
			if _, known := trade.BaseLevel(p.Base); !known || !trade.Scannable(p.Base, ex) || names.Gone(p.Base) {
				continue
			}
			if _, ok := bases[strings.ToLower(p.Base)]; !ok {
				bases[strings.ToLower(p.Base)] = p.Base
			}
		}
		kept = append(kept, p)
	}
	return kept
}

// scanMarket is the rates the own-PC scan converts listing prices with: the
// snapshot's, when they are the scanned league's. With another league's
// prices standing in there are none yet; the scan then waits (nil) rather
// than store values converted with those.
func scanMarket(snap *prices.Snapshot, league string) *prices.Snapshot {
	if snap == nil || strings.TrimSpace(snap.League) == "" || !strings.EqualFold(strings.TrimSpace(snap.League), strings.TrimSpace(league)) {
		return nil // also a snapshot that does not say whose prices it holds
	}
	return snap
}

// standInLeague is the league whose prices stand in while a league has none
// of its own: Standard, which always has a market. Standard itself has no
// stand-in.
func standInLeague(league string) string {
	if strings.EqualFold(strings.TrimSpace(league), "Standard") {
		return ""
	}
	return "Standard"
}
