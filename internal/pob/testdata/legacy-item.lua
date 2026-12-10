-- Model the older item API on a parsed ring, keeping the installed PoB's
-- calculation engine and the real comparison entry point.
local slot = build.itemsTab.slots["Ring 1"]
build.itemsTab.items[slot.selItemId].GetModLineVariantCount = false
return compare("Item Class: Rings\nRarity: Rare\nNew Band\nIron Ring\n--------\n+80 to maximum Life", '["Ring 1"]')
