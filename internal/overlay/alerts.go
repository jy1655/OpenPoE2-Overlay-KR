package overlay

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"poe2filter/internal/prices"
)

// Item alerts: rules the player writes ("boots with 80 Life and 60 total
// resistance") checked against every item the price check or the item info
// key reads. A matching item gets a badge on its card, and the rule's sound
// when it has one. The idea is Poe-Lurker's item alerts
// (https://github.com/C1rdec/Poe-Lurker, MIT); the rules and stats here are
// this app's own.

// AlertStats are the numbers a rule can ask for, in the order the editor
// lists them. Totals add up every line of the item that gives the stat
// (implicit, explicit, rune, crafted…).
var AlertStats = []string{
	"life", "mana", "energyShield", "armour", "evasion", "spirit",
	"fireRes", "coldRes", "lightningRes", "chaosRes", "elementalRes", "totalRes",
	"movementSpeed", "strength", "dexterity", "intelligence", "attributes",
	"itemLevel", "quality", "sockets",
}

// AlertCondition asks that the item's Stat be at least Min.
type AlertCondition struct {
	Stat string  `json:"stat"`
	Min  float64 `json:"min"`
}

// AlertRule is one rule: every condition must hold, on an item of one of
// Classes (English item classes as the game copies them; none: any item).
// Sound is a game alert sound id ("": silent).
type AlertRule struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Enabled    bool             `json:"enabled"`
	Classes    []string         `json:"classes,omitempty"`
	Conditions []AlertCondition `json:"conditions"`
	Sound      string           `json:"sound,omitempty"`
}

// AlertMatch is a rule an item met, as its card shows it.
type AlertMatch struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Sound string `json:"sound,omitempty"`
}

// MaxAlertRules and MaxAlertConditions keep the file and the editor small.
const (
	MaxAlertRules      = 30
	MaxAlertConditions = 6
	maxAlertName       = 60
)

// alertSources: the wording of a modifier line (as normalizeStat reads it)
// and the stats it adds to.
var alertSources = func() map[string][]string {
	src := map[string][]string{
		"# to maximum Life":                     {"life"},
		"# to maximum Mana":                     {"mana"},
		"# to maximum Energy Shield":            {"energyShield"},
		"# to Spirit":                           {"spirit"},
		"# to Strength":                         {"strength"},
		"# to Dexterity":                        {"dexterity"},
		"# to Intelligence":                     {"intelligence"},
		"# to Strength and Dexterity":           {"strength", "dexterity"},
		"# to Strength and Intelligence":        {"strength", "intelligence"},
		"# to Dexterity and Intelligence":       {"dexterity", "intelligence"},
		"# to all Attributes":                   {"strength", "dexterity", "intelligence"},
		"#% to Fire Resistance":                 {"fireRes"},
		"#% to Cold Resistance":                 {"coldRes"},
		"#% to Lightning Resistance":            {"lightningRes"},
		"#% to Chaos Resistance":                {"chaosRes"},
		"#% to all Elemental Resistances":       {"fireRes", "coldRes", "lightningRes"},
		"#% to Fire and Cold Resistances":       {"fireRes", "coldRes"},
		"#% to Fire and Lightning Resistances":  {"fireRes", "lightningRes"},
		"#% to Cold and Lightning Resistances":  {"coldRes", "lightningRes"},
		"#% to Fire and Chaos Resistances":      {"fireRes", "chaosRes"},
		"#% to Cold and Chaos Resistances":      {"coldRes", "chaosRes"},
		"#% to Lightning and Chaos Resistances": {"lightningRes", "chaosRes"},
		"#% increased Movement Speed":           {"movementSpeed"},
	}
	out := make(map[string][]string, len(src))
	for text, stats := range src {
		out[normalizeStat(text)] = stats
	}
	return out
}()

// ItemAlertStats are item's numbers by AlertStats key; a stat the item does
// not have is 0.
func ItemAlertStats(item Item) map[string]float64 {
	out := map[string]float64{}
	for _, mod := range item.Mods {
		if mod.Type == "pseudo" || mod.Type == "skill" {
			continue
		}
		for _, line := range strings.Split(mod.Text, "\n") {
			values := valuesOf(line)
			if len(values) == 0 {
				continue
			}
			for _, stat := range alertSources[normalizeStat(line)] {
				out[stat] += values[0]
			}
		}
	}
	out["elementalRes"] = out["fireRes"] + out["coldRes"] + out["lightningRes"]
	out["totalRes"] = out["elementalRes"] + out["chaosRes"]
	out["attributes"] = out["strength"] + out["dexterity"] + out["intelligence"]
	for _, p := range item.Properties {
		var key string
		switch p.Name {
		case "Armour":
			key = "armour"
		case "Evasion Rating":
			key = "evasion"
		case "Energy Shield":
			key = "energyShield"
		default:
			continue
		}
		// The card's total stands in for the lines that raise it.
		if v, err := strconv.ParseFloat(strings.TrimSpace(strings.Fields(p.Value + " 0")[0]), 64); err == nil {
			out[key] = v
		}
	}
	out["itemLevel"] = float64(item.ItemLevel)
	out["quality"] = float64(item.Quality)
	out["sockets"] = float64(item.RuneSockets)
	return out
}

// Match tells whether item meets the rule.
func (r AlertRule) Match(item Item, stats map[string]float64) bool {
	if !r.Enabled || len(r.Conditions) == 0 {
		return false
	}
	if len(r.Classes) > 0 && !slices.ContainsFunc(r.Classes, func(c string) bool { return strings.EqualFold(c, item.Class) }) {
		return false
	}
	for _, c := range r.Conditions {
		if stats[c.Stat] < c.Min {
			return false
		}
	}
	return true
}

// MatchAlerts lists the rules item meets, in the rules' order.
func MatchAlerts(item Item, rules []AlertRule) []AlertMatch {
	stats := ItemAlertStats(item)
	var out []AlertMatch
	for _, r := range rules {
		if r.Match(item, stats) {
			out = append(out, AlertMatch{ID: r.ID, Name: r.Name, Sound: r.Sound})
		}
	}
	return out
}

// NormalizeAlertRules drops unknown stats and classes' blanks, trims names,
// gives each rule an id and keeps the counts within bounds.
func NormalizeAlertRules(rules []AlertRule) []AlertRule {
	out := make([]AlertRule, 0, min(len(rules), MaxAlertRules))
	seen := map[string]bool{}
	for i, r := range rules {
		if len(out) >= MaxAlertRules {
			break
		}
		r.Name = strings.Join(strings.Fields(r.Name), " ")
		if n := []rune(r.Name); len(n) > maxAlertName {
			r.Name = string(n[:maxAlertName])
		}
		r.ID = strings.TrimSpace(r.ID)
		if r.ID == "" || seen[r.ID] {
			r.ID = "rule-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.Itoa(i)
		}
		seen[r.ID] = true
		var classes []string
		for _, c := range r.Classes {
			// 1.0 split Shields into three classes: a rule saved before
			// keeps matching every shield.
			for _, c := range retiredClass(strings.TrimSpace(c)) {
				if c != "" && !slices.Contains(classes, c) {
					classes = append(classes, c)
				}
			}
		}
		r.Classes = classes
		var conds []AlertCondition
		for _, c := range r.Conditions {
			if !slices.Contains(AlertStats, c.Stat) || math.IsNaN(c.Min) || math.IsInf(c.Min, 0) || len(conds) >= MaxAlertConditions {
				continue
			}
			conds = append(conds, c)
		}
		r.Conditions = conds
		if r.Conditions == nil {
			r.Conditions = []AlertCondition{}
		}
		r.Sound = strings.TrimSpace(r.Sound)
		out = append(out, r)
	}
	return out
}

// AlertPresets are rules for levelling a character, offered to start from.
// Names are filled in by the editor in the window's language (by ID).
func AlertPresets() []AlertRule {
	return []AlertRule{
		{ID: "preset-boots-speed", Enabled: true, Classes: []string{"Boots"}, Conditions: []AlertCondition{{Stat: "movementSpeed", Min: 10}}},
		{ID: "preset-boots-life-res", Enabled: true, Classes: []string{"Boots"}, Conditions: []AlertCondition{{Stat: "life", Min: 80}, {Stat: "elementalRes", Min: 60}}},
		{ID: "preset-res-total", Enabled: true, Conditions: []AlertCondition{{Stat: "elementalRes", Min: 70}}},
		{ID: "preset-life", Enabled: true, Classes: []string{"Body Armours", "Helmets", "Gloves", "Boots", "Belts", "Rings", "Amulets"}, Conditions: []AlertCondition{{Stat: "life", Min: 70}}},
	}
}

// alertFile is item_alerts.json.
type alertFile struct {
	Rules []AlertRule `json:"rules"`
}

// LoadAlertRules reads the rules at path (none when there is no file).
func LoadAlertRules(path string) ([]AlertRule, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []AlertRule{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f alertFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	return NormalizeAlertRules(f.Rules), nil
}

// SaveAlertRules writes rules to path and returns them as kept.
func SaveAlertRules(path string, rules []AlertRule) ([]AlertRule, error) {
	rules = NormalizeAlertRules(rules)
	raw, err := json.MarshalIndent(alertFile{Rules: rules}, "", "  ")
	if err != nil {
		return nil, err
	}
	return rules, prices.WriteFileAtomic(path, raw)
}

// retiredClass is the classes an item class of an earlier game version is
// now; any other class is itself.
func retiredClass(class string) []string {
	if strings.EqualFold(class, "Shields") {
		return []string{"Tower Shields", "Targes", "Crest Shields"}
	}
	return []string{class}
}
