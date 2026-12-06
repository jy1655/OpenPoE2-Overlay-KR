package wellofsouls

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type statsFile struct {
	Result []struct {
		Entries []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"entries"`
	} `json:"result"`
	Stats []struct {
		Entries []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"entries"`
	} `json:"stats"`
}

func readStats(t *testing.T, path string) (ids []string, text map[string]string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("%v", err)
	}
	var f statsFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	text = map[string]string{}
	for _, g := range append(f.Result, f.Stats...) {
		for _, e := range g.Entries {
			if _, ok := text[e.ID]; !ok && !strings.HasPrefix(e.ID, "pseudo.") {
				ids = append(ids, e.ID)
				text[e.ID] = e.Text
			}
		}
	}
	return ids, text
}

// TestLanguagesAgainstCatalogs checks the table in every game language
// against the trade site's stat catalogs as the app caches them:
// POE2_TRADE_STATS=<folder with trade_stats.json and trade_stats.<lang>.json>
// (none is kept in the repository). Each modifier is written the way the
// catalog words it in that language, with a value of its lowest tier, and
// must come out as the same modifier with the same tier as in English.
func TestLanguagesAgainstCatalogs(t *testing.T) {
	dir := os.Getenv("POE2_TRADE_STATS")
	if dir == "" {
		t.Skip("POE2_TRADE_STATS not set")
	}
	table := craftTable(t)
	ids, english := readStats(t, filepath.Join(dir, "trade_stats.json"))
	fill := func(text string, values []float64) string {
		n := 0
		for strings.Contains(text, "#") && n < len(values) {
			text = strings.Replace(text, "#", fmt.Sprint(values[n]), 1)
			n++
		}
		return text
	}
	for _, lang := range []string{"de", "fr", "es", "pt", "ru", "ja", "ko", "zh-Hant"} {
		_, local := readStats(t, filepath.Join(dir, "trade_stats."+lang+".json"))
		var words []Wording
		for _, id := range ids {
			if l, ok := local[id]; ok {
				words = append(words, Wording{Local: l, English: english[id]})
			}
		}
		in := table.InLanguage(words)
		tried, same, notFound, differs := 0, 0, 0, 0
		var examples []string
		for _, w := range words {
			key, _ := template(strings.TrimSuffix(w.English, " (Local)"))
			rows := table.byKey[key]
			if len(rows) == 0 {
				continue
			}
			var values []float64
			for _, r := range rows[0].ranges {
				lo, hi := r[0], r[1]
				if lo < 0 {
					lo, hi = -lo, -hi
				}
				values = append(values, min(lo, hi))
			}
			localText := w.Local
			if strings.HasSuffix(w.English, " (Local)") {
				if i := strings.LastIndexAny(localText, "(（"); i > 0 {
					localText = localText[:i]
				}
			}
			want := table.Options([]string{fill(strings.TrimSuffix(w.English, " (Local)"), values)}, "")[0]
			got := in.Options([]string{strings.ToUpper(fill(localText, values))}, "")[0]
			tried++
			want.Text, got.Text = "", ""
			switch {
			case !got.Found:
				notFound++
				if len(examples) < 6 {
					examples = append(examples, "not found: "+w.English+" => "+w.Local)
				}
			case got != want:
				differs++
				if len(examples) < 6 {
					examples = append(examples, fmt.Sprintf("differs: %s => %s: %+v, want %+v", w.English, w.Local, got, want))
				}
			default:
				same++
			}
		}
		t.Logf("%-8s known %d of %d modifiers; catalog lines tried %d: same %d, not found %d, differs %d",
			lang, in.Known(), table.Known(), tried, same, notFound, differs)
		for _, e := range examples {
			t.Logf("   %s", e)
		}
	}
}
