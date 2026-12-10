package overlay

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// TradeWhisper is what a buyer's whisper from the trade site says: the
// item, its listed price, the league and where the item lies in the seller's
// stash. The site writes it in the seller's language.
type TradeWhisper struct {
	// Lang is the template the whisper used: "en" or "ko".
	Lang string `json:"lang"`
	Item string `json:"item"`
	// HasPrice is false for an item listed without a price.
	HasPrice bool    `json:"hasPrice"`
	Amount   float64 `json:"amount"`
	// Currency is the trade site's currency id ("exalted", "divine") when the
	// whisper's currency is known, else the whisper's own text.
	Currency string `json:"currency"`
	League   string `json:"league"`
	// Tab, X and Y place the item in the seller's stash; X and Y count from
	// 1, as the whisper does. HasPosition is false when the whisper has none.
	HasPosition bool   `json:"hasPosition"`
	Tab         string `json:"tab"`
	X           int    `json:"x"`
	Y           int    `json:"y"`
	// Note is what the buyer wrote after the template ("offer 5 div?").
	Note string `json:"note"`
}

// The trade site's whisper templates, as listing.whisper gives them (the
// "@Name " in front is the chat's whisper target, not part of the text):
//
//	Hi, I would like to buy your <item> listed for <amount> <currency> in <league> (stash tab "<tab>"; position: left <x>, top <y>)
//	안녕하세요, <amount> <currency>(으)로 올려놓은 <league> 리그의 <item>(을)를 구매하고 싶습니다 (보관함 탭 "<tab>", 위치: 왼쪽 <x>, 상단 <y>)
//
// The Korean one was read from poe.kakaogames.com/api/trade2/fetch on
// 2026-12-10 (see tradewhisper_test.go). The tab name is the player's own and
// may hold quotes, so it runs to the last `"; position:` (`", 위치:`).
var (
	tradeWhisperEN = regexp.MustCompile(`^Hi, I would like to buy your (.+?)(?: listed for ([0-9][0-9.,]*) (.+?))? in (.+?)(?: \(stash tab "(.*)"; position: left (\d+), top (\d+)\)(.*)|\.?)$`)
	tradeWhisperKO = regexp.MustCompile(`^안녕하세요, (?:([0-9][0-9.,]*) (.+?)\(으\)로 올려놓은 )?(.+?) 리그의 (.+?)\(을\)를 구매하고 싶습니다(?: \(보관함 탭 "(.*)", 위치: 왼쪽 (\d+), 상단 (\d+)\)(.*)|\.?)$`)
)

// ParseTradeWhisper reads a whisper's text (what follows "Name: " in the
// log) as a trade site whisper, in English or Korean.
func ParseTradeWhisper(text string) (TradeWhisper, bool) {
	text = strings.TrimSpace(text)
	if m := tradeWhisperEN.FindStringSubmatch(text); m != nil {
		return buildTradeWhisper("en", m[1], m[2], m[3], m[4], m[5], m[6], m[7], m[8])
	}
	if m := tradeWhisperKO.FindStringSubmatch(text); m != nil {
		return buildTradeWhisper("ko", m[4], m[1], m[2], m[3], m[5], m[6], m[7], m[8])
	}
	return TradeWhisper{}, false
}

func buildTradeWhisper(lang, item, amount, currency, league, tab, x, y, note string) (TradeWhisper, bool) {
	w := TradeWhisper{Lang: lang, Item: strings.TrimSpace(item), League: strings.TrimSpace(league), Note: strings.TrimSpace(note)}
	if w.Item == "" || w.League == "" {
		return TradeWhisper{}, false
	}
	// A price the template could not read ends up in the item or league.
	for _, part := range []string{" listed for ", "(으)로 올려놓은 "} {
		if strings.Contains(w.Item, part) || strings.Contains(w.League, part) {
			return TradeWhisper{}, false
		}
	}
	if amount != "" {
		// "1,5" from a client writing a decimal comma; "1,000" is not one.
		a := amount
		if strings.Count(a, ",") == 1 && !strings.Contains(a, ".") && len(a)-strings.Index(a, ",") != 4 {
			a = strings.Replace(a, ",", ".", 1)
		}
		a = strings.ReplaceAll(a, ",", "")
		v, err := strconv.ParseFloat(a, 64)
		if err != nil || v <= 0 {
			return TradeWhisper{}, false
		}
		w.HasPrice, w.Amount, w.Currency = true, v, TradeCurrencyID(currency)
	}
	if x != "" && y != "" {
		w.HasPosition, w.Tab = true, tab
		w.X, _ = strconv.Atoi(x)
		w.Y, _ = strconv.Atoi(y)
	}
	return w, true
}

// tradeCurrency is a currency a whisper may name: the trade site's id, its
// English name and its Korean name (docs/ko/glossary.json, group Currency).
type tradeCurrency struct{ ID, EN, KO string }

var tradeCurrencies = []tradeCurrency{
	{"exalted", "Exalted Orb", "엑잘티드 오브"},
	{"divine", "Divine Orb", "신성한 오브"},
	{"chaos", "Chaos Orb", "카오스 오브"},
	{"mirror", "Mirror of Kalandra", "칼란드라의 거울"},
	{"annul", "Orb of Annulment", "소멸의 오브"},
	{"regal", "Regal Orb", "제왕의 오브"},
	{"vaal", "Vaal Orb", "바알 오브"},
	{"alch", "Orb of Alchemy", "연금술의 오브"},
	{"aug", "Orb of Augmentation", "확장의 오브"},
	{"transmute", "Orb of Transmutation", "진화의 오브"},
	{"chance", "Orb of Chance", "기회의 오브"},
	{"artificers", "Artificer's Orb", "숙련공의 오브"},
	{"fracturing-orb", "Fracturing Orb", "분열의 오브"},
	{"gcp", "Gemcutter's Prism", "세공사의 프리즘"},
	{"bauble", "Glassblower's Bauble", "유리직공의 방울"},
	{"etcher", "Arcanist's Etcher", "신비학자의 식각기"},
	{"scrap", "Armourer's Scrap", "방어구 장인의 고철"},
	{"whetstone", "Blacksmith's Whetstone", "대장장이의 숫돌"},
	{"hinekoras-lock", "Hinekora's Lock", "히네코라의 머리카락"},
	{"wisdom", "Scroll of Wisdom", "감정 주문서"},
	{"greater-exalted-orb", "Greater Exalted Orb", "상위 엑잘티드 오브"},
	{"perfect-exalted-orb", "Perfect Exalted Orb", "완벽한 엑잘티드 오브"},
	{"greater-chaos-orb", "Greater Chaos Orb", "상위 카오스 오브"},
	{"perfect-chaos-orb", "Perfect Chaos Orb", "완벽한 카오스 오브"},
	{"greater-regal-orb", "Greater Regal Orb", "상위 제왕의 오브"},
	{"perfect-regal-orb", "Perfect Regal Orb", "완벽한 제왕의 오브"},
	{"lesser-jewellers-orb", "Lesser Jeweller's Orb", "하위 쥬얼러 오브"},
	{"greater-jewellers-orb", "Greater Jeweller's Orb", "상위 쥬얼러 오브"},
	{"perfect-jewellers-orb", "Perfect Jeweller's Orb", "완벽한 쥬얼러 오브"},
	{"greater-orb-of-augmentation", "Greater Orb of Augmentation", "상위 확장의 오브"},
	{"perfect-orb-of-augmentation", "Perfect Orb of Augmentation", "완벽한 확장의 오브"},
	{"greater-orb-of-transmutation", "Greater Orb of Transmutation", "상위 진화의 오브"},
	{"perfect-orb-of-transmutation", "Perfect Orb of Transmutation", "완벽한 진화의 오브"},
	{"artificers-shard", "Artificer's Shard", "숙련공의 파편"},
	{"chance-shard", "Chance Shard", "기회의 파편"},
	{"regal-shard", "Regal Shard", "제왕의 파편"},
	{"transmutation-shard", "Transmutation Shard", "진화의 파편"},
}

// Short names players and older templates use for the common currencies.
var tradeCurrencyAliases = map[string]string{
	"ex": "exalted", "exa": "exalted", "exalt": "exalted", "exalts": "exalted",
	"div": "divine", "divines": "divine", "c": "chaos", "alchemy": "alch",
	"엑잘": "exalted", "엑잘티드": "exalted", "디바인": "divine", "신성": "divine", "카오스": "chaos",
}

// TradeCurrencyID is the trade site's id for a currency a whisper names by
// its id, English name (singular or plural) or Korean name; an unknown one
// comes back as written.
func TradeCurrencyID(text string) string {
	text = strings.TrimSpace(text)
	low := strings.ToLower(text)
	for _, c := range tradeCurrencies {
		if low == c.ID || strings.EqualFold(text, c.EN) || strings.EqualFold(text, c.EN+"s") || text == c.KO {
			return c.ID
		}
	}
	if id, ok := tradeCurrencyAliases[low]; ok {
		return id
	}
	return text
}

// TradeCurrencyKorean is the Korean name of a trade currency id ("" when
// unknown).
func TradeCurrencyKorean(id string) string {
	for _, c := range tradeCurrencies {
		if c.ID == id {
			return c.KO
		}
	}
	return ""
}

// WhisperLine is one whisper in the game's log.
type WhisperLine struct {
	// Incoming is true for a whisper received, false for one sent.
	Incoming bool
	// Prefix is the log's marker ("@From", "@To").
	Prefix string
	// Name is the other player: the sender of an incoming whisper, the
	// receiver of an outgoing one.
	Name string
	Text string
}

// Default whisper markers of the game's log. The English client writes
// "@From" and "@To"; the Korean client's markers have not been seen in a
// real log yet (docs/ko/test-checklist.md), so the likely forms are listed
// and the player can change them in the settings.
var (
	DefaultIncomingWhisperPrefixes = []string{"@From", "@수신", "@보낸 사람", "@발신인"}
	DefaultOutgoingWhisperPrefixes = []string{"@To", "@발신", "@받는 사람", "@수신인"}
)

// whisperBodyRE is a log line's chat part, after the client tag: a marker,
// an optional guild tag, the player and the text.
var whisperBodyRE = regexp.MustCompile(`\] (@[^:<]*?) (?:<[^>]*> )?([^:\s<>][^:\s]*): (.*)$`)

// ParseWhisperLine reads a whisper from a log line, telling a received one
// (a marker of incoming) from a sent one (outgoing). A marker in both lists
// is taken as outgoing: a panel that misses a whisper is better than one
// that answers the player's own. Markers compare case-insensitively.
func ParseWhisperLine(line string, incoming, outgoing []string) (WhisperLine, bool) {
	line = strings.TrimRight(line, "\r\n")
	m := whisperBodyRE.FindStringSubmatch(line)
	if m == nil {
		return WhisperLine{}, false
	}
	prefix := strings.TrimSpace(m[1])
	w := WhisperLine{Prefix: prefix, Name: m[2], Text: m[3]}
	has := func(list []string) bool {
		return slices.ContainsFunc(list, func(p string) bool { return strings.EqualFold(strings.TrimSpace(p), prefix) })
	}
	switch {
	case has(outgoing):
		return w, true
	case has(incoming):
		w.Incoming = true
		return w, true
	}
	return WhisperLine{}, false
}

// UnknownWhisperPrefix returns the marker of a log line that reads like a
// whisper (a "@" marker, a player, a trade template) but whose marker is in
// neither list: what the Korean client writes, should the defaults be wrong.
func UnknownWhisperPrefix(line string, incoming, outgoing []string) (string, bool) {
	if _, ok := ParseWhisperLine(line, incoming, outgoing); ok {
		return "", false
	}
	m := whisperBodyRE.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
	if m == nil {
		return "", false
	}
	if _, ok := ParseTradeWhisper(m[3]); !ok {
		return "", false
	}
	return strings.TrimSpace(m[1]), true
}

// NormalizeWhisperPrefixes keeps the markers that start with "@", trimmed,
// once each, at most 8; none falls back to def.
func NormalizeWhisperPrefixes(list, def []string) []string {
	var out []string
	for _, p := range list {
		p = strings.Join(strings.Fields(p), " ")
		if !strings.HasPrefix(p, "@") || len(p) < 2 || len([]rune(p)) > 24 || strings.ContainsAny(p, ":<>") {
			continue
		}
		if !slices.ContainsFunc(out, func(q string) bool { return strings.EqualFold(q, p) }) {
			out = append(out, p)
		}
		if len(out) == 8 {
			break
		}
	}
	if len(out) == 0 {
		return slices.Clone(def)
	}
	return out
}

// Trade whisper panel actions.
const (
	WhisperInvite  = "invite"
	WhisperTrade   = "trade"
	WhisperHideout = "hideout"
	WhisperSold    = "sold"
	WhisperWait    = "wait"
	WhisperKick    = "kick"
)

// ErrBadPlayerName is returned for a name that is not a character name; it
// never goes into a chat command.
var ErrBadPlayerName = errors.New("not a character name")

// ValidPlayerName tells whether name can be a character's name: letters
// (any script), digits and underscores, at most 40. Spaces, "/", "@" and
// control characters cannot be in one, so a name never adds to a command.
func ValidPlayerName(name string) bool {
	if name == "" || len([]rune(name)) > 40 {
		return false
	}
	for _, r := range name {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
			return false
		}
	}
	return true
}

// TradeWhisperCommand is the chat line an action of the panel sends to
// buyer: a command, or for a reply "@buyer <text>" with {item} in the text
// standing for the item. The line is one line, at most MaxChatText runes.
func TradeWhisperCommand(action, buyer, item string, settings TradeWhisperSettings) (string, error) {
	if !ValidPlayerName(buyer) {
		return "", ErrBadPlayerName
	}
	switch action {
	case WhisperInvite:
		return "/invite " + buyer, nil
	case WhisperTrade:
		return "/tradewith " + buyer, nil
	case WhisperHideout:
		return "/hideout " + buyer, nil
	case WhisperKick:
		return "/kick " + buyer, nil
	case WhisperSold, WhisperWait:
		text := settings.SoldReply
		if action == WhisperWait {
			text = settings.WaitReply
		}
		text = strings.ReplaceAll(text, "{item}", oneLine(item))
		text = oneLine(text)
		if text == "" {
			return "", errors.New("empty reply")
		}
		line := "@" + buyer + " " + text
		if r := []rune(line); len(r) > MaxChatText {
			line = string(r[:MaxChatText])
		}
		return line, nil
	}
	return "", errors.New("unknown action")
}

// oneLine puts text on one line with single spaces, without control
// characters: a newline would send the rest as a second chat line.
func oneLine(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
	return strings.Join(strings.Fields(text), " ")
}

// TradeWhisperSettings set the trade whisper panel.
type TradeWhisperSettings struct {
	AutoHighlight bool           `json:"auto_highlight"`
	TabSides      map[string]int `json:"tab_sides,omitempty"`
	// V is the settings' version: 0 for a file written before the panel
	// existed, which then gets the defaults.
	V       int  `json:"v"`
	Enabled bool `json:"enabled"`
	// Corner is where the panel sits over the game (EarningsCorners but
	// "custom").
	Corner string `json:"corner"`
	// AutoHideSeconds closes a card that long after it came; 0 keeps it.
	AutoHideSeconds int `json:"auto_hide_seconds"`
	// Sound is a game alert sound (gamesounds) played for a new whisper, or
	// "none".
	Sound     string `json:"sound"`
	SoldReply string `json:"sold_reply"`
	WaitReply string `json:"wait_reply"`
	// IncomingPrefixes and OutgoingPrefixes are the log's whisper markers.
	IncomingPrefixes []string `json:"incoming_prefixes"`
	OutgoingPrefixes []string `json:"outgoing_prefixes"`
}

const (
	DefaultTradeWhisperCorner   = "top-left"
	DefaultTradeWhisperAutoHide = 120
	DefaultTradeWhisperSold     = "죄송합니다, {item}은(는) 이미 판매되었습니다."
	DefaultTradeWhisperWait     = "잠시만 기다려 주세요. 곧 초대하겠습니다."
	MaxTradeWhisperAutoHide     = 3600
)

// Normalize fills what is missing and keeps every value in range.
func (t *TradeWhisperSettings) Normalize() {
	if t.V == 0 {
		t.V = 1
		if t.AutoHideSeconds == 0 {
			t.AutoHideSeconds = DefaultTradeWhisperAutoHide
		}
		if t.Sound == "" {
			t.Sound = DefaultLiveSound
		}
	}
	if !slices.Contains(EarningsCorners, t.Corner) || t.Corner == EarningsCustom {
		t.Corner = DefaultTradeWhisperCorner
	}
	t.AutoHideSeconds = min(max(t.AutoHideSeconds, 0), MaxTradeWhisperAutoHide)
	t.Sound = strings.TrimSpace(t.Sound)
	if t.Sound == "" {
		t.Sound = "none"
	}
	t.SoldReply = oneLine(t.SoldReply)
	if t.SoldReply == "" {
		t.SoldReply = DefaultTradeWhisperSold
	}
	t.WaitReply = oneLine(t.WaitReply)
	if t.WaitReply == "" {
		t.WaitReply = DefaultTradeWhisperWait
	}
	if r := []rune(t.SoldReply); len(r) > MaxChatText {
		t.SoldReply = string(r[:MaxChatText])
	}
	if r := []rune(t.WaitReply); len(r) > MaxChatText {
		t.WaitReply = string(r[:MaxChatText])
	}
	t.IncomingPrefixes = NormalizeWhisperPrefixes(t.IncomingPrefixes, DefaultIncomingWhisperPrefixes)
	t.OutgoingPrefixes = NormalizeWhisperPrefixes(t.OutgoingPrefixes, DefaultOutgoingWhisperPrefixes)
}
