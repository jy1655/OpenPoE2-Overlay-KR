package app

import (
	"bytes"
	"errors"
	"time"

	"poe2filter/internal/atlas"
	"poe2filter/internal/i18n"
	"poe2filter/internal/lootlog"
	"poe2filter/internal/overlay"
)

// ExportLootCSV asks where to save the current league's maps as a CSV
// file (UTF-8 with a byte order mark, for Excel) and writes them. It
// returns the path written, "" when the dialog was cancelled.
func (s *AppService) ExportLootCSV() (string, error) {
	league := s.overlayClient.League()
	_, _, _, list := s.lootSessions(league)
	if len(list) == 0 {
		return "", errors.New(i18n.T("loot.csvEmpty"))
	}
	korean := i18n.Current() == i18n.KO
	divineEx := 0.0
	if snap := s.eng.Prices(); snap != nil {
		divineEx = overlay.QuoteCurrency(snap, "Divine Orb").DivineEx
	}
	var buf bytes.Buffer
	if err := lootlog.WriteMapsCSV(&buf, list, func(id string) string { return lootMapName(id, korean) }, divineEx, time.Local, korean); err != nil {
		return "", err
	}
	name := "openpoe2-overlay-kr-maps-" + time.Now().Format("2006-01-02") + ".csv"
	return s.saveToFile(name, "CSV", "*.csv", buf.Bytes())
}

// lootMapName is a map's name in the game's words: Korean from the atlas
// table when asked and known, else its English name, else its id made
// readable.
func lootMapName(id string, korean bool) string {
	if m, ok := atlas.Find(id); ok {
		if korean && m.KO != "" {
			return m.KO
		}
		if m.Name != "" {
			return m.Name
		}
	}
	return mapName(id)
}
