package i18n

import (
	"strings"
	"testing"
)

// Every language must cover every English key, and no language may invent a key
// English does not have: a typo in one table would silently fall back forever.
func TestTablesCoverTheSameKeys(t *testing.T) {
	for lang, table := range tables {
		if lang == EN {
			continue
		}
		for key := range en {
			if _, ok := table[key]; !ok {
				t.Errorf("%s: missing key %q", lang, key)
			}
		}
		for key := range table {
			if _, ok := en[baseKey(key)]; !ok {
				t.Errorf("%s: unknown key %q", lang, key)
			}
		}
	}
}

// A translated format string must keep the verbs of the English one, otherwise
// Sprintf prints %!d(MISSING) to the user.
func TestFormatVerbsMatch(t *testing.T) {
	verbs := func(s string) string {
		var out []string
		for i := 0; i < len(s)-1; i++ {
			if s[i] == '%' {
				if s[i+1] == '%' {
					i++
					continue
				}
				j := i + 1
				for j < len(s) && strings.ContainsRune("+-# 0123456789.", rune(s[j])) {
					j++
				}
				if j < len(s) {
					out = append(out, s[i:j+1])
				}
			}
		}
		return strings.Join(out, ",")
	}
	for lang, table := range tables {
		for key, got := range table {
			want, ok := en[baseKey(key)]
			if !ok {
				continue
			}
			if verbs(want) != verbs(got) {
				t.Errorf("%s %q: format verbs %q, English has %q", lang, key, verbs(got), verbs(want))
			}
		}
	}
}

func TestResolveAndDetect(t *testing.T) {
	for _, c := range []struct {
		tag  string
		want Lang
	}{
		{"tr-TR", TR}, {"tr", TR}, {"zh-TW", ZH}, {"zh-Hant-HK", ZH},
		{"zh-CN", EN}, {"en-US", EN}, {"de-DE", EN}, {"", EN},
		{"ko", KO}, {"ko-KR", KO}, {"KO_KR", KO},
		{"ru-RU", RU}, {"ru", RU}, {"ru_UA", RU}, {"rw-RW", EN},
	} {
		if got := fromTag(c.tag); got != c.want {
			t.Errorf("fromTag(%q) = %q, want %q", c.tag, got, c.want)
		}
	}
	if got := Resolve("zh-Hant"); got != ZH {
		t.Errorf("Resolve(zh-Hant) = %q", got)
	}
	if got := Resolve("klingon"); got != EN {
		t.Errorf("unknown language should fall back to English, got %q", got)
	}
	if got := Resolve("ru"); got != RU {
		t.Errorf("Resolve(ru) = %q", got)
	}
	if got := Resolve("ko"); got != KO {
		t.Errorf("Resolve(ko) = %q", got)
	}
	if got := Resolve("auto"); got != detect() {
		t.Errorf("Resolve(auto) = %q, want OS language", got)
	}
	if !Valid("ko") || !Valid("auto") || !Valid("tr") || !Valid("ru") || Valid("de") {
		t.Error("Valid does not accept exactly auto plus the supported languages")
	}
}

func TestMissingKeyFallsBackToEnglish(t *testing.T) {
	Set(TR)
	defer Set(EN)
	if got := T("app.description"); got != tr["app.description"] {
		t.Errorf("Turkish text expected, got %q", got)
	}
	if got := T("no.such.key"); got != "no.such.key" {
		t.Errorf("unknown key should return itself, got %q", got)
	}
}

// baseKey strips a plural suffix: "x.few" belongs to the English key "x".
func baseKey(key string) string {
	for _, form := range []string{".one", ".few", ".many"} {
		if strings.HasSuffix(key, form) {
			if _, ok := en[key]; !ok {
				return strings.TrimSuffix(key, form)
			}
		}
	}
	return key
}

func TestRussianPluralForms(t *testing.T) {
	for _, c := range []struct {
		n    int64
		want string
	}{
		{0, "many"}, {1, "one"}, {2, "few"}, {4, "few"}, {5, "many"}, {11, "many"},
		{12, "many"}, {14, "many"}, {21, "one"}, {22, "few"}, {25, "many"},
		{101, "one"}, {111, "many"}, {112, "many"}, {122, "few"}, {1000, "many"},
	} {
		if got := pluralForm(RU, c.n); got != c.want {
			t.Errorf("pluralForm(ru, %d) = %q, want %q", c.n, got, c.want)
		}
	}
	if pluralForm(EN, 1) != "one" || pluralForm(EN, 2) != "" || pluralForm(ZH, 1) != "" || pluralForm(KO, 1) != "" {
		t.Error("English, Chinese or Korean plural forms changed")
	}
}

func TestPluralKeysArePicked(t *testing.T) {
	tables["ru"]["test.items.one"] = "%d предмет"
	tables["ru"]["test.items.few"] = "%d предмета"
	tables["ru"]["test.items"] = "%d предметов"
	tables["en"]["test.items"] = "%d items"
	defer func() {
		for _, k := range []string{"test.items.one", "test.items.few", "test.items"} {
			delete(tables["ru"], k)
		}
		delete(tables["en"], "test.items")
	}()
	for n, want := range map[int]string{1: "1 предмет", 3: "3 предмета", 7: "7 предметов", 21: "21 предмет", 13: "13 предметов"} {
		if got := In(RU, "test.items", n); got != want {
			t.Errorf("In(ru, %d) = %q, want %q", n, got, want)
		}
	}
	// A string argument is not a count: the bare key is used.
	if got := In(RU, "test.items", "1"); got != "%!d(string=1) предметов" {
		t.Errorf("string argument picked a plural form: %q", got)
	}
	if got := In(EN, "test.items", 1); got != "1 items" {
		t.Errorf("English without a .one key changed: %q", got)
	}
}
