<script>
  let { block, clock, zone = 'UTC', locale = 'vi-VN' } = $props();
  const hasPart = (part) => !block.hideParts?.includes(part);
</script>

<div class="clock-head">
  <strong class="clock">{clock.toLocaleTimeString(locale, { timeZone: zone, hour: '2-digit', minute: '2-digit' })}</strong>
  {#if hasPart('zone')}
    <span class="clock-zone mono">{zone}</span>
  {/if}
</div>
{#if hasPart('date')}
  <small class="clock-date">{clock.toLocaleDateString(locale, { timeZone: zone, weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}</small>
{/if}

<style>
  :global(.block.widget-clock) {
    justify-content: center;
    gap: 0.3rem;
  }
  .clock-head {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.5rem;
    min-width: 0;
  }
  .clock {
    font-size: calc(clamp(1.35rem, 16cqi, 3.1rem) * var(--w-font-scale, 1) * var(--p-time-scale, 1));
    font-weight: 800;
    line-height: 0.98;
    letter-spacing: calc(-0.04em + var(--w-ls, 0) * 0.01em);
    font-variant-numeric: tabular-nums;
    color: var(--p-time-fg, var(--w-fg, var(--ink-primary, #0f172a)));
  }
  .clock-zone {
    font-size: calc(0.68rem * var(--w-font-scale, 1) * var(--p-zone-scale, 1));
    font-weight: 600;
    padding: 0.14rem 0.45rem;
    border-radius: 9999px;
    background: var(--bg-subtle, #f1f5f9);
    color: var(--p-zone-fg, var(--ink-muted, #526277));
    border: 1px solid var(--border-subtle, #e2e8f0);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    max-width: 48%;
  }
  .clock-date {
    font-size: calc(clamp(0.7rem, 4.8cqi, 0.92rem) * var(--w-font-scale, 1) * var(--p-date-scale, 1));
    font-weight: 500;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-date-fg, var(--ink-muted, #526277));
    text-transform: capitalize;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  :global(.canvas.fixed) .clock {
    font-size: calc(clamp(1.1rem, min(14cqi, 4.5cqh), 3.1rem) * var(--w-font-scale, 1) * var(--p-time-scale, 1));
  }
  :global(.canvas.fixed) .clock-date {
    font-size: calc(clamp(0.62rem, min(4.6cqi, 1.8cqh), 0.92rem) * var(--w-font-scale, 1) * var(--p-date-scale, 1));
  }
  :global(.block.has-custom-fg) .clock-date {
    color: var(--p-date-fg, color-mix(in srgb, var(--w-fg) 76%, transparent));
  }
  :global(.block.has-custom-fg) .clock-zone {
    background: color-mix(in srgb, var(--w-fg) 10%, transparent);
    border-color: color-mix(in srgb, var(--w-fg) 18%, transparent);
    color: var(--p-zone-fg, var(--w-fg));
  }
  :global(.block.has-custom-align) .clock-head {
    width: 100%;
    justify-content: var(--w-items-x, space-between);
  }
  :global(.block.widget-clock.sublayout-reverse) .clock-date {
    order: -1;
  }
  :global(.block.widget-clock.sublayout-compact) {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.35rem 0.75rem;
  }
  @container (max-width: 240px) {
    .clock-head { flex-wrap: wrap; }
    .clock-zone { max-width: 100%; }
  }
</style>
