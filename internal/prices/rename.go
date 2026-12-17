package prices

import "strings"

// RenameCurrency returns the list with every name as rename gives it now (the
// list given is left as it is). A row renamed onto a name another row already
// has gives way to that row, which takes the trade id and the exchange's
// markets only the renamed row had; of rows renamed onto the same name the
// first stays.
func RenameCurrency(list []CurrencyPrice, rename func(string) string) []CurrencyPrice {
	current := map[string]bool{}
	for _, c := range list {
		if rename(c.Name) == c.Name {
			current[strings.ToLower(c.Name)] = true
		}
	}
	out := make([]CurrencyPrice, 0, len(list))
	at := map[string]int{} // lowercase name -> its row in out
	var gone []CurrencyPrice
	for _, c := range list {
		to := rename(c.Name)
		k := strings.ToLower(to)
		_, taken := at[k]
		if to != c.Name && (current[k] || taken) {
			gone = append(gone, c)
			continue
		}
		if !taken {
			at[k] = len(out)
		}
		c.Name = to
		out = append(out, c)
	}
	for _, c := range gone {
		kept := &out[at[strings.ToLower(rename(c.Name))]]
		if kept.APIID == "" {
			kept.APIID = c.APIID
		}
		if len(kept.Markets) == 0 {
			kept.Markets = c.Markets
		}
	}
	return out
}
