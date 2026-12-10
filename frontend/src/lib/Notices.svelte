<script lang="ts">
  // The main panel's notices: pinned first, a red dot on the ones not read.
  // A notice's body comes from Go already split into paragraphs, list items
  // and bold spans; it is built here as text, never as HTML. Its link is
  // opened by Go from the cached file, the panel only names the notice.
  import { HomeService } from '../../bindings/poe2filter/internal/app'
  import { t } from './i18n.svelte'
  import { home, markRead } from './home.svelte'
  import NewDot from './NewDot.svelte'

  const view = $derived(home())
  const list = $derived(view.notices ?? [])
  let open = $state<string | null>(null)
  let linkError = $state('')

  function toggle(id: string) {
    open = open === id ? null : id
    if (open) markRead([id])
  }

  async function openLink(id: string) {
    linkError = ''
    try {
      await HomeService.OpenNoticeLink(id)
    } catch (e) {
      linkError = String(e)
    }
  }
</script>

{#if list.length}
  <section class="card notices">
    <div class="head">
      <h2>{t('home.notices')}{#if view.unread > 0}<NewDot label={t('home.unread', view.unread)} />{/if}</h2>
      {#if view.unread > 1}
        <button class="link" onclick={() => markRead(list.map((n) => n.id))}>{t('home.readAll')}</button>
      {/if}
    </div>
    <ul>
      {#each list as n (n.id)}
        <li class:open={open === n.id}>
          <button class="title" aria-expanded={open === n.id} onclick={() => toggle(n.id)}>
            {#if n.pinned}<span class="pin" title={t('home.pinned')}>{t('home.pinned')}</span>{/if}
            <span class="text">{n.title}</span>
            {#if !n.read}<NewDot label={t('home.unreadOne')} />{/if}
            {#if n.since}<span class="date num">{n.since}</span>{/if}
          </button>
          {#if open === n.id}
            <div class="body">
              {#each n.blocks ?? [] as b, i (i)}
                {#if b.kind === 'li'}
                  <p class="li">• {#each b.spans ?? [] as s, j (j)}{#if s.bold}<strong>{s.text}</strong>{:else}{s.text}{/if}{/each}</p>
                {:else}
                  <p>{#each b.spans ?? [] as s, j (j)}{#if s.bold}<strong>{s.text}</strong>{:else}{s.text}{/if}{/each}</p>
                {/if}
              {/each}
              {#if n.link}
                <button class="more" onclick={() => openLink(n.id)}>{t('home.openLink')}</button>
              {/if}
              {#if linkError}<p class="error">{linkError}</p>{/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  .card {
    background: var(--ui-tint, rgba(0, 0, 0, 0.22));
    border: 1px solid var(--line);
    border-radius: var(--radius-sm);
    padding: 12px 14px;
  }
  .head {
    display: flex;
    align-items: center;
    margin: -12px -14px 8px;
    padding: 0 14px 0 0;
    border-bottom: 1px solid var(--line);
    background: var(--ui-tint, rgba(255, 255, 255, 0.025));
  }
  h2 {
    flex: 1;
    margin: 0;
    padding: 7px 14px 6px;
    font-family: var(--serif);
    font-weight: 600;
    font-size: 11.5px;
    letter-spacing: 0.12em;
    color: var(--gold);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  .title {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    padding: 6px 0;
    border: 0;
    background: none;
    color: var(--text);
    text-align: left;
  }
  .title:hover .text {
    color: var(--gold-bright);
  }
  .text {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 500;
  }
  li.open .text {
    white-space: normal;
  }
  .pin {
    flex: none;
    padding: 0 5px;
    border: 1px solid var(--gold);
    border-radius: 3px;
    color: var(--gold);
    font-size: 10.5px;
  }
  .date {
    flex: none;
    color: var(--muted);
    font-size: 11px;
  }
  .body {
    padding: 0 0 8px;
    color: var(--text-2);
    font-size: 12.5px;
    user-select: text;
  }
  .body p {
    margin: 4px 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .body .li {
    padding-left: 10px;
  }
  .body strong {
    color: var(--text);
  }
  .link,
  .more {
    padding: 3px 8px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
    color: var(--text-2);
    font-size: 11.5px;
  }
  .more {
    margin-top: 4px;
  }
  .error {
    margin: 6px 0 0;
    color: var(--bad);
    font-size: 12px;
  }
</style>
