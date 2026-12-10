<script lang="ts">
  import { onMount } from 'svelte'
  import { Events, Window } from '@wailsio/runtime'
  import { QuickLinkService } from '../../bindings/poe2filter/internal/app'
  import type { QuickLink } from '../../bindings/poe2filter/internal/overlay/models'
  import { t } from './i18n.svelte'
  import { followAppLanguage } from './windowLang'

  let { editable = false, floating = false } = $props<{editable?: boolean, floating?: boolean}>()
  let links = $state<QuickLink[]>([])
  let custom = $derived(links.filter(link => link.id.startsWith('custom-')))
  let label = $state('')
  let url = $state('')
  let message = $state('')
  let saving = $state(false)
  let loaded = $state(false)

  async function refresh() {
    links = (await QuickLinkService.QuickLinks()) ?? []
    loaded = true
  }

  onMount(() => {
    const stop = Events.On('quick-links-changed', refresh)
    const stopLang = floating ? followAppLanguage() : undefined
    void refresh()
    return () => { stop(); stopLang?.() }
  })

  async function open(id: string) {
    try {
      message = ''
      await QuickLinkService.OpenQuickLink(id)
      if (floating) await Window.Hide()
    } catch { message = 'links.failed' }
  }

  async function save(next: QuickLink[]) {
    saving = true
    try {
      await QuickLinkService.SaveCustomLinks(next)
      await refresh()
      message = ''
      return true
    } catch { message = 'links.saveFailed'; return false }
    finally { saving = false }
  }

  async function add(event: SubmitEvent) {
    event.preventDefault()
    const address = url.trim()
    let parsed: URL
    try { parsed = new URL(address) }
    catch { message = 'links.invalid'; return }
    if (!label.trim() || parsed.protocol !== 'https:' || parsed.username || parsed.password || !/^https:\/\//i.test(address) || /[\\\s]/.test(address)) {
      message = 'links.invalid'
      return
    }
    if (await save([...custom, { id: 'custom-' + crypto.randomUUID(), label: label.trim(), url: address }])) {
      label = ''
      url = ''
    }
  }

  function move(index: number, by: number) {
    const next = [...custom]
    next.splice(index + by, 0, next.splice(index, 1)[0])
    void save(next)
  }
</script>

<svelte:window onkeydown={(event) => { if (floating && event.key === 'Escape') void Window.Hide() }} />
<div class:floating>
  <header><h2>{t('links.title')}</h2>
    {#if floating}<button aria-label={t('window.close')} onclick={() => Window.Hide()}>×</button>{/if}
  </header>
  <div class="link-list">
    {#each links as link (link.id)}
      <button title={link.url || link.label} onclick={() => open(link.id)}>{link.label}</button>
    {/each}
  </div>
  {#if editable}
    <details>
      <summary>{t('links.custom')}</summary>
      {#each custom as link, i (link.id)}
        <div class="entry"><span>{link.label}</span>
          <button aria-label={t('links.up')} disabled={saving || i === 0} onclick={() => move(i, -1)}>↑</button>
          <button aria-label={t('links.down')} disabled={saving || i === custom.length - 1} onclick={() => move(i, 1)}>↓</button>
          <button aria-label={t('links.remove')} disabled={saving} onclick={() => save(custom.filter(it => it.id !== link.id))}>×</button>
        </div>
      {/each}
      <form onsubmit={add}>
        <input required aria-label={t('links.label')} placeholder={t('links.label')} bind:value={label} />
        <input required type="url" aria-label={t('links.url')} placeholder={t('links.url')} bind:value={url} />
        <button disabled={!loaded || saving}>{t('links.add')}</button>
      </form>
    </details>
  {/if}
  {#if message}<p role="alert">{t(message)}</p>{/if}
</div>

<style>
  .floating { padding: 12px; height: 100vh; box-sizing: border-box; overflow-y: auto; background: var(--ui-surface, #191b19); color: var(--ui-text, #eee); }
  header, .entry { display: flex; align-items: center; gap: .35rem; }
  header { justify-content: space-between; }
  h2 { margin: 0 0 .45rem; font-size: 1rem; }
  .link-list, form { display: flex; flex-wrap: wrap; gap: .35rem; }
  .floating .link-list { display: grid; }
  .floating .link-list button { text-align: left; }
  button, input { font: inherit; }
  .entry span { flex: 1; overflow-wrap: anywhere; }
  details, form, .entry { margin-top: .5rem; }
  summary { cursor: pointer; }
  input { min-width: 0; width: 100%; }
</style>
