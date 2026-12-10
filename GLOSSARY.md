# Glossary

Domain terms for OpenPoE2 Overlay KR. Code, docs and reviews use these names. Architecture terms (module, interface, depth, seam, adapter, leverage, locality) follow the codebase-design vocabulary.

| Term | Meaning |
| --- | --- |
| **Edition** | The game edition the player uses: **Kakao** (Kakao Games, `poe.kakaogames.com`, `KakaoClient.txt`, `_KG.exe`) or **International** (`www.pathofexile.com`, Steam/standalone). Kakao is the primary target. Decides trade host, session, sales-history store, trade-site links and the language of trade data. |
| **Hotkey** | A global keyboard shortcut the app registers with Windows (overlay hotkeys such as price check `Alt+E`, plus chat commands and the panel key). Each hotkey has an id, a settings key, a default, the version it was added in and an action. |
| **Hotkey table** | The single list of overlay hotkeys from which defaults, the distinct-key check, migration of older settings files, Windows registration and the settings rows are derived. |
| **Box** | A small click-through window drawn over the game (stash value, ritual, campaign guide, loot, speedrun, trade whispers, cheat sheet, sale-cell highlight). It has a name, a view, a saved position, a drag grip and follows game focus. |
| **Screen read** | Capturing part of the game client, hiding our own Boxes during the capture, scaling geometry by client height, rate-limiting, and running a reader (inventory grid, stash, special tab, ritual, panel detector) on the picture. |
| **Price check** | Reading the hovered item (Ctrl+C copy, Korean translated to English) and searching the trade site for comparable listings. |
| **Mod impact** | How much one modifier moves the price: from local observations or a leave-one-out trade search. Labels 핵심 (≥1.35×) and 주목 (≥1.1×). |
| **Local observations** | Listings the app already fetched, stored only on this PC (no seller names), used for mod impact statistics. On by default. |
| **Public stash tracking** | Valuing items in the player's public stash tabs found through the trade site by account name (no price note needed). |
| **Data pack** | A signed zip of regenerated data tables (`data-YYYYMMDD` pre-release) that overrides embedded data without an app release. |
| **Patch check** | Detecting a new game patch and flagging data tables built before it. |
| **App update** | Replacing the app from a signed GitHub release (Ed25519, message bound to version and SHA-256). |
