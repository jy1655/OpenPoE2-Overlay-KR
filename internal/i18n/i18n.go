// Package i18n holds the user-facing texts the Go side produces: status steps,
// log lines, tray menu, notifications, style group names and the comments in
// the generated filter. Internal error strings stay English and are not keyed
// here; they are diagnostics, not interface texts.
package i18n

import (
	"fmt"
	"sync"
)

// Lang is a supported interface language.
type Lang string

const (
	TR Lang = "tr"
	EN Lang = "en"
	ZH Lang = "zh-Hant"
	RU Lang = "ru"
	KO Lang = "ko"
	// Auto asks for the Windows display language, resolved by Resolve.
	Auto Lang = "auto"
)

// Supported lists the languages a user can pick, in menu order.
var Supported = []Lang{EN, TR, ZH, RU, KO}

// Names are the language names, each written in its own language.
var Names = map[Lang]string{EN: "English", TR: "Türkçe", ZH: "繁體中文", RU: "Русский", KO: "한국어"}

var (
	mu      sync.RWMutex
	current = EN
)

// Set switches the active language. Unknown values fall back to English.
func Set(l Lang) {
	mu.Lock()
	defer mu.Unlock()
	if _, ok := tables[l]; !ok {
		l = EN
	}
	current = l
}

// Current reports the active language.
func Current() Lang {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// Resolve turns a config value ("auto", "tr", …) into a concrete language.
func Resolve(setting string) Lang {
	l := Lang(setting)
	if l == Auto || l == "" {
		return detect()
	}
	if _, ok := tables[l]; !ok {
		return EN
	}
	return l
}

// Valid reports whether a config value is one we accept.
func Valid(setting string) bool {
	if setting == string(Auto) {
		return true
	}
	_, ok := tables[Lang(setting)]
	return ok
}

// T returns the text for key in the active language, formatted with args.
// A missing key falls back to English and then to the key itself, so a
// forgotten translation shows up as readable text rather than an empty label.
func T(key string, args ...any) string {
	return In(Current(), key, args...)
}

// In is T for a specific language. When the first argument is an integer, a
// "<key>.one", "<key>.few" or "<key>.many" text of that language is used if
// there is one, picked by the language's plural rule (Russian: 1 предмет,
// 2 предмета, 5 предметов); the bare key covers every other case.
func In(l Lang, key string, args ...any) string {
	s, ok := "", false
	if len(args) > 0 {
		if n, isInt := integer(args[0]); isInt {
			if form := pluralForm(l, n); form != "" {
				s, ok = tables[l][key+"."+form]
			}
		}
	}
	if !ok {
		s, ok = tables[l][key]
	}
	if !ok {
		if s, ok = tables[EN][key]; !ok {
			s = key
		}
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// pluralForm is the plural suffix for n in language l: "one", "few", "many" or
// "" for the bare key. English and Turkish only know "one" (and define no such
// keys on this side yet); Chinese and Korean have no plural forms.
func pluralForm(l Lang, n int64) string {
	if n < 0 {
		n = -n
	}
	switch l {
	case RU:
		// CLDR rule for Russian integers.
		mod10, mod100 := n%10, n%100
		switch {
		case mod10 == 1 && mod100 != 11:
			return "one"
		case mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14):
			return "few"
		default:
			return "many"
		}
	case ZH, KO:
		return ""
	}
	if n == 1 {
		return "one"
	}
	return ""
}

// integer reports v as an int64 when it is one of Go's integer types.
func integer(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int8:
		return int64(n), true
	case int16:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case uint:
		return int64(n), true
	case uint8:
		return int64(n), true
	case uint16:
		return int64(n), true
	case uint32:
		return int64(n), true
	case uint64:
		return int64(n), true
	}
	return 0, false
}
