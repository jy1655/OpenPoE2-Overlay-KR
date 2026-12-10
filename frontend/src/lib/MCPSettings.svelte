<script lang="ts">
  import { onMount } from 'svelte'
  import { AppService } from '../../bindings/poe2filter/internal/app'
  import type { MCPConfig } from '../../bindings/poe2filter/internal/app/models'
  import Toggle from './Toggle.svelte'
  import { t } from './i18n.svelte'

  let config = $state<MCPConfig>()
  let pending = $state(false)
  let feedback = $state('')
  const args = $derived(config?.args ?? [])
  const claude = $derived(JSON.stringify({ mcpServers: { "openpoe2-overlay-kr": { command: config?.command, args } } }, null, 2))
  const codex = $derived(`[mcp_servers.openpoe2-overlay-kr]\ncommand = ${JSON.stringify(config?.command)}\nargs = ${JSON.stringify(args)}`)

  async function load() {
    try { config = await AppService.GetMCPConfig() }
    catch { feedback = 'mcp.failed' }
  }
  onMount(load)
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
{#if config?.enabled}
  {#if !config.running}<p role="status">{t('mcp.stopped')}</p>{/if}
  {#each [[t('mcp.claude'), claude], [t('mcp.codex'), codex]] as [label, snippet]}
    <label>{label}<textarea readonly value={snippet} rows={snippet.split('\n').length}></textarea></label>
    <button type="button" onclick={() => copy(snippet)}>{t('mcp.copy')}</button>
  {/each}
{/if}
{#if feedback}<p role="status">{t(feedback)}</p>{/if}

<style>
  label { display: grid; gap: .4rem; margin-top: .8rem }
  textarea { font-family: monospace; resize: vertical; width: 100%; box-sizing: border-box }
</style>
