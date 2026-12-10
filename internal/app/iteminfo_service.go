package app

import (
	"errors"
	"io/fs"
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

// ItemInfoService holds the craft tables the item info reads and the alert
// rules.
type ItemInfoService struct {
	dir          string
	frontendFS   fs.FS
	currentItem  func() *overlay.Item
	previewSound func(string, int) error
	once         sync.Once
	data         *iteminfo.Data
	err          error

	alertMu sync.Mutex
	alerts  []overlay.AlertRule
	loaded  bool
}

func (s *ItemInfoService) itemInfoData() (*iteminfo.Data, error) {
	s.once.Do(func() {
		if s.frontendFS == nil {
			s.err = errors.New("no frontend files")
			return
		}
		for _, dir := range []string{"frontend/dist/craft/data", "craft/data"} {
			d := iteminfo.New(s.frontendFS, dir)
			if s.err = d.Load(); s.err == nil {
				s.data = d
				return
			}
		}
	})
	return s.data, s.err
}

// captureInfo reads the item under the cursor for the item info card.
func (s *AppService) captureInfo() { s.captureItem("info") }

// ItemInfo returns the tiers and rolls of the item last read.
func (s *ItemInfoService) ItemInfo() (iteminfo.Info, error) {
	item := s.currentItem()
	if item == nil {
		return iteminfo.Info{}, errors.New("no item")
	}
	data, err := s.itemInfoData()
	if err != nil {
		return iteminfo.Info{}, err
	}
	return data.Analyze(*item)
}

func (s *ItemInfoService) alertsPath() string {
	return filepath.Join(s.dir, "item_alerts.json")
}

// GetItemAlerts returns the player's item alert rules.
func (s *ItemInfoService) GetItemAlerts() ([]overlay.AlertRule, error) {
	s.alertMu.Lock()
	defer s.alertMu.Unlock()
	if !s.loaded {
		rules, err := overlay.LoadAlertRules(s.alertsPath())
		if err != nil {
			return nil, err
		}
		s.alerts, s.loaded = rules, true
	}
	return append([]overlay.AlertRule{}, s.alerts...), nil
}

// SaveItemAlerts keeps the rules and returns them as kept.
func (s *ItemInfoService) SaveItemAlerts(rules []overlay.AlertRule) ([]overlay.AlertRule, error) {
	s.alertMu.Lock()
	defer s.alertMu.Unlock()
	saved, err := overlay.SaveAlertRules(s.alertsPath(), rules)
	if err != nil {
		return nil, err
	}
	s.alerts, s.loaded = saved, true
	return append([]overlay.AlertRule{}, saved...), nil
}

// ItemAlertPresets are levelling rules to start from.
func (s *ItemInfoService) ItemAlertPresets() []overlay.AlertRule { return overlay.AlertPresets() }

// ItemAlertStats lists the stats a rule can ask for, in the editor's order.
func (s *ItemInfoService) ItemAlertStats() []string { return overlay.AlertStats }

// matchItemAlerts checks item against the rules and plays the first
// matching rule's sound.
func (s *ItemInfoService) matchItemAlerts(item overlay.Item) []overlay.AlertMatch {
	rules, err := s.GetItemAlerts()
	if err != nil {
		log.Printf("item alerts: %v", err)
		return nil
	}
	matches := overlay.MatchAlerts(item, rules)
	for _, m := range matches {
		if m.Sound != "" && m.Sound != "none" && gamesounds.Known(m.Sound) {
			go func(id string) {
				if err := s.previewSound(id, 0); err != nil {
					log.Printf("item alerts: sound: %v", err)
				}
			}(m.Sound)
			break
		}
	}
	return matches
}

func (s *AppService) currentItem() *overlay.Item {
	s.overlayMu.RLock()
	defer s.overlayMu.RUnlock()
	return s.overlaySnapshot.Item
}
func (s *AppService) matchItemAlerts(item overlay.Item) []overlay.AlertMatch {
	return s.itemInfo.matchItemAlerts(item)
}
