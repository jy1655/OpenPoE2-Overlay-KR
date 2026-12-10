//go:build windows

package i18n

import (
	"strings"

	"golang.org/x/sys/windows"
)

// detect reads the Windows display language. Turkish, Traditional Chinese,
// Russian and Korean get their own interface; everything else falls back to English.
func detect() Lang {
	return fromTag(userLocale())
}

func fromTag(tag string) Lang {
	t := strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
	switch {
	case strings.HasPrefix(t, "ko"):
		return KO
	case strings.HasPrefix(t, "tr"):
		return TR
	case t == "zh-tw" || t == "zh-hk" || t == "zh-mo" || strings.Contains(t, "hant"):
		return ZH
	case t == "ru" || strings.HasPrefix(t, "ru-"):
		return RU
	default:
		return EN
	}
}

func userLocale() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err == nil && len(langs) > 0 {
		return langs[0]
	}
	return ""
}
