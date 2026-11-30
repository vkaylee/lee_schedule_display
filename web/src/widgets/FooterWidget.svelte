<script>
  import { translate } from '../i18n.js';

  let { block, data, zone = 'UTC', language = 'vi' } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
</script>

<div class="footer-bar">
  <small class="footer-row">
    <span class="footer-dot" class:is-offline={!data} aria-hidden="true"></span>
    <span>{!data ? t('Không thể xác minh kết nối', 'Connection cannot be verified') : t('Hệ thống đang hoạt động', 'System online')}</span>
  </small>
  {#if hasPart('badge') || hasPart('zone')}
    <span class="footer-meta">
      {#if hasPart('badge')}<span class="footer-badge">{!data ? t('Ngoại tuyến', 'Offline') : t('Trực tuyến', 'Live')}</span>{/if}
      {#if hasPart('zone')}<span class="footer-zone mono">{zone}</span>{/if}
    </span>
  {/if}
</div>

<style>
  :global(.block.widget-footer:not(.has-custom-bg)) {
    background: linear-gradient(135deg, #0f172a 0%, #1e293b 100%);
    border-color: rgba(255, 255, 255, 0.08);
    color: var(--display-footer-ink, #f1f5f9);
    box-shadow:
      inset 0 1px 0 rgba(255, 255, 255, 0.08),
      0 8px 22px -6px rgba(15, 23, 42, 0.35);
  }
  .footer-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    min-width: 0;
  }
  .footer-row {
    display: inline-flex;
    align-items: center;
    gap: 0.55rem;
    font-size: calc(clamp(0.75rem, 2.5cqi, 0.92rem) * var(--w-font-scale, 1) * var(--p-status-scale, 1));
    font-weight: 600;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-status-fg, var(--w-fg, inherit));
    min-width: 0;
  }
  .footer-dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--display-dot-ok, #34d399);
    box-shadow: 0 0 0 3px rgba(52, 211, 153, 0.22);
    flex-shrink: 0;
  }
  .footer-dot.is-offline {
    background: var(--display-dot-warn, #fbbf24);
    box-shadow: 0 0 0 3px rgba(251, 191, 36, 0.24);
  }
  .footer-meta {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    flex-shrink: 0;
  }
  .footer-badge {
    padding: 0.18rem 0.55rem;
    border-radius: 9999px;
    background: rgba(255, 255, 255, 0.11);
    color: var(--p-badge-fg, inherit);
    font-size: calc(0.72rem * var(--w-font-scale, 1) * var(--p-badge-scale, 1));
    font-weight: 650;
    letter-spacing: 0.02em;
  }
  .footer-zone {
    color: var(--p-zone-fg, inherit);
    font-size: calc(0.74rem * var(--w-font-scale, 1) * var(--p-zone-scale, 1));
    opacity: 0.78;
  }
  :global(.block.has-custom-fg) .footer-zone {
    color: var(--p-zone-fg, color-mix(in srgb, var(--w-fg) 76%, transparent));
  }
  :global(.block.has-custom-fg) .footer-badge {
    background: color-mix(in srgb, var(--w-fg) 10%, transparent);
    border: 1px solid color-mix(in srgb, var(--w-fg) 18%, transparent);
    color: var(--p-badge-fg, var(--w-fg));
  }
  :global(.block.has-custom-accent) .footer-dot {
    background: var(--w-accent);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--w-accent) 26%, transparent);
  }
  :global(.block.has-custom-align) .footer-bar {
    width: 100%;
  }
  :global(.block.widget-footer.sublayout-reverse) .footer-bar {
    flex-direction: row-reverse;
  }
  :global(.block.widget-footer.sublayout-compact) {
    padding-block: 0.45rem;
  }
  @container (max-width: 300px) {
    .footer-bar, .footer-meta { flex-wrap: wrap; }
    .footer-meta { min-width: 0; flex-shrink: 1; }
    .footer-zone { overflow-wrap: anywhere; }
  }
</style>
