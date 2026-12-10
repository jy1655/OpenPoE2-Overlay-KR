package trade

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Observation is the allowlist projected from a fetch response. Credentials,
// listing notes, seller identity and item descriptions never enter this type.
type Observation struct {
	Identified                                bool
	ID, League, Class, Base, Rarity, Currency string
	Level                                     int
	Listed                                    int64
	Amount                                    float64
	Stats                                     map[string][]float64
}

var observationStat = regexp.MustCompile(`^[a-z]+\.stat_[0-9]+$`)
var observationNumber = regexp.MustCompile(`[+-]?\d+(?:\.\d+)?`)

func (c *Client) observe(host, lang, league string, response evaluatedFetchResponse) {
	if c.Observe == nil {
		return
	}
	c.Observe(host, lang, func() []Observation { return response.observations(league) })
}

func (response evaluatedFetchResponse) observations(league string) []Observation {
	var result []Observation
	for _, row := range response.Result {
		item, p := row.Item, row.Listing.Price
		listed, err := time.Parse(time.RFC3339, row.Listing.Indexed)
		if err != nil || p == nil || p.Amount <= 0 || !listingIDRE.MatchString(row.ID) || item.BaseType == "" {
			continue
		}
		o := Observation{
			ID: row.ID, League: item.League, Base: item.BaseType, Level: item.Ilvl,
			Identified: item.Identified, Rarity: strings.ToLower(item.Rarity), Listed: listed.Unix(),
			Amount: p.Amount, Currency: p.Currency, Stats: map[string][]float64{},
		}
		if o.League == "" {
			o.League = league
		}
		if len(item.Properties) > 0 && len(item.Properties[0].Values) == 0 {
			o.Class = NormalizeClass(item.Properties[0].Name)
		}
		for _, hashes := range item.Extended.Hashes {
			for _, pair := range hashes {
				var id string
				if len(pair) > 0 && json.Unmarshal(pair[0], &id) == nil && observationStat.MatchString(id) {
					o.Stats[id] = nil
				}
			}
		}
		for _, lines := range [][]evaluatedModLine{item.ImplicitMods, item.ExplicitMods, item.CraftedMods, item.DesecratedMods, item.FracturedMods, item.RuneMods, item.EnchantMods} {
			for _, line := range lines {
				id := strings.TrimPrefix(line.Hash, "stat.")
				if !observationStat.MatchString(id) {
					continue
				}
				var values []float64
				// The dash in a damage range separates two positive endpoints.
				desc := damageRangeRE.ReplaceAllString(cleanTradeDescription(line.Description), "$1 $2")
				for _, n := range observationNumber.FindAllString(desc, -1) {
					if v, err := strconv.ParseFloat(n, 64); err == nil {
						values = append(values, v)
					}
				}
				o.Stats[id] = values
			}
		}
		result = append(result, o)
	}
	return result
}
