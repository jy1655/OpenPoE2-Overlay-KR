<p align="center"><img src="docs/logo.png" alt="MrW Overlay for POE 2" width="520"></p>

<p align="center"><b>A loot filter that knows today's prices, and every tool you'd otherwise go hunting for, in one app.</b><br>
Price check, trade, live search, a crafting sim, Expedition prices, map loot tracking. It sits quietly in the tray while you map.</p>

<p align="center">
  <a href="https://apps.microsoft.com/detail/9PM376D3LFBG?cid=github"><img src="https://get.microsoft.com/images/en-us%20dark.svg" alt="Get it from Microsoft" height="48"></a>
  <a href="https://buymeacoffee.com/mrworth"><img src="docs/bmc-button.svg" alt="Buy me a coffee" height="44"></a>
</p>
<p align="center">
  <a href="../../releases/latest"><img src="https://img.shields.io/github/v/release/kadircelebi/mrw-overlay-poe2?label=release&color=c8aa6e" alt="Latest release"></a>
  <a href="https://chromewebstore.google.com/detail/ibjjhhjnfdokcbfckecbpkpibpdclpmn"><img src="https://img.shields.io/badge/Chrome_Web_Store-approved-4285F4?logo=googlechrome&logoColor=white" alt="Chrome Web Store"></a>
  <a href="https://microsoftedge.microsoft.com/addons/detail/djfodaadmhknalfdphcadiojbfabedlc"><img src="https://img.shields.io/badge/Edge_Add--ons-approved-0078D7?logo=microsoftedge&logoColor=white" alt="Edge Add-ons"></a>
  <a href="https://addons.mozilla.org/firefox/addon/mrw-overlay-for-poe-2-bridge/"><img src="https://img.shields.io/badge/Firefox_Add--ons-approved-FF7139?logo=firefoxbrowser&logoColor=white" alt="Firefox Add-ons"></a>
  <a href="https://discord.gg/835k5r4k8k"><img src="https://img.shields.io/badge/Discord-join-5865F2?logo=discord&logoColor=white" alt="Discord"></a>
  <a href="https://www.youtube.com/@MrWOverlay"><img src="https://img.shields.io/badge/YouTube-watch-FF0000?logo=youtube&logoColor=white" alt="YouTube"></a>
  <img src="https://img.shields.io/badge/languages-EN%20%7C%20TR%20%7C%20%E7%B9%81%E9%AB%94%E4%B8%AD%E6%96%87%20%7C%20RU-555" alt="English, Turkish, Traditional Chinese, Russian">
  <img src="https://img.shields.io/badge/game_languages-10-555" alt="Works with the game in 10 languages">
</p>

<p align="center"><a href="README.tr.md">Türkçe</a> · <a href="https://poe2.mrwproject.com">Website</a></p>

<p align="center"><img src="docs/hero.jpg" alt="MrW Overlay for POE 2" width="900"></p>

## Why MrW Overlay?

- **One app instead of seven.** Loot filter, price check, trade and live search, crafting sim, Expedition prices, sales and map loot tracking, game hotkeys. No more alt-tabbing between a dozen tools and websites.
- **Your filter follows the market.** You set a value, say 50 ex. Drops worth more get a strong highlight, cheap ones get hidden or dimmed. As prices move, the filter keeps up, and you never edit a list by hand mid-league.
- **Plays in your game's language.** English, Deutsch, Français, Español, Português, Русский, 日本語, 한국어, 繁體中文 or Türkçe: the price check, trade and Expedition prices read items the way your game writes them, show them in that language, and bring listings back in it. Turkish is new in the game: its listings come back in English, and a modifier the game has not translated yet is read in English. Every language the game offers works except Thai, which is not supported.
- **Approved everywhere it ships.** Microsoft Store, Chrome Web Store, Edge Add-ons and Firefox Add-ons have all reviewed and approved it.
- **Free.** No paywall, no "premium" features. Everyone gets the same app.

## Watch the tour

<p align="center"><a href="https://youtu.be/h7H9hItF6ug"><img src="docs/video-tour.jpg" alt="Watch the four-minute tour on YouTube" width="800"></a></p>

<p align="center">Four minutes, start to finish: the loot filter, price check, trade, crafting, Expedition prices and map tracking, all in the game.<br>
Shorter clips of single features are on the <a href="https://www.youtube.com/@MrWOverlay">YouTube channel</a>.</p>

## Features

### Live-price loot filter
Built on top of [NeverSink's filter](https://github.com/NeverSinkDev/NeverSink-Filter-for-PoE2): all of NeverSink's work stays, and your price rules go on top. Uniques are priced from poe.ninja, currency and stackables from the trades completed on the in-game Currency Exchange (poe2scout and poe.ninja fill in what rarely trades there), and exceptional bases (extra sockets, 21%+ quality) from the official trade site. MrW Overlay's own servers work out these prices and scan those bases around the clock, so you get the prices ready-made. The filter updates itself every 4 hours by default, and the game loads the new one after your next loading screen.

<p align="center"><img src="docs/filter-ground.jpg" alt="Filtered drops on the ground" width="800"></p>

### Your own groups, colours and sounds
Make up to 12 groups: lists of items to always show or hide, or value tiers with their own threshold in ex, chaos or div. Each group gets its own colour, beam, minimap icon and sound. You can pick from the app's ready-made styles, NeverSink's 68, or your own. All 26 in-game alert sounds can be previewed before you pick one.

<p align="center"><img src="docs/groups.png" alt="Item groups" width="440"> <img src="docs/look.png" alt="Look editor" width="440"></p>

### Map loot, Alt+I
See what each map really brought. The app reads the currency in your inventory off the screen before a map and again after it; what the inventory gained, at the loot filter's prices, is that map's loot. The Tracker's Map loot tab adds it up with your times from the game's log: session time, time in maps and in the hideout, loot per map and per hour, average and last map time, the best map and what came in most. A small box over the game, in maps too, shows the figures you pick, and **Start a new session** lets you compare one farm with the next without deleting anything. Two more switches add each map's experience and gold, with XP per map and per hour and an estimate of how many maps the next level takes.

Pick how it reads in **Settings → Tracker and map loot → Inventory scan**. It stays **Off** until you choose:

- **Automatic:** in your hideout or town, whenever the inventory is open, the app reads it about once a second. Nothing is read in a map. Opening a map from the atlas opens the inventory anyway (the waystone goes into the device), so the last read before you leave is where the map starts, and the box shows **Base read** with its time. When you come back, open the inventory before you put anything in the stash: the first seconds it is open tell what the map brought, and the box counts down while it reads. Stashing after that changes nothing.
- **Manual:** nothing is read on its own. Press **Alt+I** with the inventory open in your hideout before the map, and again when you are back, before stashing anything. Alt+I also shows what your inventory is worth at any time, in either rule.

<p align="center"><img src="docs/map-loot-box.png" alt="Map loot box over the game" width="330"> <img src="docs/map-loot-box-full.png" alt="The box with every figure picked" width="330"></p>

> **What counts:** only items traded on Ange's Currency Exchange: currency, omens, essences, splinters, fragments, catalysts, uncut gems, flux and the like. Uniques, rares, gear, waystones and anything else whose worth depends on its mods are left out, because the screen doesn't tell what they are.
>
> **Good to know:**
> - What goes into the stash before the read after a map is not counted. In Automatic, things bought or traded in the first seconds back count as loot.
> - When a cell is not read for sure (a missing digit, a gem level), the card and the Tracker name it, such as "row 2, column 7", and that map's figure may be off.
> - Hideout time leaves out AFK time and anything past 10 minutes of one stay there, so a break doesn't spoil your per-hour figure.
> - To read without a tooltip in the way, Alt+I moves the mouse pointer off the items for a moment and puts it back. It never clicks.
> - **Experience and gold** are two switches in the same settings, both off until you turn them on. Gold is read from under the inventory and the pointer doesn't move for it. Experience is read from the experience bar's tooltip, so the pointer goes down onto the bar for a moment and back: with Alt+I at each press in your hideout or town, and in Automatic, without a key press, once when the inventory first opens after a map, never while a mouse button is held. A map's figure is the read after it less the read before it, so experience lost to a death and gold spent between the two reads count against it. If a read is missing, that map shows "—".

<p align="center"><img src="docs/map-loot-tracker.png" alt="Map loot in the Tracker" width="560"> <img src="docs/inventory-scan-settings.png" alt="Inventory scan settings" width="300"></p>

### Price check, Alt+E
Hover an item in game and press Alt+E. A small window reads the item, lets you toggle affixes, DPS and properties in or out, and searches the official trade site. It can also read skill gems from the Skills panel and Expedition rewards straight off your screen.

<p align="center"><img src="docs/price-check.png" alt="Alt+E price check on a unique" width="400"> <img src="docs/price-check-currency.png" alt="Alt+E price check on currency" width="480"></p>

**What is your filter doing with this?** The same window tells you whether your loot filter shows or hides the item, and which rule decided it. Don't want to see it again? **Alt+H** hides it from the filter, either for good or only while it's cheap. Everything you hide lands in "Hidden by me", where you can undo it.

<p align="center"><img src="docs/filter-assistant.png" alt="What the filter does with this item" width="400"> <img src="docs/hide.png" alt="Alt+H hide in the loot filter" width="480"></p>

### Trade and live search, Alt+M
The full trade search in a window over the game: every search in its own tab, saved searches in folders, one-click "search with this item's mods", search by modifier tier ("T2 or better") instead of guessing numbers, and a button that takes you to the seller's hideout for instant-buyout listings. Live searches ping you with a sound and a notification while you keep playing.

<p align="center"><img src="docs/market.png" alt="Market" width="440"> <img src="docs/live-search.png" alt="Live search" width="440"></p>

**A regex for your stash.** Tick the properties you are after and copy a regex for the game's own search box. Paste it into the stash and only the matching items stay lit. An affix's minimum counts too: "+# to maximum Life" with a minimum of 85 lights up only items with 85 or more. Maximums, and affixes with several numbers, match by presence only.

<p align="center"><img src="docs/stash-regex.jpg" alt="A regex from the market window in the stash search: only the matching waystones stay lit" width="560"></p>

### Theoretical Craft, Alt+F
A crafting sim built to behave like the game's own crafting: real bases, real mod weights and tiers, orbs, omens, essences, Desecrate, Fracturing, catalysts, Vaal and Sanctify, jewels, alloys and liquids. Pick up an orb and click the item, just like in game. The window shows the odds of each mod before you click, tracks what the craft has cost you at today's prices, and price-checks the result. Press Alt+F over an item in game and that item opens in the craft window, ready for your next step; anywhere else the window opens as you left it.

<p align="center"><img src="docs/craft.png" alt="Theoretical Craft" width="900"></p>

### Expedition prices and Well of Souls tiers, Alt+Q
Open the Runeshape Combinations panel and press Alt+Q. Every reward gets a price label, coloured by your value groups. One key press is one read: Alt+Q never watches your screen.

<p align="center"><img src="docs/expedition.jpg" alt="Expedition reward prices" width="800"></p>

**Your choices, added up.** After Alt+Q, click the reward you take: the app keeps it with the map it was chosen in. A small box over the game adds up this map's and this session's choices (it can list their names too), and the Tracker's Expedition tab shows every map with its choices and totals for the session, the day and the league.

> **Note:** the app cannot see what drops and never chooses for you. It only follows the choices you click after an Alt+Q read.

<p align="center"><img src="docs/expedition-box.png" alt="Expedition choices over the game" width="400"> <img src="docs/expedition-history.png" alt="Expedition history in the Tracker" width="480"></p>

**Well of Souls tiers.** The same key works at the Well of Souls. After Reveal, press Alt+Q and each offered modifier gets its tier and value range beside it; an Abyss lord's modifier shows the lord's name. When the tier depends on the item, press Alt+E on the item first. It works with the game in English, German, French, Spanish, Portuguese, Russian, Japanese, Korean and Traditional Chinese.

<p align="center"><img src="docs/well-of-souls.jpg" alt="Alt+Q at the Well of Souls: tier and range beside each offered modifier, the lord's name on an Abyss lord's modifier" width="560"></p>

### Sales tracker, Alt+K
Your merchant (Ange) sales, day by day, with totals for this game session, today and the league at today's rates, and a search over everything you sold. The app reads your own sales history from pathofexile.com through the browser link, shortly after Ange speaks in game, and keeps it on your PC, so the history keeps growing past the trade site's last 100 sales. An optional small strip over the game shows this session's and the league's earnings: clicks go through to the game, and you can drag it anywhere on the screen. Both stay off until you turn them on.

<p align="center"><img src="docs/tracker.png" alt="Sales tracker" width="480"> <img src="docs/earnings.png" alt="Earnings strip over the game" width="400"></p>

### Campaign box
A small box over the game says what to watch for in the campaign area you are in: lasting rewards not to miss, optional stops, how to find the way and where to go next. It follows you by itself from the game's log and hides in maps and hideouts. All four acts and the interludes can also be read in the tracker's Campaign tab, where you turn the box on. The notes are in English and Turkish.

<p align="center"><img src="docs/campaign-box-act3.png" alt="Campaign box over the game in Act 3" width="400"> <img src="docs/campaign-box-act4.png" alt="Campaign box over the game in Act 4" width="400"></p>

<p align="center"><img src="docs/campaign-tracker.png" alt="Campaign tab in the tracker" width="640"></p>

### Campaign speedrun
Every character's campaign is timed from the game's log, act by act: time in areas, towns, trials and the hideout, loading screens, deaths and level. Each act's split is set against your best run, with your best segment for each act marked in gold. An optional box over the game shows the run's clock and how far ahead or behind you are; Alt+T opens every act's split. It only shows while a campaign run is on.

<p align="center"><img src="docs/speedrun-times.png" alt="Campaign run times in the tracker" width="480"> <img src="docs/speedrun-box.png" alt="Speedrun box over the game with every act's split" width="320"></p>

### Filter profiles: templates and public profiles
Keep separate setups for league start, Expedition farming or a strict endgame filter, and switch with one click; the panel's header shows which one is in use. A new profile can start from a template: Campaign for the acts, Endgame Start or Endgame Middle for the first maps (Middle hides waystones below T6), then Mapping Soft, Strict or Uber Strict, each with its NeverSink base, value threshold and value groups already set. On a new install the panel asks where you are in the game and offers the same templates.

<p align="center"><img src="docs/start-card.png" alt="The start card on a new install" width="330"> <img src="docs/profile-templates.png" alt="Profile templates in Settings" width="560"></p>

Publish a profile so other players can follow it, or browse what others shared, most followed first. A profile you follow updates itself when its author changes it.

<p align="center"><img src="docs/profiles.png" alt="Public profiles" width="800"></p>

### Themes
The app's own look is up to you: pick MrW Default, Dark or Light, or copy one and make it yours. Your theme is separate from your loot filter colours.

<p align="center"><img src="docs/themes.png" alt="Dark and Light app themes" width="900"></p>

### And the small things
- **Game hotkeys:** F5 /hideout, F6 /dnd, F7 invites your last whisperer, F8 sends a canned reply. All editable.
- **App in four languages, game in ten:** the app itself speaks English, Türkçe, 繁體中文 and Русский. The price check, trade, Expedition and Well of Souls labels follow your game instead: English, German, French, Spanish, Portuguese, Russian, Japanese, Korean, Traditional Chinese or Turkish. Item names inside the loot filter stay in English, because that is what the game's filter matches in every language.
- **Threshold on or off:** turn the value threshold off and nothing is highlighted or hidden for its price. Only your value groups go by price, and NeverSink decides the rest.
- **Profiles as files:** export a profile and hand it to a friend, or export just the finished filter.

## Built to do it right

A feature doesn't ship until it really works in game and plays by the rules.

- **No memory reading, no input automation.** The app never touches the game's memory and never presses keys or clicks for you. One hotkey is one action. The only thing it moves is the mouse pointer, for a moment: when Alt+I reads the inventory and, if you turn on experience reading in Automatic, once after each map.
- **Gentle with the trade site.** Every request follows the rate limits the trade site announces. Exceptional bases are scanned on MrW Overlay's own servers, so your trade quota stays yours.
- **Screen reading only when you ask.** Expedition, Well of Souls and gem reading capture the screen once per key press and read it on your PC with Windows' built-in OCR, in your game's language. The inventory scan is off until you pick Manual or Automatic. Nothing is uploaded.
- **Your session stays on your PC.** If you connect your pathofexile.com account, the session is encrypted with Windows DPAPI and only ever sent to pathofexile.com.
- **Weak data never hides loot.** A unique with a single listing, or an exceptional with only a few, is never a reason to hide it.
- **Built in the open.** Every GitHub release exe is built from this repository by [GitHub Actions](.github/workflows/release.yml), never on a developer's machine, so what you download is the code you can read here.
- **Safe updates.** The GitHub build checks every update against its SHA-256 and rolls back if the new version won't start. The Store build is updated by the Store.
- **Light in the tray.** Measured idle: about 0.2% of one CPU core.
- **Tested by real players, all the time.** A group of active players uses the app every day and tries each new feature in their own maps.
- **Automated tests.** More than 430 of them cover the filter rules, the trade client, the item parser and the crafting engine, and every release passes them.
- **Keeps up on its own.** Prices and NeverSink's filter refresh by themselves, with no app update needed. App updates follow the game's patches.

## Install

- **Microsoft Store (recommended):** [MrW Overlay for POE 2](https://apps.microsoft.com/detail/9PM376D3LFBG?cid=github). Installs and updates like any Store app, no SmartScreen warning.
- **GitHub:** grab `poe2filtre-windows-amd64.exe` from [Releases](../../releases/latest). It is a single file with no installer. The exe is not code-signed, so SmartScreen may say "Windows protected your PC": click **More info → Run anyway**. The SHA-256 is in the release notes.

Then:

1. Find the app in the system tray. Click the icon for the panel, right-click for the menu.
2. In game: **Options → Item Filter → auto_updated**.
3. After each update the app types `/reloaditemfilter` into the chat once your next loading screen is over, and the game loads the new filter. If you turn that off (**Settings → Updates**), press **Reload** next to the filter yourself.

Windows 10/11 with WebView2 (built into Windows 11). Settings live in `%APPDATA%\PoE2Filtre`, shared by both builds.

### Uninstall

- **Microsoft Store:** Windows Settings → Apps → Installed apps → MrW Overlay for POE 2 → Uninstall.
- **GitHub exe:** if you turned on **Run at Windows startup**, turn it off in the app's settings first. Then right-click the tray icon → **Quit** and delete the exe.

To remove your settings too, delete `%APPDATA%\PoE2Filtre`. The generated filter is `auto_updated.filter` in `Documents\My Games\Path of Exile 2`; delete it if you no longer want it in game.

### Browser extension (optional)
For live search, hideout travel, the sales tracker and bigger searches, the app needs your pathofexile.com session. A small extension hands it over: [Chrome](https://chromewebstore.google.com/detail/ibjjhhjnfdokcbfckecbpkpibpdclpmn) · [Edge](https://microsoftedge.microsoft.com/addons/detail/djfodaadmhknalfdphcadiojbfabedlc) · [Firefox](https://addons.mozilla.org/firefox/addon/mrw-overlay-for-poe-2-bridge/). It only acts when you press **Settings → Account → Connect browser**. It reads the session cookie and your account name and passes them to the app on your own PC (`127.0.0.1`). It never asks for your password and never changes the page. Source: [`browser-extension/`](browser-extension/).

## FAQ

**The filter doesn't change in game.** The app reloads it after the next loading screen, while the game is in front. To load it right away, type `/reloaditemfilter` in chat or use Options → Item Filter → **Reload**. No restart needed.

**Can this get me banned?** The app reads no game memory and never clicks. It writes a text file, copies an item with the game's own copy command when you press the hotkey, types chat lines the way you would (your game commands, and `/reloaditemfilter` after a filter update), reads the screen where you turned that on, and talks to the public trade API within its limits.

**Too much / too little is hidden.** Change the value threshold first, then NeverSink's strictness. The strictness sets the base and the threshold sets your rules.

**I always want to see one item.** Add it to "Always show", or make your own group. For only its unique version, write `Base name|unique`.

**Why does a cheap unique still get the big highlight?** Uniques drop unidentified, and a loot filter can only see their base (Sapphire Ring, Heavy Belt…), not which unique it is. So the app looks at every unique that can drop on that base and goes by the most valuable one. Say three Sapphire Ring uniques are cheap and one is worth a lot: every unique Sapphire Ring gets highlighted, because the one on the ground might be the expensive one. Identify it to see which one you got. If that base isn't worth stopping for, **Alt+H** hides its uniques, for good or only while they stay cheap. A price backed by a single listing is never a reason to hide a base.

**I want different setups for different content.** Settings → Profiles: save, switch, export, or follow a public profile.

**My game isn't in English.** Nothing to set: the app sees the language in what you copy and in the game's settings. For Skills panel gems and Expedition rewards, Windows needs the OCR for that language (Windows Settings → Time & language → Language & region → add the language). Without it, Windows reads with your display language, which works for Latin letters but not for Russian, Japanese, Korean or Chinese.

**What if a price source goes down?** The last known prices are kept and the filter is still written.

**I want to start over.** Quit the app and delete `%APPDATA%\PoE2Filtre`.

## Support the project

MrW Overlay is free and will stay free. It takes a lot of evenings to keep it in line with every patch and league. If it saves you time, you can [buy me a coffee](https://buymeacoffee.com/mrworth) (no account needed, card, Apple Pay or Google Pay), sponsor it monthly on [GitHub Sponsors](https://github.com/sponsors/kadircelebi), or just leave a ⭐ on this page. Support unlocks nothing in the app; everyone gets every feature.

<p><a href="https://buymeacoffee.com/mrworth"><img src="docs/bmc-button.svg" alt="Buy me a coffee" height="40"></a> <a href="https://github.com/sponsors/kadircelebi"><img src="https://img.shields.io/badge/GitHub_Sponsors-kadircelebi-EA4AAA?logo=githubsponsors&logoColor=white" alt="GitHub Sponsors"></a></p>

Found a bug or have an idea? [Open an issue](../../issues/new/choose), or come say hi on [Discord](https://discord.gg/835k5r4k8k).

## Privacy

The app has no telemetry or analytics, and it never sends your session cookie or account name to MrW Overlay's servers.

It reads public data: prices from MrW Overlay's shared price file on GitHub, or, when that is more than six hours old, straight from [poe.ninja](https://poe.ninja/), [poe2scout](https://poe2scout.com/) and GGG's public Currency Exchange digests (`web.poecdn.com`); listings from the official trade API (from its edition in your game's language, such as de.pathofexile.com, when you play in another language), and NeverSink's filter from GitHub.

- **Browser extension:** if you connect it, it sends your session and account name only to the app on the same PC. They are stored with Windows DPAPI, the session is sent only to `www.pathofexile.com` for trade actions you ask for, and **Settings → Account → Disconnect** deletes both.
- **Sales tracker:** this is off by default. When on, the app reads your own merchant sales from `www.pathofexile.com` with the linked session and keeps them only on your PC. **Delete kept sales** in the Tracker window removes them.
- **Public profiles:** these are optional. Only publishing or following talks to the MrW Overlay profile server (`profiles.mrwproject.com`). Publishing makes the profile's filter settings, its name, description and tags, and your account name (as the author) public. League, language, file paths, sound files, your session and price settings are never sent. Following stores a hash of a random install key, plus a salted hash of the IP (not the IP itself) to limit abuse. Unpublishing deletes the profile and its followers.
- **Inventory scan:** this is off by default. When on, the app captures the inventory part of the game window (Manual: at each Alt+I; Automatic: about once a second while you are in a hideout or town with the inventory open) and reads it on your PC. With their switches on, it also reads the gold under the inventory and the experience bar's tooltip the same way. The pictures are not kept, except small pictures of cells it could not read for sure, in `%APPDATA%\PoE2Filtre\debug\invscan` (the newest 60), for finding reading mistakes. The item images it compares against are downloaded once from GGG's image server (`web.poecdn.com`). Map loot and times stay on your PC.
- **Price check:** this is off by default. When you press the hotkey, the app copies that item's text with the game's copy command and sends a search to the official trade API.

Full policy: [poe2.mrwproject.com](https://poe2.mrwproject.com/privacy/).

## Code signing policy

The GitHub release exe is built from this repository by GitHub Actions ([release workflow](.github/workflows/release.yml)). No release binary is built or uploaded by hand, and every release is approved before it is published.

- Committers and reviewers: [kadircelebi](https://github.com/kadircelebi)
- Approvers: [kadircelebi](https://github.com/kadircelebi)

Pull requests from other contributors are reviewed before they are merged. Privacy: see [Privacy](#privacy) above and the [full privacy policy](https://poe2.mrwproject.com/privacy/).

## For developers

The code is here so you can see exactly what the app does. To build it yourself, download the repository (**Code → Download ZIP**) and double-click **`build.bat`**. It checks for [Go](https://go.dev/dl/) 1.25+ and [Node.js](https://nodejs.org/) 20+, installs the Wails CLI if needed and produces `bin\poe2filter.exe`. Windows Smart App Control blocks unsigned exes you build yourself; use the release exe if you'd rather keep it on.

```
wails3 build      # bin/poe2filter.exe
go test ./...     # Go tests
cd frontend && npm run check   # types, translations, encoding
```

To add a language to the app, copy `frontend/src/lib/locales/en.ts` and `internal/i18n/en.go` and translate them; the checks report missing keys. The game-language tables in `internal/overlay/data/locale/` are rebuilt with `python build/locale/build_locale.py <lang>`; copied items from each language are tested in `internal/overlay/testdata/locale/`.

## Thanks

MrW Overlay wouldn't be what it is without these players:

- [umtgvn](https://github.com/umtgvn): the idea behind the app.
- [erdem23052](https://github.com/erdem23052): tries every new feature in real maps.
- [Gabbany](https://github.com/Gabbany) ([Kick](https://kick.com/gabbany)): streamer, and a supporter from early on.
- [omrozkan](https://github.com/omrozkan): lends a hand wherever it's needed.

## License

MIT, see [LICENSE](LICENSE). Exceptions are listed in [NOTICE](NOTICE). The 26 alert sounds in `internal/gamesounds/files/` belong to Grinding Gear Games. The crafting data from poe2db.tw is under CC BY-NC-SA 3.0. NeverSink's filter is MIT licensed too, and the app downloads it at runtime. The game-language tables are built from [Exiled Exchange 2](https://github.com/Kvan7/Exiled-Exchange-2)'s data (MIT). The campaign notes are based on [Path of Levelling 2](https://github.com/Kami-Guru/path-of-levelling-2) (MIT).

MrW Overlay is built by a player, for players. It is not an official Grinding Gear Games product, and they don't back it. Path of Exile 2 and everything in it belong to them.
