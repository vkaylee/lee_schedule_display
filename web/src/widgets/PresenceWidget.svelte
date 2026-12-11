<script>
  import { onMount } from 'svelte';
  import Icon from '../Icon.svelte';
  import { fittingUpcomingCount } from '../display-schedule.js';
  import { translate } from '../i18n.js';

  let { block, presence, clock = new Date(), zone = 'UTC', language = 'vi', stale = false } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
  let elapsed = $state(0);
  $effect(() => { clock; elapsed = 0; });
  onMount(() => {
    const timer = setInterval(() => { elapsed += 1000; }, 1000);
    return () => clearInterval(timer);
  });
  let today = $derived(new Intl.DateTimeFormat('en-CA', { timeZone: zone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(clock.getTime() + elapsed)));
  let employees = $derived(block.presence?.employees || []);
  let rows = $derived(employees.map((employee) => {
    const status = presence?.date === today ? presence.employees?.[employee.id.trim()] : null;
    const state = status?.present === true ? 'present' : status?.present === false ? 'absent' : 'unknown';
    return { employee, status, state };
  }));
  let presentCount = $derived(rows.filter(row => row.state === 'present').length);
  let knownCount = $derived(rows.filter(row => row.state !== 'unknown').length);
  let allRowsStale = $derived(rows.length > 0 && rows.every(row => row.status?.stale));
  let showBannerStale = $derived(stale || allRowsStale);

  function fitPresence(list, options) {
    const widget = list.closest('.widget-presence');
    if (!widget) return {};
    let frame;
    function measure() {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const items = [...list.querySelectorAll('.presence-item')];
        const more = list.querySelector('.presence-more');
        if (!more || !items.length || widget.clientHeight <= 0) return;
        for (const item of items) item.hidden = false;
        more.hidden = false;
        more.textContent = `+${items.length} ${options.more}`;
        const style = getComputedStyle(widget);
        const widgetGap = parseFloat(style.rowGap) || 0;
        const gap = parseFloat(getComputedStyle(list).rowGap) || 0;
        let overhead = (parseFloat(style.paddingTop) || 0) + (parseFloat(style.paddingBottom) || 0);
        for (const child of widget.children) {
          if (child === list || child.classList.contains('block-actions') || child.classList.contains('resize')) continue;
          overhead += child.offsetHeight + widgetGap;
        }
        const available = widget.clientHeight - overhead;
        const count = fittingUpcomingCount(items.map(item => item.offsetHeight), available, gap, more.offsetHeight);
        items.forEach((item, index) => { item.hidden = index >= count; });
        more.hidden = count === items.length;
        more.textContent = `+${items.length - count} ${options.more}`;
      });
    }
    const observer = new ResizeObserver(measure);
    observer.observe(widget);
    document.fonts?.addEventListener('loadingdone', measure);
    measure();
    return {
      update(value) { options = value; measure(); },
      destroy() { observer.disconnect(); document.fonts?.removeEventListener('loadingdone', measure); cancelAnimationFrame(frame); }
    };
  }
</script>

{#if hasPart('heading') || (hasPart('count') && rows.length)}
  <div class="presence-head tw:flex tw:items-center tw:justify-between tw:gap-[0.5rem] tw:min-w-0">
    {#if hasPart('heading')}
      <div class="presence-title tw:inline-flex tw:items-center tw:gap-[0.4rem] tw:min-w-0">
        <Icon name="users" class="presence-head-icon tw:w-[0.98em] tw:h-[0.98em]" />
        <span class="presence-kicker tw:font-[750] tw:uppercase tw:truncate">{t('Hiện diện', 'Presence')}</span>
      </div>
    {/if}
    {#if hasPart('count') && rows.length}
      <span
        class="presence-count mono tw:inline-grid tw:place-items-center tw:min-w-[2.2rem] tw:h-[1.5rem] tw:ms-auto tw:px-[0.5rem] tw:rounded-full tw:shrink-0 tw:font-bold"
        class:is-active={knownCount > 0 && presentCount > 0}
        class:is-unknown={knownCount === 0}
        aria-label={knownCount > 0 ? `${presentCount}/${rows.length} ${t('Có mặt', 'Present')}` : `${rows.length} ${t('Nhân viên', 'Employees')}`}
      >{knownCount > 0 ? `${presentCount}/${rows.length}` : `—/${rows.length}`}</span>
    {/if}
  </div>
{/if}

{#if rows.length > 0 && showBannerStale}
  <div class="presence-stale-banner tw:flex tw:items-center tw:gap-[0.4rem] tw:py-[0.36rem] tw:px-[0.65rem] tw:rounded-[0.55rem] tw:min-w-0 tw:font-semibold" role="status">
    <Icon name="warning" class="presence-stale-icon tw:w-[0.95em] tw:h-[0.95em]" />
    <span>{t('Dữ liệu có thể đã cũ', 'Data may be outdated')}</span>
  </div>
{/if}

{#if !rows.length}
  <div class="presence-empty-box tw:flex-1 tw:flex tw:flex-col tw:items-center tw:justify-center tw:gap-[0.45rem] tw:p-[1rem] tw:rounded-[0.75rem] tw:text-center">
    <Icon name="users" />
    <p class="presence-empty tw:m-0 tw:font-medium">{t('Chưa có nhân viên', 'No employees configured')}</p>
  </div>
{:else}
  <ul
    class="presence-list tw:m-0 tw:p-0 tw:list-none tw:flex tw:flex-col tw:gap-[0.45rem] tw:min-w-0"
    aria-label={t('Hiện diện', 'Presence')}
    use:fitPresence={{ rows, block, showBannerStale, more: t('nhân viên khác', 'more employees') }}
  >
    {#each rows as row, index (index)}
      <li class="presence-item tw:grid tw:items-center tw:gap-x-[0.75rem] tw:gap-y-[0.35rem] tw:py-[clamp(0.5rem,2.1cqi,0.8rem)] tw:px-[clamp(0.65rem,2.5cqi,0.95rem)] tw:rounded-[0.75rem] tw:min-w-0 is-{row.state}">
        <div class="presence-identity tw:col-start-1 tw:row-start-1 tw:flex tw:flex-col tw:items-start tw:gap-[0.14rem] tw:min-w-0">
          <strong class="presence-name tw:font-[680] tw:leading-[1.28] tw:[overflow-wrap:break-word] tw:text-pretty tw:max-w-full">{row.employee.name}</strong>
          {#if hasPart('id')}
            <span class="presence-id mono tw:font-semibold tw:max-w-full tw:[overflow-wrap:anywhere]">{row.employee.id}</span>
          {/if}
        </div>
        <div class="presence-status-wrap tw:col-start-2 tw:row-start-1 tw:self-center tw:flex tw:flex-col tw:gap-[0.24rem] tw:min-w-0 tw:text-left">
          <span class="presence-badge tw:inline-flex tw:items-center tw:gap-[0.42rem] tw:py-[0.24rem] tw:px-[0.62rem] tw:rounded-full tw:max-w-full tw:whitespace-normal tw:[overflow-wrap:anywhere] tw:shrink-0 tw:font-[650] tw:leading-[1.25] is-{row.state}">
            {#if row.state === 'present'}
              <span class="presence-dot tw:w-[0.48rem] tw:h-[0.48rem] tw:rounded-full tw:shrink-0 is-present" aria-hidden="true"></span>
            {:else if row.state === 'absent'}
              <span class="presence-dot tw:w-[0.48rem] tw:h-[0.48rem] tw:rounded-full tw:shrink-0 is-absent" aria-hidden="true"></span>
            {:else}
              <Icon name="warning" class="presence-status-icon tw:w-[0.9em] tw:h-[0.9em]" />
            {/if}
            <span>{row.state === 'present' ? t('Có mặt', 'Present') : row.state === 'absent' ? t('Chưa có mặt', 'Not yet present') : t('Không khả dụng', 'Unavailable')}</span>
          </span>
          {#if hasPart('contact') && row.employee.contact}
            <div class="presence-contact tw:inline-flex tw:items-center tw:gap-[0.35rem] tw:min-w-0 tw:max-w-full tw:font-[550] tw:leading-[1.3]">
              <Icon name="phone" class="presence-contact-icon tw:w-[0.92em] tw:h-[0.92em] tw:opacity-[0.72]" />
              <span class="presence-contact-text tw:min-w-0 tw:[overflow-wrap:anywhere] tw:tabular-nums">{row.employee.contact}</span>
            </div>
          {/if}
          {#if !showBannerStale && row.status?.stale}
            <span class="presence-row-stale tw:inline-flex tw:items-center tw:gap-[0.25rem] tw:font-semibold">
              <Icon name="warning" class="presence-stale-icon tw:w-[0.95em] tw:h-[0.95em]" />
              <span>{t('Dữ liệu có thể đã cũ', 'Data may be outdated')}</span>
            </span>
          {/if}
        </div>
      </li>
    {/each}
    <li class="presence-more tw:font-semibold tw:px-[0.2rem]" hidden></li>
  </ul>
{/if}

<style>
  :global(.block.widget-presence) {
    gap: 0.65rem;
  }
  :global(.block.widget-presence:not(.has-custom-valign)) {
    justify-content: flex-start;
  }

  :global(.presence-head-icon) {
    color: var(--p-heading-fg, var(--accent, #4f46e5));
  }
  .presence-kicker {
    font-size: calc(clamp(0.7rem, 2.6cqi, 0.82rem) * var(--w-font-scale, 1) * var(--p-heading-scale, 1));
    letter-spacing: calc(0.13em + var(--w-ls, 0) * 0.01em);
    color: var(--p-heading-fg, var(--ink-muted, #526277));
  }
  .presence-count {
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
    color: var(--p-count-fg, var(--ink-secondary, #334155));
    font-size: calc(0.74rem * var(--w-font-scale, 1) * var(--p-count-scale, 1));
  }
  .presence-count.is-active {
    background: var(--success-soft, #ecfdf5);
    border-color: var(--success-border, #a7f3d0);
    color: var(--p-count-fg, var(--success-ink, #065f46));
  }
  .presence-count.is-unknown {
    background: var(--warning-soft, #fffbeb);
    border-color: var(--warning-border, #fde68a);
    color: var(--p-count-fg, var(--warning-ink, #92400e));
  }
  .presence-stale-banner {
    background: var(--warning-soft, #fffbeb);
    border: 1px solid var(--warning-border, #fde68a);
    color: var(--warning-ink, #92400e);
    font-size: calc(clamp(0.7rem, 2.3cqi, 0.82rem) * var(--w-font-scale, 1));
  }

  .presence-item:global([hidden]),
  .presence-more:global([hidden]) {
    display: none;
  }
  .presence-more {
    font-size: calc(0.78rem * var(--w-font-scale, 1));
    color: var(--ink-muted, #526277);
  }
  .presence-item {
    /* ponytail: fixed proportions support older kiosks without subgrid or JS measurement. */
    grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
  }
  .presence-item.is-present {
    background: linear-gradient(135deg, #f6fef9 0%, #ecfdf5 100%);
    border-color: var(--success-border, #a7f3d0);
  }
  .presence-item.is-unknown {
    background: linear-gradient(135deg, #fffdf5 0%, #fffbeb 100%);
    border-color: var(--warning-border, #fde68a);
  }
  .presence-name {
    font-size: calc(clamp(0.84rem, 3.2cqi, 1.05rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-name-fg, var(--w-fg, var(--ink-primary, #0f172a)));
    white-space: pre-wrap;
  }
  .presence-id {
    font-size: calc(clamp(0.68rem, 2.3cqi, 0.8rem) * var(--w-font-scale, 1) * var(--p-id-scale, 1));
    letter-spacing: calc(0.02em + var(--w-ls, 0) * 0.01em);
    color: var(--p-id-fg, var(--ink-muted, #526277));
  }
  .presence-status-wrap {
    align-items: flex-start;
  }
  .presence-contact {
    font-size: calc(clamp(0.72rem, 2.4cqi, 0.86rem) * var(--w-font-scale, 1) * var(--p-contact-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-contact-fg, var(--ink-secondary, #334155));
  }

  .presence-badge {
    background: rgba(255, 255, 255, 0.9);
    border: 1px solid var(--border-strong, #cbd5e1);
    font-size: calc(clamp(0.7rem, 2.4cqi, 0.84rem) * var(--w-font-scale, 1) * var(--p-status-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-status-fg, var(--ink-secondary, #334155));
  }
  .presence-badge.is-present {
    border-color: var(--success-border, #a7f3d0);
    color: var(--p-status-fg, var(--success-ink, #065f46));
  }
  .presence-badge.is-unknown {
    border-color: var(--warning-border, #fde68a);
    color: var(--p-status-fg, var(--warning-ink, #92400e));
  }

  .presence-dot.is-present {
    background: var(--success, #059669);
    box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.2);
  }
  .presence-dot.is-absent {
    border: 2px solid #94a3b8;
    background: transparent;
  }
  .presence-row-stale {
    font-size: calc(clamp(0.64rem, 2cqi, 0.74rem) * var(--w-font-scale, 1));
    color: var(--warning-ink, #92400e);
  }
  .presence-empty-box {
    border: 1px dashed var(--border-strong, #cbd5e1);
    background: var(--bg-subtle, #f1f5f9);
    color: var(--ink-muted, #526277);
  }
  .presence-empty {
    font-size: calc(clamp(0.84rem, 2.8cqi, 0.96rem) * var(--w-font-scale, 1));
  }

  :global(.canvas.fixed) .presence-name {
    font-size: calc(clamp(0.78rem, min(3cqi, 2.4cqh), 1.05rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1));
  }
  :global(.canvas.fixed) .presence-badge {
    font-size: calc(clamp(0.64rem, min(2.2cqi, 1.9cqh), 0.84rem) * var(--w-font-scale, 1) * var(--p-status-scale, 1));
  }

  :global(.block.has-custom-fg) .presence-kicker {
    color: var(--p-heading-fg, color-mix(in srgb, var(--w-fg) 76%, transparent));
  }
  :global(.block.has-custom-fg) .presence-name {
    color: var(--p-name-fg, var(--w-fg));
  }
  :global(.block.has-custom-fg) .presence-id {
    color: var(--p-id-fg, color-mix(in srgb, var(--w-fg) 72%, transparent));
  }
  :global(.block.has-custom-fg) .presence-contact {
    color: var(--p-contact-fg, color-mix(in srgb, var(--w-fg) 80%, transparent));
  }
  :global(.block.has-custom-fg) .presence-more,
  :global(.block.has-custom-fg) .presence-empty,
  :global(.block.has-custom-fg) .presence-empty-box {
    color: color-mix(in srgb, var(--w-fg) 76%, transparent);
  }
  :global(.block.has-custom-fg) .presence-item,
  :global(.block.has-custom-fg) .presence-empty-box {
    background: color-mix(in srgb, var(--w-fg) 7%, transparent);
    border-color: color-mix(in srgb, var(--w-fg) 15%, transparent);
  }
  :global(.block.has-custom-fg) .presence-item.is-present {
    background: color-mix(in srgb, var(--w-accent, #10b981) 14%, transparent);
    border-color: color-mix(in srgb, var(--w-accent, #10b981) 34%, transparent);
  }
  :global(.block.has-custom-fg) .presence-item.is-unknown {
    background: color-mix(in srgb, #f59e0b 14%, transparent);
    border-color: color-mix(in srgb, #f59e0b 32%, transparent);
  }
  :global(.block.has-custom-fg) .presence-count,
  :global(.block.has-custom-fg) .presence-badge {
    background: color-mix(in srgb, var(--w-fg) 10%, transparent);
    border-color: color-mix(in srgb, var(--w-fg) 18%, transparent);
    color: var(--p-status-fg, var(--w-fg));
  }
  :global(.block.has-custom-fg) .presence-count {
    color: var(--p-count-fg, var(--w-fg));
  }
  :global(.block.has-custom-fg) .presence-badge.is-present {
    background: color-mix(in srgb, var(--w-accent, #10b981) 20%, transparent);
    border-color: color-mix(in srgb, var(--w-accent, #10b981) 38%, transparent);
    color: var(--p-status-fg, var(--w-fg));
  }
  :global(.block.has-custom-fg) .presence-badge.is-unknown {
    background: color-mix(in srgb, #f59e0b 18%, transparent);
    border-color: color-mix(in srgb, #f59e0b 36%, transparent);
    color: var(--p-status-fg, var(--w-fg));
  }
  :global(.block.has-custom-fg) .presence-stale-banner {
    background: color-mix(in srgb, #f59e0b 18%, transparent);
    border-color: color-mix(in srgb, #f59e0b 36%, transparent);
    color: var(--w-fg);
  }
  :global(.block.has-custom-fg) .presence-row-stale {
    color: color-mix(in srgb, var(--w-fg) 84%, #fbbf24);
  }

  :global(.block.has-custom-accent) :global(.presence-head-icon) {
    color: var(--p-heading-fg, var(--w-accent));
  }
  :global(.block.has-custom-accent) .presence-count.is-active {
    background: color-mix(in srgb, var(--w-accent) 16%, transparent);
    border-color: color-mix(in srgb, var(--w-accent) 34%, transparent);
    color: var(--p-count-fg, var(--w-accent));
  }
  :global(.block.has-custom-accent) .presence-dot.is-present {
    background: var(--w-accent);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--w-accent) 26%, transparent);
  }

  :global(.block.has-custom-align) .presence-head {
    width: 100%;
    justify-content: var(--w-items-x, space-between);
  }
  :global(.block.has-custom-align) .presence-count {
    margin-inline-start: 0;
  }
  :global(.block.has-custom-align) .presence-list,
  :global(.block.has-custom-align) .presence-stale-banner,
  :global(.block.has-custom-align) .presence-empty-box {
    width: 100%;
  }

  :global(.block.widget-presence.sublayout-reverse) .presence-head {
    order: 2;
  }
  :global(.block.widget-presence.sublayout-reverse) .presence-stale-banner {
    order: 1;
  }
  :global(.block.widget-presence.sublayout-reverse) .presence-item {
    grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  }
  :global(.block.widget-presence.sublayout-reverse) .presence-status-wrap {
    grid-column: 1;
  }
  :global(.block.widget-presence.sublayout-reverse) .presence-identity {
    grid-column: 2;
    grid-row: 1;
    justify-self: end;
    align-items: flex-end;
    text-align: right;
  }

  :global(.block.widget-presence.sublayout-compact) {
    gap: 0.45rem;
  }
  :global(.block.widget-presence.sublayout-compact) .presence-list {
    gap: 0.3rem;
  }
  :global(.block.widget-presence.sublayout-compact) .presence-item {
    padding: 0.36rem 0.6rem;
    gap: 0.25rem 0.55rem;
  }
  :global(.block.widget-presence.sublayout-compact) .presence-identity {
    flex-direction: row;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0.15rem 0.5rem;
  }

  @container (min-width: 560px) {
    .presence-identity {
      flex-direction: row;
      align-items: center;
      gap: clamp(0.55rem, 1.8cqi, 1rem);
    }
    .presence-id {
      order: -1;
      flex-shrink: 0;
      min-width: 6.5ch;
      text-align: center;
      padding: 0.14rem 0.48rem;
      border-radius: 0.45rem;
      background: rgba(255, 255, 255, 0.78);
      border: 1px solid rgba(15, 23, 42, 0.09);
    }
    :global(.block.has-custom-fg) .presence-id {
      background: color-mix(in srgb, var(--w-fg) 10%, transparent);
      border-color: color-mix(in srgb, var(--w-fg) 18%, transparent);
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-identity {
      flex-direction: row-reverse;
    }
  }

  @container (max-width: 270px) {
    :global(.block.widget-presence.sublayout-reverse) .presence-item,
    .presence-item {
      grid-template-columns: minmax(0, 1fr);
    }
    .presence-status-wrap {
      grid-column: 1;
      grid-row: 2;
      align-self: auto;
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-identity {
      grid-column: 1;
      grid-row: 1;
      justify-self: stretch;
      align-items: flex-start;
      text-align: left;
    }
  }
</style>
