package filter

// ResetRules returns cur with every filter setting back at its default: the
// threshold, look, sounds, groups, lists and the "hidden by me" list. What
// belongs to the player's machine and the app stays: league, filter name and
// base filter, the price scans, language, updates and notifications, and the
// data read from the base filter.
func ResetRules(cur Config) Config {
	d := DefaultConfig()
	d.FilterName, d.LeagueName, d.LeagueAuto, d.CustomBaseFilter = cur.FilterName, cur.LeagueName, cur.LeagueAuto, cur.CustomBaseFilter
	d.LeagueSeason = cur.LeagueSeason
	d.ExceptionalScan, d.SharedScan, d.ScanBudgetPct = cur.ExceptionalScan, cur.SharedScan, cur.ScanBudgetPct
	d.Language, d.AutoUpdateEnabled, d.AutoUpdateHours = cur.Language, cur.AutoUpdateEnabled, cur.AutoUpdateHours
	d.NotifyEnabled, d.ReloadInGame, d.ConfigVersion = cur.NotifyEnabled, cur.ReloadInGame, cur.ConfigVersion
	d.Stacked, d.Exotics, d.LowLevelExceptional = cur.Stacked, cur.Exotics, cur.LowLevelExceptional
	d.Normalize()
	return d
}
