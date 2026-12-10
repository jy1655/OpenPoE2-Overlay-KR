package overlay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Whisper texts as poe.kakaogames.com/api/trade2/fetch gave them in
// listing.whisper on 2026-12-10 (Standard, realm poe2), the "@Name " target
// in front taken off.
func TestParseTradeWhisperFromTheTradeSite(t *testing.T) {
	cases := []struct {
		text string
		want TradeWhisper
	}{
		{
			`안녕하세요, 1 exalted(으)로 올려놓은 Standard 리그의 망각 선회 자수정 반지(을)를 구매하고 싶습니다 (보관함 탭 "~price 1 exalted", 위치: 왼쪽 5, 상단 14)`,
			TradeWhisper{Lang: "ko", Item: "망각 선회 자수정 반지", HasPrice: true, Amount: 1, Currency: "exalted", League: "Standard", HasPosition: true, Tab: "~price 1 exalted", X: 5, Y: 14},
		},
		{
			`안녕하세요, 1 exalted(으)로 올려놓은 Standard 리그의 명예로운 단지 유물 - 윤택(을)를 구매하고 싶습니다 (보관함 탭 "~price 1 exalted", 위치: 왼쪽 1, 상단 1)`,
			TradeWhisper{Lang: "ko", Item: "명예로운 단지 유물 - 윤택", HasPrice: true, Amount: 1, Currency: "exalted", League: "Standard", HasPosition: true, Tab: "~price 1 exalted", X: 1, Y: 1},
		},
		{
			`안녕하세요, 1 exalted(으)로 올려놓은 Standard 리그의 야수의 유지 루비 반지(을)를 구매하고 싶습니다 (보관함 탭 "~b/o 1 exalted", 위치: 왼쪽 24, 상단 8)`,
			TradeWhisper{Lang: "ko", Item: "야수의 유지 루비 반지", HasPrice: true, Amount: 1, Currency: "exalted", League: "Standard", HasPosition: true, Tab: "~b/o 1 exalted", X: 24, Y: 8},
		},
		{
			`Hi, I would like to buy your Armageddon Refuge Chiseled Targe listed for 1 exalted in Standard (stash tab "~price 1 exalted D"; position: left 1, top 17)`,
			TradeWhisper{Lang: "en", Item: "Armageddon Refuge Chiseled Targe", HasPrice: true, Amount: 1, Currency: "exalted", League: "Standard", HasPosition: true, Tab: "~price 1 exalted D", X: 1, Y: 17},
		},
		{
			`Hi, I would like to buy your Uncut Skill Gem (Level 9) listed for 1 exalted in Standard (stash tab "                     SEL  C"; position: left 8, top 1)`,
			TradeWhisper{Lang: "en", Item: "Uncut Skill Gem (Level 9)", HasPrice: true, Amount: 1, Currency: "exalted", League: "Standard", HasPosition: true, Tab: "                     SEL  C", X: 8, Y: 1},
		},
	}
	for _, c := range cases {
		got, ok := ParseTradeWhisper(c.text)
		if !ok || got != c.want {
			t.Errorf("ParseTradeWhisper(%q)\n got %+v, %v\nwant %+v", c.text, got, ok, c.want)
		}
	}
}

func TestParseTradeWhisperVariants(t *testing.T) {
	cases := []struct {
		name string
		text string
		want TradeWhisper
	}{
		{"tab with quotes and a note", `Hi, I would like to buy your Grim Rosary Gold Amulet listed for 3.5 divine in Rise of the Abyssal (stash tab "my "best" tab"; position: left 7, top 1) offer 3?`,
			TradeWhisper{Lang: "en", Item: "Grim Rosary Gold Amulet", HasPrice: true, Amount: 3.5, Currency: "divine", League: "Rise of the Abyssal", HasPosition: true, Tab: `my "best" tab`, X: 7, Y: 1, Note: "offer 3?"}},
		{"korean tab with quotes", `안녕하세요, 2 divine(으)로 올려놓은 Rise of the Abyssal 리그의 별의 반지(을)를 구매하고 싶습니다 (보관함 탭 "판매 "1", 위치: 왼쪽 3", 위치: 왼쪽 12, 상단 4) 바로 갈게요`,
			TradeWhisper{Lang: "ko", Item: "별의 반지", HasPrice: true, Amount: 2, Currency: "divine", League: "Rise of the Abyssal", HasPosition: true, Tab: `판매 "1", 위치: 왼쪽 3`, X: 12, Y: 4, Note: "바로 갈게요"}},
		{"unpriced english", `Hi, I would like to buy your Tabula Rasa Simple Robe in Standard (stash tab "free"; position: left 2, top 3)`,
			TradeWhisper{Lang: "en", Item: "Tabula Rasa Simple Robe", League: "Standard", HasPosition: true, Tab: "free", X: 2, Y: 3}},
		{"unpriced korean", `안녕하세요, Standard 리그의 별의 반지(을)를 구매하고 싶습니다 (보관함 탭 "1", 위치: 왼쪽 2, 상단 3)`,
			TradeWhisper{Lang: "ko", Item: "별의 반지", League: "Standard", HasPosition: true, Tab: "1", X: 2, Y: 3}},
		{"no stash position", `Hi, I would like to buy your Star of Wraeclast Ruby listed for 10 chaos in Rise of the Abyssal.`,
			TradeWhisper{Lang: "en", Item: "Star of Wraeclast Ruby", HasPrice: true, Amount: 10, Currency: "chaos", League: "Rise of the Abyssal"}},
		{"currency by korean name", `안녕하세요, 5 신성한 오브(으)로 올려놓은 Standard 리그의 별의 반지(을)를 구매하고 싶습니다 (보관함 탭 "1", 위치: 왼쪽 2, 상단 3)`,
			TradeWhisper{Lang: "ko", Item: "별의 반지", HasPrice: true, Amount: 5, Currency: "divine", League: "Standard", HasPosition: true, Tab: "1", X: 2, Y: 3}},
		{"currency by english plural name, thousands", `Hi, I would like to buy your Headhunter Heavy Belt listed for 1,200 Exalted Orbs in Standard (stash tab "x"; position: left 1, top 1)`,
			TradeWhisper{Lang: "en", Item: "Headhunter Heavy Belt", HasPrice: true, Amount: 1200, Currency: "exalted", League: "Standard", HasPosition: true, Tab: "x", X: 1, Y: 1}},
		{"unknown currency kept", `Hi, I would like to buy your Ring listed for 2 omen-of-light in Standard (stash tab "x"; position: left 1, top 1)`,
			TradeWhisper{Lang: "en", Item: "Ring", HasPrice: true, Amount: 2, Currency: "omen-of-light", League: "Standard", HasPosition: true, Tab: "x", X: 1, Y: 1}},
	}
	for _, c := range cases {
		got, ok := ParseTradeWhisper(c.text)
		if !ok || got != c.want {
			t.Errorf("%s:\n got %+v, %v\nwant %+v", c.name, got, ok, c.want)
		}
	}
}

func TestParseTradeWhisperRejectsOtherText(t *testing.T) {
	for _, text := range []string{
		"", "hi", "Hi, are you still selling?", "안녕하세요",
		`你好，我想購買 劇痛 彎環 潛能之戒 標價 1 exalted 在 Standard (倉庫頁 "~price 1 exalted"; 位置: 左 20, 上 1)`,
		`Hi, I would like to buy your Ring listed for -1 exalted in Standard (stash tab "x"; position: left 1, top 1)`,
	} {
		if w, ok := ParseTradeWhisper(text); ok {
			t.Errorf("ParseTradeWhisper(%q) = %+v, want no trade whisper", text, w)
		}
	}
}

func TestTradeCurrencyID(t *testing.T) {
	for in, want := range map[string]string{
		"exalted": "exalted", "Exalted Orb": "exalted", "exalted orbs": "exalted", "엑잘티드 오브": "exalted",
		"div": "divine", "Divine Orb": "divine", "신성한 오브": "divine", "카오스 오브": "chaos", "chaos": "chaos",
		"Mirror of Kalandra": "mirror", "소멸의 오브": "annul", "odd": "odd",
	} {
		if got := TradeCurrencyID(in); got != want {
			t.Errorf("TradeCurrencyID(%q) = %q, want %q", in, got, want)
		}
	}
	if got := TradeCurrencyKorean("divine"); got != "신성한 오브" {
		t.Errorf("TradeCurrencyKorean(divine) = %q", got)
	}
}

func TestParseWhisperLine(t *testing.T) {
	in, out := DefaultIncomingWhisperPrefixes, DefaultOutgoingWhisperPrefixes
	const head = "2026/12/10 21:14:05 673065906 3ef23348 [INFO Client 23484] "
	cases := []struct {
		line string
		ok   bool
		want WhisperLine
	}{
		{head + "@From <GUILD> Buyer_1: hello: there", true, WhisperLine{Incoming: true, Prefix: "@From", Name: "Buyer_1", Text: "hello: there"}},
		{head + "@From Buyer: hi\r\n", true, WhisperLine{Incoming: true, Prefix: "@From", Name: "Buyer", Text: "hi"}},
		{head + "@To Seller: Hi, I would like to buy your Ring", true, WhisperLine{Prefix: "@To", Name: "Seller", Text: "Hi, I would like to buy your Ring"}},
		{head + "@수신 구매자: 안녕하세요", true, WhisperLine{Incoming: true, Prefix: "@수신", Name: "구매자", Text: "안녕하세요"}},
		{head + "@발신 <길드> 판매자: 안녕하세요", true, WhisperLine{Prefix: "@발신", Name: "판매자", Text: "안녕하세요"}},
		{head + "@보낸 사람 구매자: 안녕하세요", true, WhisperLine{Incoming: true, Prefix: "@보낸 사람", Name: "구매자", Text: "안녕하세요"}},
		{head + "@받는 사람 판매자: 네", true, WhisperLine{Prefix: "@받는 사람", Name: "판매자", Text: "네"}},
		{head + "#Shouter: @From Fake: hi", false, WhisperLine{}},
		{head + "Local: @From Fake: hi", false, WhisperLine{}},
		{head + "@Unknown Who: hi", false, WhisperLine{}},
		{head + "Ange: I have a buyer!", false, WhisperLine{}},
	}
	for _, c := range cases {
		got, ok := ParseWhisperLine(c.line, in, out)
		if ok != c.ok || got != c.want {
			t.Errorf("ParseWhisperLine(%q)\n got %+v, %v\nwant %+v, %v", c.line, got, ok, c.want, c.ok)
		}
	}
	// A marker in both lists is outgoing: never answer the player's own.
	got, ok := ParseWhisperLine(head+"@발신 판매자: hi", []string{"@발신"}, []string{"@발신"})
	if !ok || got.Incoming {
		t.Errorf("marker in both lists: %+v, %v; want outgoing", got, ok)
	}
	// Configured markers replace the defaults, case-insensitively.
	got, ok = ParseWhisperLine(head+"@von Käufer: hi", []string{"@Von"}, []string{"@An"})
	if !ok || !got.Incoming || got.Name != "Käufer" {
		t.Errorf("configured marker: %+v, %v", got, ok)
	}
}

func TestUnknownWhisperPrefix(t *testing.T) {
	const head = "2026/12/10 21:14:05 673065906 3ef23348 [INFO Client 23484] "
	trade := `안녕하세요, 1 exalted(으)로 올려놓은 Standard 리그의 별의 반지(을)를 구매하고 싶습니다 (보관함 탭 "1", 위치: 왼쪽 2, 상단 3)`
	in, out := DefaultIncomingWhisperPrefixes, DefaultOutgoingWhisperPrefixes
	if p, ok := UnknownWhisperPrefix(head+"@귓속말 구매자: "+trade, in, out); !ok || p != "@귓속말" {
		t.Errorf("unknown marker = %q, %v", p, ok)
	}
	if _, ok := UnknownWhisperPrefix(head+"@수신 구매자: "+trade, in, out); ok {
		t.Error("a known marker was reported unknown")
	}
	if _, ok := UnknownWhisperPrefix(head+"@귓속말 구매자: hi", in, out); ok {
		t.Error("a line that is not a trade whisper was reported")
	}
}

func TestTradeWhisperCommand(t *testing.T) {
	var s TradeWhisperSettings
	s.Normalize()
	for action, want := range map[string]string{
		WhisperInvite: "/invite 구매자_1", WhisperTrade: "/tradewith 구매자_1", WhisperHideout: "/hideout 구매자_1", WhisperKick: "/kick 구매자_1",
		WhisperSold: "@구매자_1 죄송합니다, 별의 반지은(는) 이미 판매되었습니다.", WhisperWait: "@구매자_1 " + DefaultTradeWhisperWait,
	} {
		got, err := TradeWhisperCommand(action, "구매자_1", "별의 반지", s)
		if err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", action, got, err, want)
		}
	}
	for _, name := range []string{"", "a b", "x\n/kick y", "x;y", "@x", "/x", "x:y", "x\ty", strings.Repeat("a", 41)} {
		if got, err := TradeWhisperCommand(WhisperInvite, name, "", s); err == nil {
			t.Errorf("name %q accepted: %q", name, got)
		}
	}
	// The item comes from the buyer: it stays inside the one reply line.
	s.SoldReply = "sold: {item}"
	got, err := TradeWhisperCommand(WhisperSold, "Buyer", "Ring\n/kick Me\r\x00", s)
	if err != nil || got != "@Buyer sold: Ring /kick Me" {
		t.Errorf("reply with a hostile item: %q, %v", got, err)
	}
	s.SoldReply = strings.Repeat("가", 300)
	if got, _ := TradeWhisperCommand(WhisperSold, "Buyer", "", s); len([]rune(got)) != MaxChatText {
		t.Errorf("long reply has %d runes, want %d", len([]rune(got)), MaxChatText)
	}
	if _, err := TradeWhisperCommand("say", "Buyer", "", s); err == nil {
		t.Error("unknown action accepted")
	}
}

func TestTradeWhisperSettingsNormalize(t *testing.T) {
	var s TradeWhisperSettings
	s.Normalize()
	if s.V != 1 || s.AutoHideSeconds != DefaultTradeWhisperAutoHide || s.Sound != DefaultLiveSound || s.Corner != DefaultTradeWhisperCorner {
		t.Errorf("defaults: %+v", s)
	}
	// A saved 0 (never hide) stays once the settings have a version.
	s.AutoHideSeconds = 0
	s.Normalize()
	if s.AutoHideSeconds != 0 {
		t.Errorf("auto hide 0 became %d", s.AutoHideSeconds)
	}
	s.IncomingPrefixes = []string{" @From ", "@from", "nope", "@a:b", "@수신"}
	s.OutgoingPrefixes = []string{"bad"}
	s.Corner, s.AutoHideSeconds, s.SoldReply = "custom", 99999, "line\none"
	s.Normalize()
	if strings.Join(s.IncomingPrefixes, "|") != "@From|@수신" {
		t.Errorf("incoming = %q", s.IncomingPrefixes)
	}
	if strings.Join(s.OutgoingPrefixes, "|") != strings.Join(DefaultOutgoingWhisperPrefixes, "|") {
		t.Errorf("outgoing = %q", s.OutgoingPrefixes)
	}
	if s.Corner != DefaultTradeWhisperCorner || s.AutoHideSeconds != MaxTradeWhisperAutoHide || s.SoldReply != "line one" {
		t.Errorf("normalized: %+v", s)
	}
}

// New whispers reach the callback, received or sent, with the markers set;
// those already in the log when it is first read do not.
func TestWhispersReportNewWhispers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Client.txt")
	if err := os.WriteFile(path, []byte("2026/12/10 21:00:00 ***** LOG FILE OPENING *****\n2026/12/10 21:00:01 1 2 [INFO Client 1] @수신 Old: 안녕하세요\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var w Whispers
	var got []WhisperLine
	w.SetOnWhisper(func(l WhisperLine, at time.Time) {
		if at.IsZero() {
			t.Error("whisper without its time")
		}
		got = append(got, l)
	})
	off := w.read(path, -1)
	if w.Last() != "Old" || len(got) != 0 {
		t.Fatalf("first read: last %q, reported %v", w.Last(), got)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	trade := `안녕하세요, 1 exalted(으)로 올려놓은 Standard 리그의 별의 반지(을)를 구매하고 싶습니다 (보관함 탭 "1", 위치: 왼쪽 2, 상단 3)`
	_, _ = f.WriteString("2026/12/10 21:01:00 1 2 [INFO Client 1] @수신 구매자: " + trade + "\n" +
		"2026/12/10 21:01:05 1 2 [INFO Client 1] @발신 판매자: " + trade + "\n" +
		"2026/12/10 21:01:09 1 2 [INFO Client 1] @귓속말 누군가: " + trade + "\n")
	f.Close()
	w.read(path, off)
	if len(got) != 2 || !got[0].Incoming || got[0].Name != "구매자" || got[1].Incoming || got[1].Name != "판매자" {
		t.Fatalf("reported %+v", got)
	}
	if w.Last() != "구매자" {
		t.Errorf("last = %q; a sent whisper must not change it", w.Last())
	}
	if p := w.UnknownWhisperPrefix(); p != "@귓속말" {
		t.Errorf("unknown marker = %q", p)
	}
}
