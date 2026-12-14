package guides

import (
	"testing"

	glossary "poe2filter/docs/ko"
)

// The Korean client writes some pairs of items alike (Ashbark Talisman and
// Cinderbark Talisman). Such a name links to neither item: taking whichever
// the map gives first would change from one start to the next. The English
// names still link.
func TestGuideLinksSkipAKoreanNameTwoItemsShare(t *testing.T) {
	byKorean := map[string][]string{}
	for en, it := range glossary.Load().Items {
		if it.Group != "gem" {
			byKorean[it.KO] = append(byKorean[it.KO], en)
		}
	}
	m := guideMatcher(map[string]string{}, map[string]bool{})
	linked := map[string]string{}
	for _, n := range m.names {
		if n.kind == "item" {
			linked[n.text] = n.en
		}
	}
	shared := 0
	for ko, names := range byKorean {
		if len(names) < 2 {
			continue
		}
		shared++
		if en, ok := linked[ko]; ok {
			t.Errorf("%s is two items (%v) and links to %s", ko, names, en)
		}
		for _, en := range names {
			if linked[en] != en {
				t.Errorf("%s no longer links by its English name", en)
			}
		}
	}
	t.Logf("%d Korean names shared by two items", shared)
}
