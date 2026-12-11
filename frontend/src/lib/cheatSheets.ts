// The app's own cheat sheets, drawn from its data: its shortcuts, the
// campaign's permanent rewards and the waystone modifiers the regex page
// marks as dangerous. No images: only the app's data and the game's text.
import type { Guide } from '../../bindings/poe2filter/internal/campaign/models'
import type { Settings } from '../../bindings/poe2filter/internal/overlay/models'
import { catalog, dangerIds } from './regex/catalog'

export const builtinSheets = ['builtin:keys', 'builtin:rewards', 'builtin:waystone'] as const

export type SheetLine = { label: string; value?: string; head?: boolean }

// The shortcuts the settings hold, by the locale key of what each does.
const keyFields: [keyof Settings, string][] = [
  ['hotkey', 'hk.check'], ['info_hotkey', 'ii.key'], ['market_hotkey', 'hk.market'], ['craft_hotkey', 'hk.craftKey'],
  ['hide_hotkey', 'hk.hide'], ['db_hotkey', 'links.dbAction'], ['links_hotkey', 'links.title'], ['ai_hotkey', 'ai.ask'],
  ['seller_hotkey', 'hk.seller'], ['guide_hotkey', 'hk.guide'], ['sheet_hotkey', 'sheet.key'], ['expedition_hotkey', 'hk.read'],
  ['tracker_hotkey', 'hk.trackerKey'], ['stash_hotkey', 'stash.title'], ['inventory_scan_hotkey', 'invscan.hotkey'],
  ['speedrun_hotkey', 'hk.speedrunKey'], ['panel_hotkey', 'chat.panel'], ['screenshot_hotkey', 'fb.shotKey'],
]

/** The app's shortcuts that have a key, then the chat commands. */
export function keyLines(s: Settings, t: (key: string) => string): SheetLine[] {
  const out: SheetLine[] = []
  for (const [field, label] of keyFields) {
    const key = s[field]
    if (typeof key === 'string' && key) out.push({ label: t(label), value: key })
  }
  const commands = (s.chat_commands ?? []).filter((c) => c.hotkey && c.text)
  if (commands.length) {
    out.push({ label: t('sheet.commands'), head: true })
    for (const c of commands) out.push({ label: c.text, value: c.hotkey })
  }
  return out
}

/** The campaign's permanent rewards ("must" notes), by act. */
export function rewardLines(g: Guide, say: (n: { en: string; tr: string; ko?: string }) => string, area: (a: { name: string; ko?: string }) => string): SheetLine[] {
  const out: SheetLine[] = []
  for (const act of g.acts ?? []) {
    const lines: SheetLine[] = []
    for (const a of act.areas ?? []) {
      if (a.id.includes('_town')) continue
      for (const n of a.notes ?? []) if (n.kind === 'must') lines.push({ label: say(n), value: area(a) })
    }
    if (lines.length) out.push({ label: say({ en: act.en, tr: act.tr, ko: act.ko }), head: true }, ...lines)
  }
  return out
}

/** The waystone modifiers marked dangerous on the regex page. */
export function waystoneLines(korean: boolean): SheetLine[] {
  const ids = new Set(dangerIds())
  return catalog.filter((r) => r.category === 'waystone' && ids.has(r.id)).map((r) => ({ label: korean ? r.ko : r.en }))
}
