<script lang="ts">
  import { onMount } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { MCPConfig } from '../../bindings/poe2filter/internal/app/models'
  import Toggle from './Toggle.svelte'
  import { t } from './i18n.svelte'

  let config = $state<MCPConfig>()
  let pending = $state(false)
  let feedback = $state('')
  let provider = $state('')
  const args = $derived(config?.args ?? [])
  const claude = $derived(JSON.stringify({ mcpServers: { "openpoe2-overlay-kr": { command: config?.command, args } } }, null, 2))
  const codex = $derived(`[mcp_servers.openpoe2-overlay-kr]\ncommand = ${JSON.stringify(config?.command)}\nargs = ${JSON.stringify(args)}`)
  let client = $state<'codex' | 'claude' | 'desktop'>('codex')
  const psArg = (s: string) => "'" + s.replaceAll("'", "''") + "'"
  const command = $derived("claude mcp add --scope user --transport stdio openpoe2-overlay-kr -- " +
    [config?.command ?? '', ...args].map(psArg).join(' '))
  const snippet = $derived(client === 'codex' ? codex : client === 'claude' ? command : claude)

  async function load() {
    try { config = await AppService.GetMCPConfig() }
    catch { feedback = 'mcp.failed' }
  }
  onMount(load)
  async function register(name: 'codex' | 'claude') {
    if (pending) return
    pending = true
    feedback = ''
    provider = name === 'codex' ? 'Codex' : 'Claude Code'
    try {
      const result = await AppService.RegisterAIClient(name)
      feedback = 'mcp.registration.' + result
      await load()
    } catch {
      feedback = 'mcp.failed'
    } finally {
      pending = false
    }
  }
  async function toggle(value: boolean) {
    pending = true
    feedback = ''
    try { await AppService.SetMCPEnabled(value) }
    catch { feedback = 'mcp.failed' }
    finally { await load(); pending = false }
  }
  async function copy(text: string) {
    try { await navigator.clipboard.writeText(text); feedback = 'mcp.copied' }
    catch { feedback = 'mcp.copyFailed' }
  }
</script>

<Toggle checked={config?.enabled ?? false} disabled={pending || !config} label={t('mcp.title')} hint={t('mcp.hint')} onchange={toggle} />
<p>{t('mcp.connectHelp')}</p>
<div class="clients">
  <button type="button" disabled={pending || !config} onclick={() => register('codex')}>{t('mcp.connect', 'Codex')}</button>
  <button type="button" disabled={pending || !config} onclick={() => register('claude')}>{t('mcp.connect', 'Claude Code')}</button>
</div>
{#if feedback}<p role="status">{t(feedback, provider)}</p>{/if}
{#if config?.enabled}
  <p role="status">{t(config.running ? 'mcp.ready' : 'mcp.stopped')}</p>
{/if}
{#if config}
  <details><summary>{t('mcp.manual')}</summary>
  <label>{t('mcp.client')}
    <select bind:value={client} onchange={() => feedback = ''}>
      <option value="codex">Codex CLI</option>
      <option value="claude">Claude Code</option>
      <option value="desktop">Claude Desktop</option>
    </select>
  </label>
  <label>{t('mcp.setup.' + client)}<textarea readonly value={snippet} rows={Math.max(2, snippet.split('\n').length)}></textarea></label>
  <button type="button" onclick={() => copy(snippet)}>{t('mcp.copy')}</button>
  </details>
  {#if config.enabled}<p>{t('mcp.test')}</p>{/if}
{/if}

<style>
  .clients { display: flex; flex-wrap: wrap; gap: .5rem }
  details { margin-top: .8rem }
  label { display: grid; gap: .4rem; margin-top: .8rem }
  textarea { font-family: monospace; resize: vertical; width: 100%; box-sizing: border-box }
</style>
