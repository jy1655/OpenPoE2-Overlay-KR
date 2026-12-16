package overlay

import "testing"

// The plain text decides whether the longer one is asked for: currency must
// never be, the game copies nothing for it with Alt down.
func TestHasAdvancedText(t *testing.T) {
	for _, c := range []struct {
		name, raw string
		want      bool
	}{
		{"currency", "Item Class: Stackable Currency\nRarity: Currency\nDivine Orb\n--------\nStack Size: 26/10\n--------\nRandomises the numeric values of modifiers on an item\n--------\nRight click this item then left click an item to apply it.\nShift click to unstack.\n", false},
		{"single currency", "Item Class: Stackable Currency\nRarity: Currency\nChaos Orb\n--------\nRemoves a random modifier\n", false},
		{"gem", "Item Class: Skill Gems\nRarity: Gem\nArc\n--------\nLevel: 12\n", false},
		{"plain rare", "Item Class: Gloves\nRarity: Rare\nSoul Claw\nWar Wraps\n--------\nEvasion Rating: 94\n--------\nItem Level: 80\n--------\nAdds 7 to 14 Physical Damage to Attacks\n25% increased Critical Hit Chance\n", true},
		{"unidentified rare", "Item Class: Gloves\nRarity: Rare\nWar Wraps\n--------\nItem Level: 80\n--------\nUnidentified\n", false},
		{"white base", "Item Class: Gloves\nRarity: Normal\nWar Wraps\n--------\nEvasion Rating: 94\n--------\nItem Level: 80\n", false},
	} {
		item, err := ParseItem(c.raw, Catalog{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := item.HasAdvancedText(); got != c.want {
			t.Errorf("%s: %v, want %v (rarity %q, stack %d, %d mods)", c.name, got, c.want, item.Rarity, item.StackSize, len(item.Mods))
		}
	}
}
