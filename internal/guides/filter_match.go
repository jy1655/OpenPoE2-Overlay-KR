package guides

import (
	"encoding/xml"
	"errors"
	"slices"
	"strings"

	"poe2filter/internal/filter"
	"poe2filter/internal/overlay"
)

// Match the equipped set (including both weapon swaps), never the build's stash.
func FilterMatch(data []byte) (*filter.BuildMatch, error) {
	var doc xmlBuildDoc
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.XMLName.Local != "PathOfBuilding2" {
		return nil, errors.New("expected a PoE2 build")
	}
	slots := doc.Items.Loose
	for _, set := range doc.Items.Sets {
		if set.ID == doc.Items.Active || (doc.Items.Active == "" && slots == nil) {
			slots = set.Slots
		}
	}
	items := map[string]string{}
	for _, it := range doc.Items.Items {
		items[it.ID] = it.Text
	}
	loc := overlay.LocaleByLang("ko")
	m := &filter.BuildMatch{Korean: map[string]string{}}
	// Offer exclusions only for a positively identified ranged setup. An unknown
	// weapon or a different swap suppresses all inferred exclusions.
	ranged, meleeOrCaster, unknown := false, false, false
	add := func(dst *[]string, v string) {
		if v != "" && !slices.Contains(*dst, v) {
			*dst = append(*dst, v)
		}
	}
	stats := map[string]int{}
	for _, slot := range slots {
		if slot.ItemID == "" || slot.ItemID == "0" {
			continue
		}
		it := parseItemText(items[slot.ItemID], koNamer{loc})
		_, class := loc.ObservationBase(it.Base, "")
		if strings.HasPrefix(slot.Name, "Weapon") {
			switch class {
			case "Bows", "Crossbows":
				ranged = true
			case "Wands", "Staves", "Sceptres", "Quarterstaves", "One Hand Maces", "Two Hand Maces", "Daggers", "Spears", "Flails", "Talismans", "Claws", "One Hand Axes", "Two Hand Axes", "One Hand Swords", "Two Hand Swords":
				meleeOrCaster = true
			case "Quivers", "Tower Shields", "Targes", "Crest Shields", "Bucklers", "Foci":
			default:
				unknown = true
			}
		}
		if class == "" {
			continue
		}
		add(&m.Bases, it.Base)
		m.Korean[it.Base] = loc.ItemDisplayName(it.Base)
		add(&m.Classes, class)
		for _, p := range it.ModPatterns {
			stats[p.EN]++
			if p.KO != "" {
				m.Korean[p.EN] = p.KO
			}
		}
	}
	if len(m.Bases) == 0 {
		return nil, errors.New("no known equipped bases")
	}
	if ranged && !unknown && !meleeOrCaster {
		for _, c := range []string{"One Hand Maces", "Two Hand Maces", "Quarterstaves", "Tower Shields", "Targes", "Crest Shields", "Bucklers", "Foci"} {
			if !slices.Contains(m.Classes, c) {
				m.Hide = append(m.Hide, c)
			}
		}
	}
	if meleeOrCaster && !ranged && !unknown && !slices.Contains(m.Classes, "Quivers") {
		m.Hide = []string{"Bows", "Crossbows", "Quivers"}
	}
	for p := range stats {
		m.Stats = append(m.Stats, p)
	}
	slices.SortFunc(m.Stats, func(a, b string) int {
		if stats[a] != stats[b] {
			return stats[b] - stats[a]
		}
		return strings.Compare(a, b)
	})
	m.Stats = m.Stats[:min(len(m.Stats), 8)]
	slices.Sort(m.Classes)
	slices.Sort(m.Bases)
	return m, nil
}
