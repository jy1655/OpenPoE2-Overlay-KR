<script lang="ts">
  // A question laid over the window, in the app's own look (the browser's
  // confirm box follows no theme). The safe answer has the focus; Escape
  // and a click beside the box decline.
  let {
    title = '',
    message,
    confirmLabel,
    cancelLabel,
    warn = false,
    onconfirm,
    oncancel,
  }: {
    title?: string
    message: string
    confirmLabel: string
    cancelLabel: string
    warn?: boolean
    onconfirm: () => void
    oncancel: () => void
  } = $props()

  let box = $state<HTMLDivElement>()
  let cancelButton = $state<HTMLButtonElement>()

  $effect(() => {
    cancelButton?.focus()
  })

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      oncancel()
      return
    }
    if (e.key !== 'Tab' || !box) return
    // The focus stays between the box's buttons.
    const buttons = [...box.querySelectorAll('button')]
    const at = buttons.indexOf(document.activeElement as HTMLButtonElement)
    e.preventDefault()
    buttons[(at + (e.shiftKey ? buttons.length - 1 : 1)) % buttons.length]?.focus()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions, a11y_click_events_have_key_events -->
<div class="veil" onkeydown={key} onclick={(e) => e.target === e.currentTarget && oncancel()}>
  <div class="box" class:warn role="alertdialog" aria-modal="true" aria-labelledby={title ? 'confirm-title' : 'confirm-text'} aria-describedby={title ? 'confirm-text' : undefined} bind:this={box}>
    {#if title}<h2 id="confirm-title">{title}</h2>{/if}
    <div id="confirm-text" class="text">
      {#each message.split(/\n{2,}/) as part, i (i)}
        <p>{part}</p>
      {/each}
    </div>
    <div class="answers">
      <button type="button" class="cancel" bind:this={cancelButton} onclick={oncancel}>{cancelLabel}</button>
      <button type="button" class="confirm" onclick={onconfirm}>{confirmLabel}</button>
    </div>
  </div>
</div>

<style>
  .veil {
    position: fixed;
    inset: 0;
    z-index: 1000;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 24px;
    background: color-mix(in srgb, var(--bg) 72%, transparent);
  }
  .box {
    width: min(520px, 100%);
    max-height: 100%;
    overflow: auto;
    padding: 18px 20px 16px;
    background: var(--surface);
    border: 1px solid var(--line-strong);
    border-radius: var(--radius);
    box-shadow: 0 12px 40px color-mix(in srgb, #000 55%, transparent);
  }
  .box.warn {
    border-color: var(--warn);
  }
  h2 {
    margin: 0 0 10px;
    font-family: var(--serif);
    font-size: 14px;
    font-weight: 600;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--gold);
  }
  .box.warn h2 {
    color: var(--warn);
  }
  .text p:last-child {
    margin-bottom: 0;
  }
  .text p {
    margin: 0 0 10px;
    font-size: 13.5px;
    line-height: 1.5;
    color: var(--text);
  }
  .answers {
    display: flex;
    justify-content: flex-end;
    gap: 10px;
    margin-top: 16px;
  }
  button {
    min-width: 110px;
    padding: 8px 14px;
    border: 1px solid var(--line-strong);
    border-radius: var(--radius-sm);
    font-size: 13px;
    transition: filter 0.12s;
  }
  button:hover {
    filter: brightness(1.25);
  }
  .cancel {
    background: linear-gradient(180deg, var(--surface-3), var(--surface-2));
    color: var(--gold-bright);
    font-weight: 600;
  }
  .confirm {
    background: var(--sunk);
    color: var(--text);
  }
</style>
