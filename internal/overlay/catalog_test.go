package overlay

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"

	"poe2filter/internal/filter"
	"poe2filter/internal/trade"
)

func catalogHasBase(c Catalog, group, base string) bool {
	for _, g := range c.Items {
		for _, e := range g.Entries {
			if e.Name == "" && e.Type == base && (group == "" || g.ID == group) {
				return true
			}
		}
	}
	return false
}

// The trade site's item list leaves out bases the game has. The catalog
// carries them in a group of their own, and never one the site lists.
func TestCatalogAddsTheGameBasesTheListLacks(t *testing.T) {
	for _, base := range []string{"Greatsword", "Heavy Trap"} {
		if _, ok := trade.BaseLevel(base); !ok {
			t.Fatalf("%s is not in the base table any more: pick another base for this test", base)
		}
	}
	listed := []ItemGroup{{ID: "weapon", Entries: []ItemEntry{
		{Type: "greatsword"},                      // the site's own spelling wins
		{Type: "Heavy Trap", Name: "Some Unique"}, // a unique on the base does not list the base
	}}}
	got := Catalog{Items: withGameBases(listed)}
	if len(got.Items) != 2 || len(got.Items[0].Entries) != 2 || got.Items[1].ID != GameBasesGroup {
		t.Fatalf("groups: %+v", got.Items)
	}
	if !catalogHasBase(got, GameBasesGroup, "Heavy Trap") || catalogHasBase(got, GameBasesGroup, "Greatsword") {
		t.Errorf("Heavy Trap added %v, Greatsword added again %v", catalogHasBase(got, GameBasesGroup, "Heavy Trap"), catalogHasBase(got, GameBasesGroup, "Greatsword"))
	}
	if n := len(got.Items[1].Entries); n != len(trade.BaseNames())-1 {
		t.Errorf("%d bases added, want %d", n, len(trade.BaseNames())-1)
	}
	if len(listed) != 1 {
		t.Errorf("the list given was changed: %d groups", len(listed))
	}
	// A list that has every base gets no extra group.
	var all []ItemEntry
	for _, base := range trade.BaseNames() {
		all = append(all, ItemEntry{Type: base})
	}
	if groups := withGameBases([]ItemGroup{{ID: "all", Entries: all}}); len(groups) != 1 {
		t.Errorf("complete list: %d groups", len(groups))
	}
}

// The files are fetched once a day; a refresh asked for by hand fetches them
// again, leaving alone a file that is under a minute old.
func TestRefreshFetchesTheCatalogAgain(t *testing.T) {
	version, hits := "one", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if path.Base(r.URL.Path) == "items" {
			fmt.Fprintf(w, `{"result":[{"id":"weapon","label":"Weapons","entries":[{"type":"Base %s"}]}]}`, version)
			return
		}
		_, _ = io.WriteString(w, `{"result":[]}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	open := func() *CatalogStore {
		s := NewCatalogStore(dir)
		s.base = srv.URL
		return s
	}
	s := open()
	c, err := s.Load(context.Background())
	if err != nil || !catalogHasBase(c, "weapon", "Base one") || hits != 4 {
		t.Fatalf("first load: %v, base one %v, %d requests", err, catalogHasBase(c, "weapon", "Base one"), hits)
	}
	if !catalogHasBase(c, GameBasesGroup, "Heavy Trap") {
		t.Errorf("the loaded catalog lacks the game's bases")
	}
	version = "two"
	// Another start within the day reads the stored files.
	if c, err = open().Load(context.Background()); err != nil || !catalogHasBase(c, "weapon", "Base one") || hits != 4 {
		t.Fatalf("second start: %v, %d requests", err, hits)
	}
	// A refresh right after a fetch asks for nothing.
	if c, err = s.Refresh(context.Background()); err != nil || !catalogHasBase(c, "weapon", "Base one") || hits != 4 {
		t.Fatalf("refresh of fresh files: %v, %d requests", err, hits)
	}
	old := time.Now().Add(-2 * time.Minute)
	files, _ := filepath.Glob(filepath.Join(dir, "data", "*.json"))
	if len(files) != 4 {
		t.Fatalf("stored files: %v", files)
	}
	for _, f := range files {
		if err := os.Chtimes(f, old, old); err != nil {
			t.Fatal(err)
		}
	}
	// A plain load still reads them (they are not a day old)...
	if c, err = open().Load(context.Background()); err != nil || !catalogHasBase(c, "weapon", "Base one") || hits != 4 {
		t.Fatalf("load of two minute old files: %v, %d requests", err, hits)
	}
	// ...a refresh fetches them.
	if c, err = s.Refresh(context.Background()); err != nil || !catalogHasBase(c, "weapon", "Base two") || hits != 8 {
		t.Fatalf("refresh: %v, base two %v, %d requests", err, catalogHasBase(c, "weapon", "Base two"), hits)
	}
	// With the site unreachable a refresh keeps the stored copy.
	srv.Close()
	for _, f := range files {
		_ = os.Chtimes(f, old, old)
	}
	if c, err = s.Refresh(context.Background()); err != nil || !catalogHasBase(c, "weapon", "Base two") {
		t.Fatalf("refresh without the site: %v", err)
	}
}

func TestCurrenciesFromStaticData(t *testing.T) {
	raw := `{"result":[{"id":"Currency","entries":[
		{"id":"divine","text":"Divine Orb","image":"/gen/image/abc/CurrencyModValues.png"},
		{"id":"sep","text":""},
		{"id":"exalted","text":"Exalted Orb","image":"https://example.test/ex.png"}]},
		{"id":"Misc","entries":[{"id":"divine","text":"Duplicate","image":"/x.png"}]}]}`
	var static response[staticGroup]
	if err := json.Unmarshal([]byte(raw), &static); err != nil {
		t.Fatal(err)
	}
	got := currenciesFrom(static.Result)
	if len(got) != 2 || got[0].Image != "https://web.poecdn.com/gen/image/abc/CurrencyModValues.png" || got[0].Text != "Divine Orb" || got[1].Image != "https://example.test/ex.png" {
		t.Fatalf("currencies = %+v", got)
	}
}

// The first start of a new app version fetches the lists again, once; a
// start that could not reach the site tries again the next time.
func TestCatalogIsFetchedAgainForANewAppVersion(t *testing.T) {
	version, hits, down := "one", 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		hits++
		if path.Base(r.URL.Path) == "items" {
			fmt.Fprintf(w, `{"result":[{"id":"weapon","label":"Weapons","entries":[{"type":"Base %s"}]}]}`, version)
			return
		}
		_, _ = io.WriteString(w, `{"result":[]}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	start := func(app string) (Catalog, error) {
		s := NewCatalogStore(dir)
		s.base = srv.URL
		s.FetchAgainFor(app)
		return s.Load(context.Background())
	}
	age := func() {
		old := time.Now().Add(-3 * time.Hour)
		files, _ := filepath.Glob(filepath.Join(dir, "data", "*.json"))
		for _, f := range files {
			if err := os.Chtimes(f, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	if c, err := start("1.0.0"); err != nil || !catalogHasBase(c, "weapon", "Base one") || hits != 4 {
		t.Fatalf("first start: %v, %d requests", err, hits)
	}
	version = "two"
	age()
	// The same version again: the stored lists of the day.
	if c, err := start("1.0.0"); err != nil || !catalogHasBase(c, "weapon", "Base one") || hits != 4 {
		t.Fatalf("same version: %v, %d requests", err, hits)
	}
	// A new version without the site: the stored lists, and no settled key.
	down = true
	if c, err := start("1.0.1"); err != nil || !catalogHasBase(c, "weapon", "Base one") {
		t.Fatalf("new version, site down: %v", err)
	}
	// The next start reaches the site and fetches.
	down = false
	if c, err := start("1.0.1"); err != nil || !catalogHasBase(c, "weapon", "Base two") || hits != 8 {
		t.Fatalf("new version: %v, base two %v, %d requests", err, catalogHasBase(c, "weapon", "Base two"), hits)
	}
	version = "three"
	age()
	// And then no more for this version.
	if c, err := start("1.0.1"); err != nil || !catalogHasBase(c, "weapon", "Base two") || hits != 8 {
		t.Fatalf("new version, later start: %v, %d requests", err, hits)
	}
}

// A language edition's modifier list is fetched again for a new app version
// as well, on its own note: the English store settling its key does not
// count for it, and once fetched it is not fetched on every start.
func TestLocaleCatalogIsFetchedAgainForANewAppVersion(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.WriteString(w, `{"result":[]}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	start := func(app string, locale bool) {
		t.Helper()
		s := NewCatalogStore(dir)
		if locale {
			s = NewLocaleCatalogStore(dir, "ko")
		}
		s.base = srv.URL
		s.FetchAgainFor(app)
		if _, err := s.Load(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	age := func() {
		old := time.Now().Add(-3 * time.Hour)
		files, _ := filepath.Glob(filepath.Join(dir, "data", "*.json"))
		for _, f := range files {
			if err := os.Chtimes(f, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	start("1.0.0", true)
	start("1.0.0", false)
	if hits != 5 {
		t.Fatalf("first starts: %d requests, want 1 for the language and 4 for the English lists", hits)
	}
	age()
	start("1.0.0", true)
	if hits != 5 {
		t.Fatalf("same version: %d requests, the language's list was fetched again", hits)
	}
	// The new version: the English store goes first and settles its key.
	start("1.1.0", false)
	start("1.1.0", true)
	if hits != 10 {
		t.Fatalf("new version: %d requests, want 4 and 1 more", hits)
	}
}

// A stored copy that stands in for a failed fetch does not settle the new
// version: the next start asks the site again.
func TestFailedRefreshKeepsTheVersionOpen(t *testing.T) {
	down, hits := true, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		hits++
		_, _ = io.WriteString(w, `{"result":[]}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	stored := filepath.Join(dir, "data", "trade_stats.ko.kakao.json")
	if err := os.MkdirAll(filepath.Dir(stored), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stored, []byte(`{"result":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	set := func(age time.Duration) {
		at := time.Now().Add(-age)
		if err := os.Chtimes(stored, at, at); err != nil {
			t.Fatal(err)
		}
	}
	start := func() {
		t.Helper()
		s := NewLocaleCatalogStore(dir, "ko")
		s.base = srv.URL
		s.FetchAgainFor("2.0.0")
		if _, err := s.Load(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	set(90 * time.Second) // fetched by the version before, just before the update
	start()
	down = false
	set(3 * time.Hour)
	start()
	if hits != 1 {
		t.Fatalf("%d requests after the site came back, want 1", hits)
	}
}

// An app that stays open fetches the lists again once they are a day old,
// and sooner when it is asked to. The new catalog replaces the one in use
// only when every list came, and a site that does not answer is left alone
// for a while.
func TestRenewFetchesTheListsAgain(t *testing.T) {
	version, hits, tries, down := "one", 0, 0, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tries++
		if down {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		hits++
		if path.Base(r.URL.Path) == "items" {
			fmt.Fprintf(w, `{"result":[{"id":"weapon","label":"Weapons","entries":[{"type":"Base %s"}]}]}`, version)
			return
		}
		_, _ = io.WriteString(w, `{"result":[]}`)
	}))
	defer srv.Close()
	dir := t.TempDir()
	age := func(d time.Duration) {
		t.Helper()
		old := time.Now().Add(-d)
		files, _ := filepath.Glob(filepath.Join(dir, "data", "*.json"))
		for _, f := range files {
			if err := os.Chtimes(f, old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	has := func(s *CatalogStore, base string) bool {
		c, err := s.Load(context.Background())
		return err == nil && catalogHasBase(c, "weapon", base)
	}
	ctx, now := context.Background(), time.Now()
	s := NewCatalogStore(dir)
	s.base = srv.URL
	if !has(s, "Base one") || hits != 4 {
		t.Fatalf("first load: %d requests", hits)
	}
	version = "two"

	// Fresh lists: nothing to do, asked or not.
	if s.Renew(ctx, time.Time{}) || s.Renew(ctx, now.Add(-time.Minute)) || hits != 4 {
		t.Fatalf("fresh lists were fetched again: %d requests", hits)
	}
	// Three hours old: not due by age, nor by a time before they were
	// fetched, nor by a time still ahead.
	age(3 * time.Hour)
	if s.Renew(ctx, time.Time{}) || s.Renew(ctx, now.Add(-5*time.Hour)) || s.Renew(ctx, now.Add(time.Hour)) || hits != 4 {
		t.Fatalf("lists that were not due were fetched again: %d requests", hits)
	}
	// Asked for lists newer than an hour ago: fetched, and in use at once.
	if !s.Renew(ctx, now.Add(-time.Hour)) || hits != 8 || !has(s, "Base two") {
		t.Fatalf("asked: %d requests, base two %v", hits, has(s, "Base two"))
	}
	if s.Renew(ctx, now.Add(-time.Hour)) || hits != 8 {
		t.Fatalf("the same request fetched twice: %d requests", hits)
	}
	// A day old: fetched without being asked.
	version = "three"
	age(25 * time.Hour)
	if !s.Renew(ctx, time.Time{}) || hits != 12 || !has(s, "Base three") {
		t.Fatalf("a day old: %d requests, base three %v", hits, has(s, "Base three"))
	}
	// The site is down: the catalog in use stays, and the site is left
	// alone for a while.
	version, down = "four", true
	age(25 * time.Hour)
	before := tries
	if s.Renew(ctx, time.Time{}) || !has(s, "Base three") || tries == before {
		t.Fatalf("site down: renewed, or never tried (%d tries)", tries-before)
	}
	before = tries
	if s.Renew(ctx, time.Time{}) || tries != before {
		t.Fatalf("site down: tried again at once (%d tries)", tries-before)
	}
	// A store that has not read the lists yet fetches them with its first
	// load.
	down = false
	age(3 * time.Hour)
	unread := NewCatalogStore(dir)
	unread.base = srv.URL
	before = hits
	if unread.Renew(ctx, now.Add(-time.Hour)) || hits != before {
		t.Fatalf("an unread store fetched in Renew: %d requests", hits-before)
	}
	if !has(unread, "Base four") || hits != before+4 {
		t.Fatalf("first load after being asked: %d requests", hits-before)
	}
}

// A failed fetch leaves the lists of before a patch in use. Their currencies
// go by the names the game has now, once each; an equipment base keeps the
// trade site's spelling, which is what its search knows.
func TestStoredListsGiveCurrenciesTheirCurrentNames(t *testing.T) {
	dir := t.TempDir()
	data := filepath.Join(dir, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"stats":   `{"result":[]}`,
		"filters": `{"result":[]}`,
		"items": `{"result":[{"id":"currency","entries":[{"type":"Crimson Copper","text":"Crimson Copper"},` +
			`{"type":"Sanguar Resin","text":"Sanguar Resin"},{"type":"Crimson Silver","text":"Crimson Silver"}]},` +
			`{"id":"armour","entries":[{"type":"Armoured Cap","text":"Armoured Cap"}]}]}`,
		"static": `{"result":[{"id":"Currency","entries":[{"id":"crimson-silver","text":"Crimson Silver","image":"/s.png"},` +
			`{"id":"crimson-copper","text":"Crimson Copper","image":"/c.png"},{"id":"sanguar-resin","text":"Sanguar Resin","image":"/r.png"}]}]}`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(data, "trade_"+name+".json"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	store := NewCatalogStore(dir)
	store.Rename = filter.BuiltInGameNames().CurrentName
	c, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var currency, armour []string
	for _, g := range c.Items {
		for _, e := range g.Entries {
			switch g.ID {
			case "currency":
				currency = append(currency, e.Type+"/"+e.Text)
			case "armour":
				armour = append(armour, e.Type)
			}
		}
	}
	if got := fmt.Sprint(currency); got != "[Sanguar Resin/Sanguar Resin Sanguar Oil/Sanguar Oil]" {
		t.Errorf("currency items %s", got)
	}
	if got := fmt.Sprint(armour); got != "[Armoured Cap]" {
		t.Errorf("armour %s", got)
	}
	var static []string
	for _, e := range c.Currencies {
		static = append(static, e.ID+" "+e.Text)
	}
	if got := fmt.Sprint(static); got != "[crimson-silver Sanguar Oil sanguar-resin Sanguar Resin]" {
		t.Errorf("currencies %s", got)
	}
	if id := c.exchangeID(Item{Rarity: "currency", BaseType: "Sanguar Oil"}); id != "crimson-silver" {
		t.Errorf("Sanguar Oil trades as %q", id)
	}
}
