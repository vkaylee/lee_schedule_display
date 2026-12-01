<script>
  import Icon from '../Icon.svelte';
  import { translate } from '../i18n.js';

  let { block, config, language = 'vi' } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
</script>

<div class="branding-copy">
  {#if hasPart('eyebrow')}
    <span class="widget-eyebrow">{t('ĐƠN VỊ', 'ORGANIZATION')}</span>
  {/if}
  <strong class="branding-name" title={config.organization || 'Schedule Display'}>{config.organization || 'Schedule Display'}</strong>
</div>
{#if hasPart('logo')}
  {#if config.logo}
    <div class="branding-logo-frame">
      <img src={config.logo} alt="Logo" />
    </div>
  {:else}
    <div class="branding-mark" aria-hidden="true">
      <Icon name="brand" />
    </div>
  {/if}
{/if}

<style>
  :global(.block.widget-branding) {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: 0.85rem;
  }
  .branding-copy {
    display: grid;
    gap: 0.14rem;
    min-width: 0;
  }
  .widget-eyebrow {
    font-size: calc(0.66rem * var(--w-font-scale, 1) * var(--p-eyebrow-scale, 1));
    font-weight: 750;
    letter-spacing: calc(0.13em + var(--w-ls, 0) * 0.01em);
    color: var(--p-eyebrow-fg, var(--w-accent, var(--accent, #4f46e5)));
    text-transform: uppercase;
  }
  .branding-name {
    font-size: calc(clamp(0.95rem, 3.2cqi, 1.45rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1));
    font-weight: 750;
    letter-spacing: calc(-0.02em + var(--w-ls, 0) * 0.01em);
    line-height: 1.25;
    color: var(--p-name-fg, var(--w-fg, var(--ink-primary, #0f172a)));
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .branding-logo-frame {
    display: grid;
    place-items: center;
    padding: 0.32rem 0.55rem;
    border-radius: 0.65rem;
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
    max-width: 28%;
    flex-shrink: 0;
  }
  .branding-logo-frame img {
    max-width: 100%;
    max-height: calc(2.6rem * var(--p-logo-scale, 1));
    object-fit: contain;
    display: block;
  }
  .branding-mark {
    display: grid;
    place-items: center;
    width: calc(2.4rem * var(--p-logo-scale, 1));
    height: calc(2.4rem * var(--p-logo-scale, 1));
    border-radius: 0.65rem;
    background: var(--accent-soft, #eef2ff);
    color: var(--p-logo-fg, var(--accent, #4f46e5));
    border: 1px solid var(--accent-border, #c7d2fe);
    flex-shrink: 0;
  }
  :global(.block.has-custom-accent) .branding-mark {
    background: color-mix(in srgb, var(--w-accent) 16%, transparent);
    border-color: color-mix(in srgb, var(--w-accent) 34%, transparent);
    color: var(--p-logo-fg, var(--w-accent));
  }
  :global(.block.has-custom-align.widget-branding) {
    justify-content: var(--w-items-x, space-between);
  }
  :global(.block.widget-branding.sublayout-reverse) {
    flex-direction: row-reverse;
  }
  :global(.block.widget-branding.sublayout-compact) .branding-copy {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.25rem 0.6rem;
  }
</style>
