<script module lang="ts">
  // Keep the comparison shelf when the settings window switches tabs.
  let shelf: GemRef[] = []
</script>

<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { Service as Guides } from '../../bindings/poe2filter/internal/guides'
  import type { PatchDoc, PatchEntry, PatchIndex, PatchLine, GemRef } from '../../bindings/poe2filter/internal/guides/models'
  import { t, locale } from './i18n.svelte'
  import { Call } from '@wailsio/runtime'
  import PatchImage from './PatchImage.svelte'
  import { reorder } from './patchCards'
  import { relative } from './format'

  // The tags the Go side gives each line (see internal/guides/classify.go).
  const TAGS = ['buff', 'nerf', 'change', 'new'] as const
  type Tag = (typeof TAGS)[number]

  let index = $state<PatchIndex | null>(null)
  let loadingIndex = $state(false)
  let indexError = $state('')
  let selected = $state('')
  let lang = $state<'ko' | 'en'>('ko')
  let doc = $state<PatchDoc | null>(null)
  let loadingDoc = $state(false)
  let docError = $state('')
  let query = $state('')
  let tags = $state<Tag[]>([])
  let openRef = $state('') // "<line>:<gem>" whose card is open
  let pinned = $state<GemRef[]>(shelf)
  onDestroy(()=>{shelf=[...pinned]})
  let dragging = $state('')
  let asking = $state('')
  let question = $state('')
  let sending = $state(false)
  let feedback = $state('')
  const kind = (r:GemRef) => t(r.kind==='item' || r.kind==='passive' ? 'pn.ref.'+r.kind : r.support ? 'pn.gem.support' : 'pn.gem.skill')
  function move(from:number,to:number) {
    pinned=reorder(pinned,from,to)
  }
  async function send(copy:boolean) {
    sending=true
    try {
      const result=await Call.ByName('poe2filter/internal/app.AppService.SendAIQuestion',{
        PatchLine:asking, Question:question,
        PinnedCards:pinned.map(r=>kind(r)+' · '+r.nameKo+' ('+r.nameEn+')'),
      },copy)
      feedback=t(result==='copied'?'ai.copied':'ai.opened')
    } catch {feedback=t('ai.failed')} finally {sending=false}
  }
  let now = $state(Date.now())

  const entries = $derived(index?.entries ?? [])
  const entry = $derived(entries.find((e) => e.key === selected) ?? null)
  // Full release: 2026-12-12 04:00 KST. Until a 1.x note is listed, say so.
  const waitingFull = $derived(index !== null && !entries.some((e) => /^1\./.test(e.version)))

  async function loadIndex(force = false) {
    loadingIndex = true
    indexError = ''
    try {
      index = await Guides.PatchNoteIndex(force)
      now = Date.now()
      if (!entries.some((e) => e.key === selected) && entries.length) select(entries[0])
      else if (force && selected) await loadDoc(true)
    } catch (err) {
      indexError = String(err)
    } finally {
      loadingIndex = false
    }
  }

  function select(e: PatchEntry) {
    selected = e.key
    // Korean first; English when Kakao has no copy of this release.
    if (lang === 'ko' && !e.ko) lang = 'en'
    else if (lang === 'en' && !e.en) lang = 'ko'
    openRef = ''
    void loadDoc(false)
  }

  let docSeq = 0
  async function loadDoc(force: boolean) {
    if (!selected) return
    const seq = ++docSeq
    loadingDoc = true
    docError = ''
    try {
      const d = await Guides.PatchNote(selected, lang, force)
      if (seq === docSeq) doc = d
    } catch (err) {
      if (seq === docSeq) { doc = null; docError = String(err) }
    } finally {
      if (seq === docSeq) loadingDoc = false
    }
  }

  function setLang(l: 'ko' | 'en') {
    if (l === lang) return
    lang = l
    openRef = ''
    void loadDoc(false)
  }

  function toggleTag(tag: Tag) {
    tags = tags.includes(tag) ? tags.filter((x) => x !== tag) : [...tags, tag]
  }

  const lines = $derived(doc?.lines ?? [])
  const counts = $derived.by(() => {
    const c: Record<string, number> = { buff: 0, nerf: 0, change: 0, new: 0 }
    for (const l of lines) for (const tag of l.tags ?? []) c[tag] = (c[tag] ?? 0) + 1
    return c
  })

  // The lines that pass the search and the chips, each with the heading of
  // its section in front so a result keeps its context.
  const visible = $derived.by((): PatchLine[] => {
    const q = query.trim().toLowerCase()
    if (!q && !tags.length) return lines
    const out: PatchLine[] = []
    let lastHeading: PatchLine | null = null
    let shownHeading: PatchLine | null = null
    for (const l of lines) {
      if (l.kind === 'heading') {
        lastHeading = l
        if (q && !tags.length && l.text.toLowerCase().includes(q)) { out.push(l); shownHeading = l }
        continue
      }
      const textHit = !q || l.text.toLowerCase().includes(q) || (l.refs ?? []).some((r) => r.nameKo.toLowerCase().includes(q) || r.nameEn.toLowerCase().includes(q))
      const tagHit = !tags.length || (l.tags ?? []).some((x) => tags.includes(x as Tag))
      if (!textHit || !tagHit) continue
      if (lastHeading && shownHeading !== lastHeading) { out.push(lastHeading); shownHeading = lastHeading }
      out.push(l)
    }
    return out
  })

  function parts(text: string): { s: string; hit: boolean }[] {
    const q = query.trim()
    if (!q) return [{ s: text, hit: false }]
    const out: { s: string; hit: boolean }[] = []
    const lower = text.toLowerCase(), ql = q.toLowerCase()
    let from = 0
    for (let i = lower.indexOf(ql); i >= 0; i = lower.indexOf(ql, i + ql.length)) {
      if (i > from) out.push({ s: text.slice(from, i), hit: false })
      out.push({ s: text.slice(i, i + ql.length), hit: true })
      from = i + ql.length
    }
    if (from < text.length) out.push({ s: text.slice(from), hit: false })
    return out
  }

  function entryTitle(e: PatchEntry): string {
    return (lang === 'en' ? e.en?.title ?? e.ko?.title : e.ko?.title ?? e.en?.title) ?? e.key
  }
  function entryDate(e: PatchEntry): string {
    return e.date ? new Date(e.date).toLocaleDateString(locale(), { year: 'numeric', month: 'short', day: 'numeric' }) : ''
  }
  function dbLink(r: GemRef): string {
    return 'https://poe2db.tw/' + (lang === 'ko' ? 'kr/' : 'us/') + encodeURIComponent(r.nameEn.replace(/ /g, '_'))
  }
  function open(url: string | undefined) {
    if (url) Guides.OpenLink(url).catch(() => {})
  }

  onMount(() => {
    void loadIndex(false)
    const timer = setInterval(() => (now = Date.now()), 60_000)
    return () => clearInterval(timer)
  })
</script>

<div class="pn">
  <aside class="versions">
    <div class="v-head">
      <span>{t('pn.versions')}</span>
      <button class="ghost" disabled={loadingIndex} onclick={() => loadIndex(true)} title={t('pn.refreshHint')}>{loadingIndex ? t('pn.loading') : t('pn.refresh')}</button>
    </div>
    {#if waitingFull}<p class="note">{t('pn.waitingFull')}</p>{/if}
    <ul>
      {#each entries as e (e.key)}
        <li>
          <button class:on={e.key === selected} onclick={() => select(e)}>
            <span class="v-title">{entryTitle(e)}</span>
            <span class="v-meta">
              <span class="kind {e.kind}">{t('pn.kind.' + e.kind)}</span>
              <span>{entryDate(e)}</span>
              {#if !e.ko}<span class="only">EN</span>{:else if !e.en}<span class="only">KO</span>{/if}
            </span>
          </button>
        </li>
      {/each}
    </ul>
    {#if index && !entries.length && !loadingIndex}<p class="note">{t('pn.empty')}</p>{/if}
    {#if index?.fetchedAt}<p class="note">{t('pn.fetched', relative(index.fetchedAt, now))}</p>{/if}
    {#if index?.errors?.length}<p class="note warn">{t('pn.errors', index.errors.join(' · '))}</p>{/if}
    {#if indexError}<p class="note warn">{t('pn.failed', indexError)}</p>{/if}
  </aside>

  <section class="doc">
    <div class="toolbar">
      <input type="search" bind:value={query} placeholder={t('pn.search')} aria-label={t('pn.search')} />
      <div class="chips" role="group" aria-label={t('pn.filter')}>
        <button class:on={!tags.length} onclick={() => (tags = [])}>{t('pn.all')}</button>
        {#each TAGS as tag}
          <button class="tag-{tag}" class:on={tags.includes(tag)} aria-pressed={tags.includes(tag)} onclick={() => toggleTag(tag)}>
            {t('pn.tag.' + tag)} <span class="num">{counts[tag] ?? 0}</span>
          </button>
        {/each}
      </div>
      <div class="langs" role="group" aria-label={t('pn.language')}>
        <button class:on={lang === 'ko'} disabled={!entry?.ko} onclick={() => setLang('ko')}>{t('pn.lang.ko')}</button>
        <button class:on={lang === 'en'} disabled={!entry?.en} onclick={() => setLang('en')}>{t('pn.lang.en')}</button>
      </div>
    </div>

    {#if doc}
      <div class="doc-head">
        <h3>{doc.title}</h3>
        <button class="link" onclick={() => open(doc?.url)}>{t('pn.open')} ↗</button>
      </div>
      <p class="note">{t('pn.heuristic')} {query || tags.length ? t('pn.shown', visible.filter((l) => l.kind !== 'heading').length) : ''}</p>
    {/if}
    {#if loadingDoc}<p class="note">{t('pn.loading')}</p>{/if}
    {#if docError}<p class="note warn">{t('pn.failed', docError)}</p>{/if}

    {#if pinned.length}
    <section class="pins" aria-label={t('pn.pins')}>
      {#each pinned as r,i (r.nameEn)}
      <article draggable="true" ondragstart={()=>dragging=r.nameEn} ondragend={()=>dragging=''} ondragover={e=>e.preventDefault()} ondrop={e=>{e.preventDefault();move(pinned.findIndex(p=>p.nameEn===dragging),i)}}>
        <strong>{lang==='ko'?r.nameKo:r.nameEn}</strong> · {kind(r)}
        <button class="link" onclick={()=>open(dbLink(r))}>{t('pn.gem.db')} ↗</button>
        <button aria-label={t('pn.previous')} disabled={!i} onclick={()=>move(i,i-1)}>←</button>
        <button aria-label={t('pn.next')} disabled={i===pinned.length-1} onclick={()=>move(i,i+1)}>→</button>
        <button aria-label={t('pn.unpin')} onclick={()=>pinned=pinned.filter(x=>x.nameEn!==r.nameEn)}>×</button>
      </article>
      {/each}
    </section>
    {/if}
    {#if asking}
    <form onsubmit={e=>{e.preventDefault();void send(false)}}>
      <blockquote>{asking}</blockquote>
      <input bind:value={question} aria-label={t('ai.ask')} placeholder={t('pn.question')}/>
      <button disabled={sending}>{t('ai.send')}</button>
      <button type="button" disabled={sending} onclick={()=>send(true)}>{t('ai.copy')}</button>
      <button type="button" disabled={sending} onclick={()=>asking=''}>{t('publicStash.cancel')}</button>
      <span role="status">{feedback}</span>
    </form>
    {/if}
    <div class="lines">
      {#each visible as l, i (i)}
        {#if l.kind === 'heading'}
          <div class="h h{Math.min(l.level, 4)}">{#each parts(l.text) as p}{#if p.hit}<mark>{p.s}</mark>{:else}{p.s}{/if}{/each}</div>
        {:else if l.kind === 'image' && l.imageUrl}
          {#key l.imageUrl}<PatchImage url={l.imageUrl} caption={l.text} />{/key}
        {:else}
          <div class="line" class:item={l.kind === 'item'} style:padding-left="{l.kind === 'item' ? 6 + (l.level - 1) * 16 : 0}px">
            <span class="text">{#each parts(l.text) as p}{#if p.hit}<mark>{p.s}</mark>{:else}{p.s}{/if}{/each}</span>
            {#each l.tags ?? [] as tag}<span class="badge tag-{tag}">{t('pn.tag.' + tag)}</span>{/each}
            {#each l.refs ?? [] as r}
              <span class="ref">
                <button class="gem" class:support={r.support} aria-expanded={openRef === i + ':' + r.nameEn} onclick={() => (openRef = openRef === i + ':' + r.nameEn ? '' : i + ':' + r.nameEn)}>{lang === 'ko' ? r.nameKo : r.nameEn}</button>
                {#if openRef === i + ':' + r.nameEn}
                  <span class="card" role="dialog">
                    <strong>{r.nameKo}</strong>
                    <span class="en">{r.nameEn}</span>
                    <span class="kind-line">{kind(r)}</span>
                    <button disabled={pinned.some(p=>p.nameEn===r.nameEn)} onclick={()=>{pinned=[...pinned,r];openRef=''}}>{t('pn.pin')}</button>
                    <button class="link" onclick={() => open(dbLink(r))}>{t('pn.gem.db')} ↗</button>
                  </span>
                {/if}
              </span>
            {/each}
            <button class="link" disabled={sending} onclick={()=>{asking=l.text;question='';feedback=''}}>{t('ai.ask')}</button>
          </div>
        {/if}
      {/each}
      {#if doc && !visible.length && !loadingDoc}<p class="note">{t('pn.noMatch')}</p>{/if}
    </div>
  </section>
</div>

<style>
  /* Fills the page; the version list and the lines scroll on their own. */
  .pn { display: grid; grid-template-columns: 230px minmax(0, 1fr); gap: 12px; flex: 1 1 0; min-height: 360px; }
  .versions { display: flex; flex-direction: column; min-height: 0; border: 1px solid var(--line); background: var(--ui-tint, rgba(0, 0, 0, 0.22)); }
  .v-head { display: flex; align-items: center; justify-content: space-between; padding: 7px 10px; border-bottom: 1px solid var(--line); color: var(--gold); font-family: var(--serif); font-size: 11.5px; letter-spacing: 0.08em; }
  .versions ul { list-style: none; margin: 0; padding: 0; overflow-y: auto; flex: 1; min-height: 120px; }
  .versions li button { display: flex; flex-direction: column; gap: 2px; width: 100%; padding: 7px 10px; border: 0; border-bottom: 1px solid var(--line); background: none; text-align: left; color: var(--text-2); }
  .versions li button:hover { background: var(--surface-2); color: var(--text); }
  .versions li button.on { background: var(--surface-3); color: var(--gold-bright); box-shadow: inset 2px 0 0 var(--gold); }
  .v-title { font-size: 12px; line-height: 1.3; }
  .v-meta { display: flex; gap: 6px; font-size: 10.5px; color: var(--muted); }
  .kind { padding: 0 4px; border: 1px solid var(--line-strong); border-radius: var(--radius-sm); }
  .kind.patch { color: var(--gold); border-color: var(--gold-dim); }
  .only { color: var(--warn); }
  .note { margin: 6px 10px; font-size: 11.5px; color: var(--muted); }
  .doc .note { margin: 4px 0; }
  .note.warn { color: var(--warn); }

  .doc { display: flex; flex-direction: column; min-height: 0; min-width: 0; }
  .toolbar { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
  .toolbar input { flex: 1 1 180px; padding: 6px 9px; background: var(--sunk); border: 1px solid var(--line); border-radius: var(--radius-sm); user-select: text; }
  .toolbar input:focus { outline: none; border-color: var(--gold-dim); }
  .chips, .langs { display: flex; gap: 4px; }
  .chips button, .langs button { padding: 4px 9px; border: 1px solid var(--line); border-radius: var(--radius-sm); background: var(--sunk); color: var(--text-2); font-size: 12px; }
  .chips button:hover:not(:disabled), .langs button:hover:not(:disabled) { border-color: var(--line-strong); color: var(--text); }
  .chips button.on, .langs button.on { border-color: var(--gold-dim); color: var(--gold-bright); background: var(--surface-2); }
  .langs button:disabled { opacity: 0.4; cursor: default; }
  .chips .num { color: var(--muted); font-size: 11px; }
  .chips .tag-buff.on { border-color: var(--ok); }
  .chips .tag-nerf.on { border-color: var(--bad); }
  .chips .tag-new.on { border-color: var(--exceptional); }

  .doc-head { display: flex; align-items: baseline; justify-content: space-between; gap: 10px; margin-top: 10px; }
  .doc-head h3 { margin: 0; font-size: 14px; color: var(--gold-bright); }
  button.ghost { padding: 3px 8px; border: 1px solid var(--line-strong); border-radius: var(--radius-sm); background: var(--surface-2); color: var(--text-2); font-size: 11px; }
  button.ghost:hover:not(:disabled) { color: var(--gold-bright); border-color: var(--gold-dim); }
  button.ghost:disabled { opacity: 0.6; cursor: default; }
  button.link { padding: 0; border: 0; background: none; color: var(--gold); font-size: 11.5px; white-space: nowrap; }
  button.link:hover { color: var(--gold-bright); text-decoration: underline; }

  .pins { display:flex;flex-wrap:wrap;gap:6px;max-height:30%;overflow:auto;margin-top:6px }
  .pins article, form { padding:6px;border:1px solid var(--line);background:var(--surface) }
  .pins article {cursor:grab;font-size:12px}
  form blockquote {margin:0 0 5px;max-height:5em;overflow:auto}
  .line > .link {margin-left:8px}
  .lines { flex: 1; min-height: 0; overflow-y: auto; margin-top: 6px; padding-right: 4px; user-select: text; }
  .h { margin: 14px 0 4px; color: var(--gold); font-weight: 600; }
  .h1 { font-size: 15px; color: var(--gold-bright); }
  .h2 { font-size: 13.5px; padding-bottom: 3px; border-bottom: 1px solid var(--line); }
  .h3, .h4 { font-size: 12.5px; }
  .line { position: relative; padding: 3px 0; line-height: 1.5; color: var(--text); }
  .line.item .text::before { content: '•'; margin-right: 6px; color: var(--gold-dim); }
  mark { background: rgba(226, 212, 174, 0.28); color: var(--gold-bright); }
  .badge { display: inline-block; margin-left: 6px; padding: 0 5px; border: 1px solid; border-radius: var(--radius-sm); font-size: 10.5px; line-height: 1.5; vertical-align: 1px; }
  .badge.tag-buff { color: var(--ok); border-color: var(--ok); }
  .badge.tag-nerf { color: var(--bad); border-color: var(--bad); }
  .badge.tag-change { color: var(--warn); border-color: var(--gold-dim); }
  .badge.tag-new { color: var(--exceptional); border-color: var(--exceptional); }
  .ref { position: relative; display: inline-block; margin-left: 6px; }
  .gem { padding: 0 6px; border: 1px solid var(--line-strong); border-radius: 8px; background: var(--surface-2); color: #8fc3d6; font-size: 11px; }
  .gem.support { color: #b9a6e0; }
  .gem:hover { border-color: var(--gold-dim); }
  .card { position: absolute; z-index: 5; top: 100%; left: 0; display: flex; flex-direction: column; gap: 3px; min-width: 190px; margin-top: 4px; padding: 8px 10px; border: 1px solid var(--line-strong); background: var(--surface); box-shadow: 0 6px 18px rgba(0, 0, 0, 0.6); }
  .card strong { color: var(--gold-bright); }
  .card .en, .card .kind-line { color: var(--muted); font-size: 11.5px; }
</style>
