package app

import (
	"errors"
	"log"
	"path/filepath"
	"sync"

	"poe2filter/internal/gamesounds"
	"poe2filter/internal/iteminfo"
	"poe2filter/internal/overlay"
)

// The item info shortcut (Alt+W) reads the item under the cursor like the
// price check and shows its modifiers' tiers and rolls instead of
// listings (internal/iteminfo). The player's item alert rules are checked
// on every item the price check or the item info reads.

// itemInfoState holds the craft tables the item info reads and the alert
// rules.
type itemInfoState struct {
	once sync.Once
	data *iteminfo.Data
	err  error

	alertMu sync.Mutex
	alerts  []overlay.AlertRule
	loaded  bool
}

func (s *AppService) itemInfoData() (*iteminfo.Data, error) {
	st := &s.itemInfo
	st.once.Do(func() {
		if s.frontendFS == nil {
			st.err = errors.New("no frontend files")
			return
		}
		for _, dir := range []string{"frontend/dist/craft/data", "craft/data"} {
			d := iteminfo.New(s.frontendFS, dir)
			if st.err = d.Load(); st.err == nil {
				st.data = d
				return
			}
		}
	})
	return st.data, st.err
}

// captureInfo reads the item under the cursor for the item info card.
func (s *AppService) captureInfo() { s.captureItem("info") }

// ItemInfo returns the tiers and rolls of the item last read.
func (s *AppService) ItemInfo() (iteminfo.Info, error) {
	s.overlayMu.RLock()
	item := s.overlaySnapshot.Item
	s.overlayMu.RUnlock()
	if item == nil {
		return iteminfo.Info{}, errors.New("no item")
	}
	data, err := s.itemInfoData()
	if err != nil {
		return iteminfo.Info{}, err
	}
	return data.Analyze(*item)
}

func (s *AppService) alertsPath() string {
	return filepath.Join(s.meta.DataDir, "item_alerts.json")
}

// GetItemAlerts returns the player's item alert rules.
func (s *AppService) GetItemAlerts() ([]overlay.AlertRule, error) {
	st := &s.itemInfo
	st.alertMu.Lock()
	defer st.alertMu.Unlock()
	if !st.loaded {
		rules, err := overlay.LoadAlertRules(s.alertsPath())
		if err != nil {
			return nil, err
		}
		st.alerts, st.loaded = rules, true
	}
	return append([]overlay.AlertRule{}, st.alerts...), nil
}

// SaveItemAlerts keeps the rules and returns them as kept.
func (s *AppService) SaveItemAlerts(rules []overlay.AlertRule) ([]overlay.AlertRule, error) {
	st := &s.itemInfo
	st.alertMu.Lock()
	defer st.alertMu.Unlock()
	saved, err := overlay.SaveAlertRules(s.alertsPath(), rules)
	if err != nil {
		return nil, err
	}
	st.alerts, st.loaded = saved, true
	return append([]overlay.AlertRule{}, saved...), nil
}

// ItemAlertPresets are levelling rules to start from.
func (s *AppService) ItemAlertPresets() []overlay.AlertRule { return overlay.AlertPresets() }

// ItemAlertStats lists the stats a rule can ask for, in the editor's order.
func (s *AppService) ItemAlertStats() []string { return overlay.AlertStats }

// matchItemAlerts checks item against the rules and plays the first
// matching rule's sound.
func (s *AppService) matchItemAlerts(item overlay.Item) []overlay.AlertMatch {
	rules, err := s.GetItemAlerts()
	if err != nil {
		log.Printf("item alerts: %v", err)
		return nil
	}
	matches := overlay.MatchAlerts(item, rules)
	for _, m := range matches {
		if m.Sound != "" && m.Sound != "none" && gamesounds.Known(m.Sound) {
			go func(id string) {
				if err := s.PreviewGameSound(id, 0); err != nil {
					log.Printf("item alerts: sound: %v", err)
				}
			}(m.Sound)
			break
		}
	}
	return matches
}
