<script lang="ts">
  // The small red dot on a menu entry or a notice not opened yet.
  import { t } from './i18n.svelte'
  let { label = '' }: { label?: string } = $props()
</script>

<span class="new-dot" role="img" aria-label={label || t('home.newDot')} title={label || t('home.newDot')}></span>

<style>
  .new-dot {
    display: inline-block;
    flex: none;
    width: 7px;
    height: 7px;
    margin-left: 5px;
    border-radius: 50%;
    background: #e5484d;
    box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.35);
    vertical-align: middle;
  }
</style>
