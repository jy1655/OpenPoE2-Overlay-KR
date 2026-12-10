package i18n

import (
	"os"
	"strings"
	"testing"
)

func TestKoreanFrontendGameTerms(t *testing.T) {
	data, err := os.ReadFile("../../frontend/src/lib/locales/ko.ts")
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
			t.Errorf("ko.ts contains %q, use %q", term.old, term.official)
		}
	}
}
