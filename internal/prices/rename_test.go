package prices

import (
	"fmt"
	"strings"
	"testing"
)

func TestRenameCurrency(t *testing.T) {
	renames := map[string]string{"Crimson Silver": "Sanguar Oil", "Crimson Copper": "Sanguar Resin", "Old Resin": "Sanguar Resin"}
	rename := func(name string) string {
		if to := renames[name]; to != "" {
			return to
		}
		return name
	}
	markets := []MarketPrice{{Base: "exalted", ValueEx: 4, Units: 10, Hours: 1}}
	list := []CurrencyPrice{
		{Name: "Crimson Silver", APIID: "crimson-silver", ValueEx: 15, Markets: markets},
		{Name: "Crimson Copper", APIID: "crimson-copper", ValueEx: 4},
		{Name: "Old Resin", APIID: "old-resin", ValueEx: 1},
		{Name: "Sanguar Oil", ValueEx: 16},
		{Name: "Divine Orb", APIID: "divine", ValueEx: 100},
	}
	var got []string
	for _, c := range RenameCurrency(list, rename) {
		got = append(got, fmt.Sprintf("%s %s %g %d", c.Name, c.APIID, c.ValueEx, len(c.Markets)))
	}
	if want := "Sanguar Resin crimson-copper 4 0, Sanguar Oil crimson-silver 16 1, Divine Orb divine 100 0"; strings.Join(got, ", ") != want {
		t.Errorf("got  %s\nwant %s", strings.Join(got, ", "), want)
	}
	if list[0].Name != "Crimson Silver" {
		t.Error("the list given was changed")
	}
}
