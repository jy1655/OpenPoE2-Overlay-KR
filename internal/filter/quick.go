package filter

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const QuickGroupID = "quick-filter"

type QuickRule struct {
	Base   string `json:"base"`
	Scope  string `json:"scope"`
	Level  int    `json:"level"`
	Action string `json:"action"`
}

func (r QuickRule) valid() bool {
	if r.Base == "" || r.Base != CleanText(r.Base) || strings.Contains(r.Base, "\"") {
		return false
	}
	switch r.Scope {
	case "level":
		return r.Level > 0 && r.Level <= 100
	case "base", "unique", "currency":
		return r.Level == 0
	}
	return false
}

// The most recent matching rule wins. A saved empty previous list is a valid undo.
func (c *Config) EditQuick(rule QuickRule, undo bool, groupName string) error {
	i := slices.IndexFunc(c.ItemGroups, func(g ItemGroup) bool { return g.ID == QuickGroupID })
	var g ItemGroup
	if i >= 0 {
		g = c.ItemGroups[i]
	} else {
		g = ItemGroup{ID: QuickGroupID, Name: groupName, Mode: ItemGroupModeShow}
	}
	if undo {
		if !g.CanUndo {
			return errors.New("no quick edit to undo")
		}
		g.QuickRules, g.PreviousQuick, g.CanUndo = g.PreviousQuick, nil, false
	} else {
		if !rule.valid() || (rule.Action != "show" && rule.Action != "hide" && rule.Action != "default") {
			return errors.New("invalid quick rule")
		}
		next := make([]QuickRule, 0, len(g.QuickRules)+1)
		for _, old := range g.QuickRules {
			if old.Scope != rule.Scope || old.Base != rule.Base || old.Level != rule.Level {
				next = append(next, old)
			}
		}
		if rule.Action != "default" {
			next = append([]QuickRule{rule}, next...)
		}
		if slices.Equal(g.QuickRules, next) {
			return nil
		}
		if i < 0 && len(c.ItemGroups) >= MaxItemGroups {
			return fmt.Errorf("maximum %d groups", MaxItemGroups)
		}
		g.PreviousQuick, g.CanUndo, g.QuickRules = g.QuickRules, true, next
	}
	c.ItemGroups = slices.Clone(c.ItemGroups)
	if undo && len(g.QuickRules) == 0 {
		c.ItemGroups = slices.Delete(c.ItemGroups, i, i+1)
		return nil
	}
	if i >= 0 {
		c.ItemGroups[i] = g
	} else {
		c.ItemGroups = append(c.ItemGroups, g)
	}
	return nil
}

func (b *builder) quickRules(cfg Config) {
	for _, g := range cfg.ItemGroups {
		if g.ID != QuickGroupID {
			continue
		}
		for _, r := range g.QuickRules {
			if !r.valid() {
				continue
			}
			var cond []string
			switch r.Scope {
			case "level":
				cond = []string{fmt.Sprintf("ItemLevel >= %d", r.Level)}
			case "unique":
				cond = []string{"Rarity Unique"}
			case "currency":
				cond = []string{`Class == "Stackable Currency"`}
			}
			switch r.Action {
			case "show":
				b.rule("Show", cond, "BaseType", []string{r.Base}, styleMid)
			case "hide":
				b.rule("Hide", cond, "BaseType", []string{r.Base}, nil)
			}
		}
	}
}

type BuildMatch struct {
	Korean  map[string]string `json:"korean,omitempty"`
	Name    string            `json:"name"`
	Bases   []string          `json:"bases"`
	Classes []string          `json:"classes"`
	Hide    []string          `json:"hide"`
	Stats   []string          `json:"stats"`
}

func (b *builder) buildRules(m *BuildMatch) {
	if m == nil {
		return
	}
	b.rule("Show", nil, "BaseType", m.Bases, styleMid)
	// A match saved before 1.0 names Shields, three classes since.
	var hide []string
	for _, class := range m.Hide {
		if strings.EqualFold(class, "Shields") {
			hide = append(hide, "Tower Shields", "Targes", "Crest Shields")
		} else {
			hide = append(hide, class)
		}
	}
	b.rule("Hide", []string{"Rarity Normal", "Sockets 0", "Quality 0"}, "Class", hide, nil)
}
