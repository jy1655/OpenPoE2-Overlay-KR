package guides

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEntryKey(t *testing.T) {
	for title, want := range map[string][3]string{
		"Content Update 1.0.0 — Path of Exile 2: Full Release": {"1.0.0", "1.0.0", "patch"},
		"콘텐츠 업데이트 1.0.0 — 패스 오브 엑자일 2: 정식 출시":                  {"1.0.0", "1.0.0", "patch"},
		"0.5.5h Patch Notes": {"0.5.5h", "0.5.5h", "patch"},
		"0.5.5h 패치 노트":       {"0.5.5h", "0.5.5h", "patch"},
		"0.5.5 Hotfix 10":    {"0.5.5 hotfix 10", "0.5.5", "hotfix"},
		"0.5.5 핫픽스 10":       {"0.5.5 hotfix 10", "0.5.5", "hotfix"},
		"0.5.5f 핫픽스":         {"0.5.5f hotfix", "0.5.5f", "hotfix"},
		"0.5.5b ~ 0.5.5f 패치 노트 및 핫픽스 통합 안내": {"0.5.5b~0.5.5f bundle", "0.5.5b~0.5.5f", "bundle"},
		"0.5.5 패치 노트 및 핫픽스 통합 안내":           {"0.5.5 bundle", "0.5.5", "bundle"},
	} {
		key, version, kind, ok := EntryKey(title)
		if !ok || key != want[0] || version != want[1] || kind != want[2] {
			t.Errorf("EntryKey(%q) = %q %q %q %v, want %v", title, key, version, kind, ok, want)
		}
	}
	for _, title := range []string{"0.5.5h 서버 재시작", "0.5.5h Restart", "Server Maintenance", "패스 오브 엑자일 2 얼리 엑세스 게시판 정보 안내", "0.5.4e Maintenance"} {
		if key, _, _, ok := EntryKey(title); ok {
			t.Errorf("EntryKey(%q) = %q, want skipped", title, key)
		}
	}
}

func TestParseCommunityList(t *testing.T) {
	list, docs, err := ParseCommunityList(readFixture(t, "community_ko.json"), CommunityKO)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	src := list[0]
	if src.ID != "1278" || src.Kind != "community" || src.URL != "https://poe2.kakaogames.com/community/post/1278" || !strings.Contains(src.Title, "1.0.0") {
		t.Errorf("source = %+v", src)
	}
	if got := time.UnixMilli(src.Date).UTC().Format(time.RFC3339); got != "2026-12-10T04:37:08Z" {
		t.Errorf("date = %s", got)
	}
	lines := docs["1278"]
	if len(lines) != 14 {
		t.Fatalf("lines = %d: %+v", len(lines), lines)
	}
	if lines[0].Kind != "heading" || lines[0].Level != 1 || lines[1].Kind != "text" {
		t.Errorf("head lines = %+v", lines[:2])
	}
	if l := lines[3]; l.Kind != "item" || l.Level != 1 || l.Section != "활 스킬 변경 사항" || !strings.HasPrefix(l.Text, "폭발 화살:") {
		t.Errorf("first item = %+v", l)
	}
	if l := lines[11]; l.Kind != "heading" || !strings.HasPrefix(l.Text, "버그 수정") {
		t.Errorf("bug fix heading = %+v", l)
	}

	en, enDocs, err := ParseCommunityList(readFixture(t, "community_en.json"), CommunityEN)
	if err != nil || len(en) != 1 || en[0].ID != "683" || len(enDocs["683"]) != 14 {
		t.Fatalf("en = %+v, %d lines, %v", en, len(enDocs["683"]), err)
	}
}

func TestParseForumList(t *testing.T) {
	ko := ParseForumList(readFixture(t, "forum_list_ko.html"), ForumKO)
	if len(ko) != 5 {
		t.Fatalf("ko threads = %d", len(ko))
	}
	if ko[0].ID != "4016122" || ko[0].Title != "0.5.5b ~ 0.5.5f 패치 노트 및 핫픽스 통합 안내" || ko[0].URL != "https://poe.kakaogames.com/forum/view-thread/4016122" {
		t.Errorf("ko[0] = %+v", ko[0])
	}
	if got := time.UnixMilli(ko[0].Date).UTC().Format("2006-01-02 15:04:05"); got != "2026-11-17 08:15:56" {
		t.Errorf("ko date = %s", got)
	}
	en := ParseForumList(readFixture(t, "forum_list_en.html"), ForumEN)
	if len(en) != 5 || en[0].Title != "Content Update 1.0.0 — Path of Exile 2: Full Release" {
		t.Fatalf("en = %+v", en)
	}
	if got := time.UnixMilli(en[0].Date).UTC().Format("2006-01-02 15:04:05"); got != "2026-12-08 10:49:05" {
		t.Errorf("en date = %s", got)
	}
}

func TestForumThreadLines(t *testing.T) {
	lines := ForumThreadLines(readFixture(t, "forum_thread_ko.html"))
	var got []string
	for _, l := range lines {
		got = append(got, l.Kind+":"+l.Text)
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{
		"heading:콘텐츠 업데이트 0.5.5 — 패스 오브 엑자일 2: 금단의 의식",
		"item:새로운 경제가 적용되는 금단의 의식 이벤트 리그에서 새롭게 시작하십시오.",
		"heading:Updates for 2026-09-04",
		"heading:엔드게임 변경 사항",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in\n%s", want, joined)
		}
	}
	for _, unwanted := range []string{"margin", "스포일러", "상단으로 돌아가기", "item:의식 변경 사항", "심화되는", "게시판 색인"} {
		if strings.Contains(joined, unwanted) {
			t.Errorf("unwanted %q in\n%s", unwanted, joined)
		}
	}
	last := lines[len(lines)-1]
	if last.Kind != "item" || last.Section != "엔드게임 변경 사항" || !strings.Contains(last.Text, "새로운 고대의 타락 선택지로") {
		t.Errorf("last line = %+v", last)
	}
}

func TestMergeEntries(t *testing.T) {
	koC, _, _ := ParseCommunityList(readFixture(t, "community_ko.json"), CommunityKO)
	enC, _, _ := ParseCommunityList(readFixture(t, "community_en.json"), CommunityEN)
	entries := MergeEntries(map[string][]PatchSource{
		"ko": append(koC, ParseForumList(readFixture(t, "forum_list_ko.html"), ForumKO)...),
		"en": append(ParseForumList(readFixture(t, "forum_list_en.html"), ForumEN), enC...),
	})
	var keys []string
	for _, e := range entries {
		keys = append(keys, e.Key)
	}
	// Restarts and board notices are left out; newest first.
	if got := strings.Join(keys, ","); got != "1.0.0,0.5.5h,0.5.5b~0.5.5f bundle,0.5.5f hotfix,0.5.5" {
		t.Errorf("keys = %s", got)
	}
	first := entries[0]
	if first.Key != "1.0.0" || first.KO == nil || first.EN == nil {
		t.Fatalf("1.0.0 = %+v", first)
	}
	// The community post wins over the forum thread that links to it.
	if first.EN.Kind != "community" || first.EN.ID != "683" || first.KO.ID != "1278" {
		t.Errorf("1.0.0 sources = %+v / %+v", first.KO, first.EN)
	}
	i := slices.IndexFunc(entries, func(e PatchEntry) bool { return e.Key == "0.5.5h" })
	if i < 0 || entries[i].KO == nil || entries[i].EN == nil || entries[i].KO.ID != "4016671" || entries[i].EN.ID != "4016665" {
		t.Errorf("0.5.5h not paired: %+v", entries)
	}
	if slices.ContainsFunc(entries, func(e PatchEntry) bool { return strings.Contains(e.Key, "restart") }) {
		t.Error("restart threads should be left out")
	}
}

func TestClassify(t *testing.T) {
	cases := map[string][]string{
		// Korean, from the 1.0.0 notes.
		"폭발 화살: 기본 마나 소모가 20% 감소했습니다.":                                     {TagBuff},
		"번개 화살: 이제 공격 속도가 기본 수치의 100%입니다(변경 전: 90%).":                      {TagBuff},
		"독 폭발 화살: 이제 중독 지속시간이 4초입니다(변경 전: 3초).":                            {TagBuff},
		"저격: 얼어붙은 폭발은 젬 레벨 3-20에서 484-2337%(변경 전: 764-3067%)의 공격 피해를 줍니다.": {TagNerf},
		"이동 거리가 15% 감소했습니다.":                                               {TagNerf},
		"재사용 대기시간이 4초에서 6초로 늘어났습니다.":                                       {TagNerf},
		"화살비: 이제 격분 충전을 소모하면 화살을 더 자주 발사합니다.":                              {TagChange},
		"신규 혈통 보조: 검은혀의 책망":                                                {TagNew},
		"얼음 화살: 이제 5등급 스킬 젬으로 제공됩니다.":                                      {TagChange},
		// English, from the same notes.
		"Detonating Arrow: Base Mana cost has been reduced by 20%.":                            {TagBuff},
		"Lightning Arrow: Attack speed is now 100% of base (previously 90%).":                  {TagBuff},
		"Poisonburst Arrow: Poison duration is 4 seconds (previously 3).":                      {TagBuff},
		"Snipe: Icy Blast Explosions now deal 484-2337% Attack Damage (previously 764-3067%).": {TagNerf},
		"Cooldown changed from 4 to 6 seconds.":                                                {TagNerf},
		"Added a new Lineage Support: Blackgleam's Reproach.":                                  {TagNew},
		"Ice Shot: Now offered as a Tier 5 Skill Gem.":                                         {TagChange},
		"Fixed a bug where Ice Shot could hit twice.":                                          nil,
		"Rain of Arrows: Arrows land faster":                                                   nil,
	}
	for text, want := range cases {
		got := Classify(PatchLine{Kind: "item", Text: text})
		if !slices.Equal(got, want) {
			t.Errorf("Classify(%q) = %v, want %v", text, got, want)
		}
	}
	if tags := Classify(PatchLine{Kind: "item", Text: "Damage increased by 10%.", Section: "Bug Fixes — Character"}); tags != nil {
		t.Errorf("bug-fix section line tagged %v", tags)
	}
	if tags := Classify(PatchLine{Kind: "heading", Text: "New Class: The Duelist"}); tags != nil {
		t.Errorf("heading tagged %v", tags)
	}
}

func TestGemMatcher(t *testing.T) {
	m := NewGemMatcher(
		map[string]string{"폭발 화살": "Detonating Arrow", "번개 화살": "Lightning Arrow", "분노": "Rage", "얼음 물기 I": "Ice Bite I", "화살": "Arrow"},
		map[string]bool{"얼음 물기 I": true, "Ice Bite I": true},
	)
	refs := m.Find("폭발 화살: 기본 마나 소모가 20% 감소했습니다. 번개 화살과 얼음 물기 I 보조도 바뀝니다. 분노")
	var names []string
	for _, r := range refs {
		names = append(names, r.NameKO)
	}
	if got := strings.Join(names, ","); got != "폭발 화살,번개 화살,얼음 물기 I" {
		t.Errorf("ko refs = %s", got)
	}
	if !refs[2].Support || refs[0].Support || refs[0].NameEN != "Detonating Arrow" {
		t.Errorf("ref details = %+v", refs)
	}
	// English names match whole words only; short names are not matched.
	en := m.Find("Lightning Arrow now chains. Lightning Arrowhead is a new item. Rage is unchanged.")
	if len(en) != 1 || en[0].Name != "Lightning Arrow" || en[0].NameKO != "번개 화살" {
		t.Errorf("en refs = %+v", en)
	}
	if got := m.Find("Lightning Arrowhead"); len(got) != 0 {
		t.Errorf("partial word matched: %+v", got)
	}
}

// fixtureSites serves the four list sources and two threads, counting the
// requests.
func fixtureSites(t *testing.T, hits *atomic.Int32, fail *atomic.Bool) *httptest.Server {
	t.Helper()
	files := map[string]string{
		"poe2.kakaogames.com/internal-api/community/posts": "community_ko.json",
		"pathofexile2.com/internal-api/community/posts":    "community_en.json",
		"poe.kakaogames.com/forum/view-forum/patch-notes2": "forum_list_ko.html",
		"www.pathofexile.com/forum/view-forum/2212":        "forum_list_en.html",
		"poe.kakaogames.com/forum/view-thread/4000849":     "forum_thread_ko.html",
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if fail != nil && fail.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "OpenPoE2-Overlay-KR/") {
			http.Error(w, "no user agent", http.StatusForbidden)
			return
		}
		name, ok := files[r.Header.Get("X-Original-Host")+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(readFixture(t, name))
	}))
}

// hostRewrite sends every request to the test server, keeping the host the
// fetcher asked for in a header.
type hostRewrite struct{ to string }

func (h hostRewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	target, _ := http.NewRequestWithContext(req.Context(), req.Method, h.to+req.URL.RequestURI(), nil)
	target.Header = req.Header.Clone()
	target.Header.Set("X-Original-Host", req.URL.Host)
	return http.DefaultTransport.RoundTrip(target)
}

func TestFetcherCache(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	srv := fixtureSites(t, &hits, &fail)
	defer srv.Close()

	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	f := NewFetcher(t.TempDir())
	f.Gap = 0
	f.Now = func() time.Time { return now }
	f.Client = &http.Client{Transport: hostRewrite{srv.URL}}
	ctx := context.Background()

	idx := f.Index(ctx, false)
	if len(idx.Errors) != 0 || hits.Load() != 4 {
		t.Fatalf("first index: %d requests, errors %v", hits.Load(), idx.Errors)
	}
	if len(idx.Entries) == 0 || idx.Entries[0].Key != "1.0.0" {
		t.Fatalf("entries = %+v", idx.Entries)
	}
	// Within ListTTL nothing is asked again.
	now = now.Add(ListTTL - time.Minute)
	if f.Index(ctx, false); hits.Load() != 4 {
		t.Errorf("cached index asked again: %d requests", hits.Load())
	}
	// A community post came with the list: opening it asks nothing.
	doc, err := f.Doc(ctx, *idx.Entries[0].KO, false)
	if err != nil || len(doc.Lines) != 14 || hits.Load() != 4 {
		t.Errorf("community doc: %d lines, %d requests, %v", len(doc.Lines), hits.Load(), err)
	}
	// A forum thread is fetched once, then read from the cache.
	thread := PatchSource{Kind: "forum", Host: ForumKO, ID: "4000849", Title: "0.5.5 패치 노트"}
	if doc, err = f.Doc(ctx, thread, false); err != nil || len(doc.Lines) == 0 || hits.Load() != 5 {
		t.Fatalf("thread: %v, %d requests", err, hits.Load())
	}
	if _, err = f.Doc(ctx, thread, false); err != nil || hits.Load() != 5 {
		t.Errorf("cached thread asked again: %d requests", hits.Load())
	}
	// After the TTL with the sites down, the last lists stay in use and the
	// failures are reported.
	now = now.Add(ListTTL)
	fail.Store(true)
	idx = f.Index(ctx, false)
	if len(idx.Errors) != 4 || len(idx.Entries) == 0 || idx.Entries[0].Key != "1.0.0" {
		t.Errorf("stale index: errors %v, %d entries", idx.Errors, len(idx.Entries))
	}
	now = now.Add(DocTTL)
	if doc, err = f.Doc(ctx, thread, false); err != nil || len(doc.Lines) == 0 {
		t.Errorf("stale thread should fall back to the cache: %v", err)
	}
}

func TestFreshLegacyDocRefreshesOnceAndKeepsOfflineText(t *testing.T) {
	var hits atomic.Int32
	var fail atomic.Bool
	srv := fixtureSites(t, &hits, &fail)
	defer srv.Close()
	f := NewFetcher(t.TempDir())
	f.Gap = 0
	f.Client = &http.Client{Transport: hostRewrite{srv.URL}}
	thread := PatchSource{Kind: "forum", Host: ForumKO, ID: "4000849", Title: "0.5.5 패치 노트"}
	path := f.path("doc", thread.Kind, hostOf(thread.Host), thread.ID)
	// The previous parser persisted these fields and discarded image nodes.
	legacy := map[string]any{"fetchedAt": f.Now().UnixMilli(), "title": thread.Title, "lines": []PatchLine{{Kind: "text", Text: "Offline copy"}}}
	if err := f.writeJSON(path, legacy); err != nil {
		t.Fatal(err)
	}
	fail.Store(true)
	doc, err := f.Doc(t.Context(), thread, false)
	if err != nil || len(doc.Lines) != 1 || doc.Lines[0].Text != "Offline copy" || hits.Load() != 1 {
		t.Fatalf("offline open: lines=%v requests=%d err=%v", doc.Lines, hits.Load(), err)
	}
	fail.Store(false)
	for range 2 {
		doc, err = f.Doc(t.Context(), thread, false)
		if err != nil || !slices.ContainsFunc(doc.Lines, func(l PatchLine) bool { return l.Kind == "image" && l.ImageURL != "" }) {
			t.Fatalf("online open: missing image, err=%v", err)
		}
		if hits.Load() != 2 {
			t.Fatalf("expected one successful refresh, total requests=%d", hits.Load())
		}
	}
}
