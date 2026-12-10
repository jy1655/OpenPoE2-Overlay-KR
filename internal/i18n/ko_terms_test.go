package i18n

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKoreanFrontendGameTerms(t *testing.T) {
	files, err := filepath.Glob("../../frontend/src/lib/locales/*/ko.ts")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no Korean frontend locale files found")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		locale := string(data)
		for _, term := range []struct{ old, official string }{
			{"금화 숨기기", "골드 숨기기"},
			{"최종 보스 열쇠", "최종 열쇠"},
			{"즉시 구매 및 대면 거래", "즉시 구입 및 직접 거래"},
			{"솔로 자력 획득", "솔로 모드"},
		} {
			if strings.Contains(locale, term.old) {
				t.Errorf("%s contains %q, use %q", file, term.old, term.official)
			}
		}
	}
}
