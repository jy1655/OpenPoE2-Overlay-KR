//go:build windows

package overlay

import (
	"encoding/json"
	"image"
	"image/draw"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/wellofsouls"
)

// sampleLanguages are the game languages a screenshot's file name may start
// with (its code, or the language's name).
var sampleLanguages = map[string]string{
	"de": "de", "almanca": "de", "german": "de",
	"fr": "fr", "fransizca": "fr", "french": "fr",
	"es": "es", "ispanyolca": "es", "spanish": "es",
	"pt": "pt", "portekizce": "pt", "portuguese": "pt",
	"ru": "ru", "rusca": "ru", "russian": "ru",
	"ja": "ja", "japonca": "ja", "japanese": "ja",
	"ko": "ko", "korece": "ko", "korean": "ko",
	"zh": "zh-Hant", "cince": "zh-Hant", "chinese": "zh-Hant", "geleneksel": "zh-Hant", "traditional": "zh-Hant",
}

func sampleLanguage(name string) string {
	word := strings.ToLower(name)
	if i := strings.IndexAny(word, "_-. "); i > 0 {
		word = word[:i]
	}
	return sampleLanguages[word]
}

// sampleWordings reads the wordings of a game language from the trade
// catalogs as the app caches them (trade_stats.json, trade_stats.<lang>.json).
func sampleWordings(t *testing.T, dir, lang string) []wellofsouls.Wording {
	t.Helper()
	read := func(name string) (ids []string, text map[string]string) {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Result []StatGroup `json:"result"`
			Stats  []StatGroup `json:"stats"`
		}
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatalf("%s: %v", name, err)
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
	ids, english := read("trade_stats.json")
	_, local := read("trade_stats." + lang + ".json")
	var words []wellofsouls.Wording
	for _, id := range ids {
		if l, ok := local[id]; ok {
			words = append(words, wellofsouls.Wording{Local: l, English: english[id]})
		}
	}
	return words
}

// TestWellOfSoulsScreenshots reads saved screenshots of the Well of Souls
// window the way the price labels' shortcut does: POE2_WELL_SAMPLES=<folder
// of png files> (none is kept in the repository). A file whose name starts
// with a game language ("de_…", "german-…") is read in that language, with
// the modifiers' wordings from POE2_TRADE_STATS=<folder of the cached trade
// catalogs>. POE2_WELL_LINES=1 lists every line read.
func TestWellOfSoulsScreenshots(t *testing.T) {
	dir := os.Getenv("POE2_WELL_SAMPLES")
	if dir == "" {
		t.Skip("POE2_WELL_SAMPLES not set")
	}
	table, err := wellofsouls.Load(os.DirFS("../../frontend/public/craft"), "data")
	if err != nil {
		t.Fatal(err)
	}
	defer SetOCRLanguage("")
	files, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		lang := sampleLanguage(filepath.Base(path))
		SetOCRLanguage(OCRTags[lang])
		rgba := image.NewRGBA(img.Bounds())
		draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
		w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
		captured := int(float64(w) * runePanelWidths[len(runePanelWidths)-1])
		pixels := make([]byte, 0, captured*h*4)
		for y := 0; y < h; y++ {
			row := rgba.Pix[y*rgba.Stride : y*rgba.Stride+captured*4]
			for i := 0; i < len(row); i += 4 {
				pixels = append(pixels, row[i+2], row[i+1], row[i], 255)
			}
		}
		if os.Getenv("POE2_WELL_LINES") != "" {
			lines, err := recognizeLines(pixels, captured, h)
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			for _, l := range lines {
				t.Logf("  line %q at %.0f,%.0f %.0fx%.0f", l.Text, l.X, l.Y, l.W, l.H)
			}
		}
		started := time.Now()
		panels, err := readGamePanels(pixels, captured, w, h, nil)
		took := time.Since(started)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		t.Logf("%s (%q): well=%v reveal=%v took=%dms", filepath.Base(path), lang, panels.IsWell, panels.Well.Reveal, took.Milliseconds())
		var texts []string
		for _, o := range panels.Well.Options {
			t.Logf("  %q at %.0f,%.0f %.0fx%.0f, panel right %.0f", o.Text, o.X, o.Y, o.W, o.H, panels.Well.Right)
			for _, r := range o.Reads[min(1, len(o.Reads)):] {
				if r != o.Text {
					t.Logf("     also read %q", r)
				}
			}
			texts = append(texts, o.Text)
		}
		if len(texts) == 0 {
			continue
		}
		in := table
		if stats := os.Getenv("POE2_TRADE_STATS"); lang != "" && stats != "" {
			in = table.InLanguage(sampleWordings(t, stats, lang))
		}
		for i, o := range panels.Well.Options {
			if len(o.Reads) > 1 {
				texts[i] = in.Pick(o.Reads)
			}
		}
		for _, o := range in.Options(texts, "") {
			t.Logf("  -> %+v", o)
		}
	}
}
