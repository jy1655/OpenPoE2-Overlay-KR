// The main panel's notices and the "new" dots on menu entries, shared by
// the windows that show them. Go keeps the notices and what was read or
// opened (home_service.go); each window loads them once and follows the
// "home" event after that.
import { Events } from '@wailsio/runtime'
import { HomeService } from '../../bindings/poe2filter/internal/app'
import type { HomeView } from '../../bindings/poe2filter/internal/app/models'

let view = $state<HomeView>({ notices: [], unread: 0, newFeatures: [] })
let started = false

function start() {
  if (started) return
  started = true
  HomeService.GetHome()
    .then((v) => (view = v))
    .catch(() => (started = false))
  Events.On('home', (event) => (view = event.data as HomeView))
}

/** The notices and new features, loading them on first use. */
export function home(): HomeView {
  start()
  return view
}

/** Whether a feature still wears its "new" dot. */
export function isNew(id: string): boolean {
  start()
  return (view.newFeatures ?? []).includes(id)
}

/** Takes the "new" dot off a feature once it is opened. */
export function opened(id: string) {
  if (!isNew(id)) return
  view = { ...view, newFeatures: (view.newFeatures ?? []).filter((f) => f !== id) }
  HomeService.MarkFeatureOpened(id).catch(() => {})
}

/** Marks notices read. */
export function markRead(ids: string[]) {
  const unread = ids.filter((id) => view.notices?.some((n) => n.id === id && !n.read))
  if (!unread.length) return
  view = {
    ...view,
    notices: (view.notices ?? []).map((n) => (unread.includes(n.id) ? { ...n, read: true } : n)),
    unread: Math.max(0, view.unread - unread.length),
  }
  HomeService.MarkNoticesRead(unread).catch(() => {})
}

/** Fetches the notices now. */
export async function refreshNotices() {
  view = await HomeService.RefreshNotices()
}
