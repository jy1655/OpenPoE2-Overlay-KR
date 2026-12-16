<script lang="ts">
  // The speedrun box: over the game while a character's campaign runs, the
  // run's clock (without loading screens) and how it stands against the
  // best run; expanded, every act's split. It lets clicks through and is
  // only as tall as its lines; while being placed it takes the mouse.
  import { onMount } from 'svelte'
  import { Events } from '@wailsio/runtime'
  import { SpeedrunService } from '../bindings/poe2filter/internal/app'
  import type { SpeedrunView } from '../bindings/poe2filter/internal/app/models'
  import { boxDrag } from './lib/boxDrag'
  import { boxFit } from './lib/boxFit'
  import { t } from './lib/i18n.svelte'
  import { followAppLanguage } from './lib/windowLang'
  import { say } from './lib/campaign'
  import { liveClocks, runClock, runDelta, segments, splitMark } from './lib/speedrun'

  let view = $state<SpeedrunView | null>(null)
  let now = $state(Date.now())
  const placing = $derived(!!view?.placing)
  const run = $derived(view?.current ?? null)
  const best = $derived(view?.best ?? null)
  const clocks = $derived(run && view ? liveClocks(run, view.at, now) : null)
  const acts = $derived(run?.acts ?? [])
  const segs = $derived(segments(acts))
  // The act being played: the last one, while it has no split.
  const currentAct = $derived(acts.length && !(acts[acts.length - 1].split > 0) ? acts[acts.length - 1] : null)
  // Where the run stands against the best one: at its last split, or, past
  // the best run's split of the current act, the time it is behind there.
  const standing = $derived.by(() => {
    if (!run || !best?.pb || !clocks) return null
    const pb = best.splits ?? {}
    if (currentAct && pb[currentAct.act] !== undefined && clocks.loadless > pb[currentAct.act]!) {
      return clocks.loadless - pb[currentAct.act]!
    }
    for (let i = acts.length - 1; i >= 0; i--) {
      const a = acts[i]
      if (a.split > 0 && pb[a.act] !== undefined) return a.split - pb[a.act]!
    }
    return null
  })
  // The best run's acts the run has not reached yet, with their splits.
  const ahead = $derived.by(() => {
    if (!best?.pb || !best.splits) return []
    const seen = new Set(acts.map((a) => a.act))
    return Object.entries(best.splits)
      .filter(([act, split]) => !seen.has(act) && split !== undefined)
      .sort((x, y) => x[1]! - y[1]!)
  })

  function actLabel(key: string): string {
    const a = acts.find((x) => x.act === key)
    if (a) return say(a)
    const n = key.slice(1)
    return key.startsWith('P') ? `Interlude ${n}` : `Act ${n}`
  }

  onMount(() => {
    for (const el of [document.documentElement, document.body]) {
      el.style.setProperty('background', 'transparent', 'important')
      el.style.overflow = 'hidden'
      el.style.userSelect = 'none'
    }
    SpeedrunService.GetSpeedrunStatus().then((v) => (view = v)).catch(() => {})
    const off = Events.On('speedrun-status', (event) => (view = event.data as SpeedrunView))
    const offLang = followAppLanguage()
    const timer = setInterval(() => (now = Date.now()), 250)
    return () => {
      off()
      offLang()
      clearInterval(timer)
    }
  })

  // Clicks go through to the game except while placing.
  $effect(() => {
    for (const el of [document.documentElement, document.body]) el.style.pointerEvents = placing ? 'auto' : 'none'
  })
</script>

{#if placing}
  <div class="box placing" use:boxDrag={{ box: 'speedrun' }}>
    <div class="line"><span class="drag">⠿ {t('earnings.drag')}</span></div>
    <div class="buttons">
      <button title={t('tracker.placeSave')} onclick={() => SpeedrunService.FinishSpeedrunBoxPlace(true)}>✓ {t('earnings.save')}</button>
      <button title={t('tracker.placeCancel')} onclick={() => SpeedrunService.FinishSpeedrunBoxPlace(false)}>✕</button>
    </div>
  </div>
{:else if run && clocks}
  <div class="box" use:boxFit={'speedrun'}>
    <div class="who">
      <span class="char" lang="en">{run.new ? t('speedrun.newChar') : run.char}</span>
      <span class="meta">
        {#if run.level}<span>{t('speedrun.levelShort', run.level)}</span>{/if}
        {#if run.deaths}<span class="deaths">☠ {run.deaths}</span>{/if}
      </span>
    </div>
    <div class="clock-row">
      <span class="clock" class:done={run.done}>{runClock(clocks.loadless)}</span>
      {#if standing !== null}
        <span class="delta" class:ahead={standing <= 0} class:behind={standing > 0}>{runDelta(standing)}</span>
      {/if}
    </div>
    <div class="sub">
      <span>{currentAct ? say(currentAct) : run.done ? t('speedrun.finished') : ''}</span>
      <span class="real" title={t('speedrun.realHint')}>{t('speedrun.realShort')} {runClock(clocks.real)}</span>
    </div>
    {#if view?.expanded}
      <ul class="splits">
        {#each acts as a, i (a.act)}
          {@const mark = splitMark(a, segs[i], best)}
          {@const pb = best?.splits?.[a.act]}
          <li class:current={a === currentAct}>
            <span class="name">{say(a)}</span>
            {#if a.split > 0}
              <span class="d {mark}">{pb !== undefined ? runDelta(a.split - pb) : ''}</span>
              <span class="t">{runClock(a.split)}</span>
            {:else}
              <span class="d"></span>
              <span class="t live">{runClock(clocks.loadless)}</span>
            {/if}
          </li>
        {/each}
        {#each ahead as [act, split] (act)}
          <li class="todo">
            <span class="name">{actLabel(act)}</span>
            <span class="d"></span>
            <span class="t">{runClock(split ?? 0)}</span>
          </li>
        {/each}
      </ul>
      {#if best?.pb}
        <div class="foot">
          <span>{t('speedrun.pbShort')} {runClock(best.total)}</span>
          <span>{t('speedrun.sobShort')} {runClock(best.sumOfBest)}</span>
        </div>
      {/if}
    {/if}
  </div>
{/if}

<style>
  .box {
    box-sizing: border-box;
    width: 100vw;
    max-height: 360px;
    padding: 5px 10px 6px;
    border: 1px solid rgba(175, 145, 90, 0.5);
    border-radius: 5px;
    background: rgba(10, 8, 6, 0.62);
    color: #e8dcc0;
    font-size: 12.5px;
    line-height: 17px;
    text-shadow: 0 1px 2px #000, 0 0 3px #000;
    overflow: hidden;
    font-variant-numeric: tabular-nums;
  }
  .box.placing {
    height: 100vh;
    border: 1px dashed #f3d38a;
    background: rgba(10, 8, 6, 0.8);
    cursor: move;
  }
  .who,
  .clock-row,
  .sub,
  .foot {
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 8px;
  }
  .char {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: #cbbd9c;
  }
  .meta {
    display: flex;
    gap: 8px;
    flex: none;
    color: #a89a7c;
    font-size: 11.5px;
  }
  .deaths {
    color: #e0a090;
  }
  .clock {
    font-size: 24px;
    line-height: 28px;
    font-weight: 600;
    color: #f3d38a;
  }
  .clock.done {
    color: #b9e0a0;
  }
  .delta {
    font-size: 14px;
    font-weight: 600;
  }
  .ahead,
  .d.ahead {
    color: #8fd18a;
  }
  .behind,
  .d.behind {
    color: #e88a7a;
  }
  .d.gold {
    color: #ffd75e;
  }
  .sub {
    color: #a89a7c;
    font-size: 11.5px;
  }
  .splits {
    margin: 4px 0 0;
    padding: 4px 0 0;
    list-style: none;
    border-top: 1px solid rgba(175, 145, 90, 0.35);
  }
  .splits li {
    display: grid;
    grid-template-columns: 1fr auto 62px;
    gap: 6px;
  }
  .splits .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .splits .t {
    text-align: right;
  }
  .splits li.current .name,
  .splits .t.live {
    color: #f3d38a;
  }
  .splits li.todo {
    color: #8a7e66;
  }
  .foot {
    margin-top: 3px;
    padding-top: 3px;
    border-top: 1px solid rgba(175, 145, 90, 0.25);
    color: #a89a7c;
    font-size: 11px;
  }
  .drag {
    color: #cbbd9c;
  }
  .buttons {
    display: flex;
    gap: 6px;
    margin-top: 2px;
  }
  .buttons button {
    border: 1px solid rgba(175, 145, 90, 0.7);
    border-radius: 3px;
    background: #2a2217;
    color: #f3d38a;
    font-size: 11.5px;
    padding: 0 7px;
    line-height: 17px;
    cursor: pointer;
  }
</style>
