<script>
  import Icon from '../Icon.svelte';
  import { translate } from '../i18n.js';

  let { block, language = 'vi' } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
</script>

<div class="branding-copy tw:grid tw:gap-[0.14rem] tw:min-w-0">
  {#if hasPart('eyebrow')}
    <span class="widget-eyebrow tw:font-[750] tw:uppercase">{t('ĐƠN VỊ', 'ORGANIZATION')}</span>
  {/if}
  <strong class="branding-name tw:font-[750] tw:leading-[1.25] tw:truncate" title={block.organization || 'Schedule Display'}>{block.organization || 'Schedule Display'}</strong>
</div>
{#if hasPart('logo')}
  {#if block.logo}
    <div class="branding-logo-frame tw:grid tw:place-items-center tw:py-[0.32rem] tw:px-[0.55rem] tw:rounded-[0.65rem] tw:max-w-[28%] tw:shrink-0">
      <img class="tw:max-w-full tw:object-contain tw:block" src={block.logo} alt="Logo" />
    </div>
  {:else}
    <div class="branding-mark tw:grid tw:place-items-center tw:rounded-[0.65rem] tw:shrink-0" aria-hidden="true">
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
  .widget-eyebrow {
    font-size: calc(0.66rem * var(--w-font-scale, 1) * var(--p-eyebrow-scale, 1));
    letter-spacing: calc(0.13em + var(--w-ls, 0) * 0.01em);
    color: var(--p-eyebrow-fg, var(--w-accent, var(--accent, #4f46e5)));
  }
  .branding-name {
    font-size: calc(clamp(0.95rem, 3.2cqi, 1.45rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1));
    letter-spacing: calc(-0.02em + var(--w-ls, 0) * 0.01em);
    color: var(--p-name-fg, var(--w-fg, var(--ink-primary, #0f172a)));
  }
  .branding-logo-frame {
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
  }
  .branding-logo-frame img {
    max-height: calc(2.6rem * var(--p-logo-scale, 1));
  }
  .branding-mark {
    width: calc(2.4rem * var(--p-logo-scale, 1));
    height: calc(2.4rem * var(--p-logo-scale, 1));
    background: var(--accent-soft, #eef2ff);
    color: var(--p-logo-fg, var(--accent, #4f46e5));
    border: 1px solid var(--accent-border, #c7d2fe);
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
