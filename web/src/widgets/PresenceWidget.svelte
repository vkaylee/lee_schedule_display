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
  let hasAnyContact = $derived(hasPart('contact') && rows.some(row => Boolean(row.employee.contact)));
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
  <div class="presence-head">
    {#if hasPart('heading')}
      <div class="presence-title">
        <Icon name="users" class="presence-head-icon" />
        <span class="presence-kicker">{t('Hiện diện', 'Presence')}</span>
      </div>
    {/if}
    {#if hasPart('count') && rows.length}
      <span
        class="presence-count mono"
        class:is-active={knownCount > 0 && presentCount > 0}
        class:is-unknown={knownCount === 0}
        aria-label={knownCount > 0 ? `${presentCount}/${rows.length} ${t('Có mặt', 'Present')}` : `${rows.length} ${t('Nhân viên', 'Employees')}`}
      >{knownCount > 0 ? `${presentCount}/${rows.length}` : `—/${rows.length}`}</span>
    {/if}
  </div>
{/if}

{#if rows.length > 0 && showBannerStale}
  <div class="presence-stale-banner" role="status">
    <Icon name="warning" class="presence-stale-icon" />
    <span>{t('Dữ liệu có thể đã cũ', 'Data may be outdated')}</span>
  </div>
{/if}

{#if !rows.length}
  <div class="presence-empty-box">
    <Icon name="users" />
    <p class="presence-empty">{t('Chưa có nhân viên', 'No employees configured')}</p>
  </div>
{:else}
  <ul
    class="presence-list"
    class:has-contact={hasAnyContact}
    aria-label={t('Hiện diện', 'Presence')}
    use:fitPresence={{ rows, block, showBannerStale, more: t('nhân viên khác', 'more employees') }}
  >
    {#each rows as row, index (index)}
      <li class="presence-item is-{row.state}">
        <div class="presence-identity">
          <strong class="presence-name">{row.employee.name}</strong>
          {#if hasPart('id')}
            <span class="presence-id mono">{row.employee.id}</span>
          {/if}
        </div>
        {#if hasPart('contact') && row.employee.contact}
          <div class="presence-contact">
            <Icon name="phone" class="presence-contact-icon" />
            <span class="presence-contact-text">{row.employee.contact}</span>
          </div>
        {/if}
        <div class="presence-status-wrap">
          <span class="presence-badge is-{row.state}">
            {#if row.state === 'present'}
              <span class="presence-dot is-present" aria-hidden="true"></span>
            {:else if row.state === 'absent'}
              <span class="presence-dot is-absent" aria-hidden="true"></span>
            {:else}
              <Icon name="warning" class="presence-status-icon" />
            {/if}
            <span>{row.state === 'present' ? t('Có mặt', 'Present') : row.state === 'absent' ? t('Chưa có mặt', 'Not yet present') : t('Không khả dụng', 'Unavailable')}</span>
          </span>
          {#if !showBannerStale && row.status?.stale}
            <span class="presence-row-stale">
              <Icon name="warning" class="presence-stale-icon" />
              <span>{t('Dữ liệu có thể đã cũ', 'Data may be outdated')}</span>
            </span>
          {/if}
        </div>
      </li>
    {/each}
    <li class="presence-more" hidden></li>
  </ul>
{/if}

<style>
  :global(.block.widget-presence) {
    gap: 0.65rem;
  }
  :global(.block.widget-presence:not(.has-custom-valign)) {
    justify-content: flex-start;
  }
  .presence-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    min-width: 0;
  }
  .presence-title {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    min-width: 0;
  }
  :global(.presence-head-icon) {
    width: 0.98em !important;
    height: 0.98em !important;
    color: var(--p-heading-fg, var(--accent, #4f46e5));
    flex-shrink: 0;
  }
  .presence-kicker {
    font-size: calc(clamp(0.7rem, 2.6cqi, 0.82rem) * var(--w-font-scale, 1) * var(--p-heading-scale, 1));
    font-weight: 750;
    letter-spacing: calc(0.13em + var(--w-ls, 0) * 0.01em);
    text-transform: uppercase;
    color: var(--p-heading-fg, var(--ink-muted, #526277));
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .presence-count {
    display: inline-grid;
    place-items: center;
    min-width: 2.2rem;
    height: 1.5rem;
    margin-inline-start: auto;
    padding-inline: 0.5rem;
    border-radius: 9999px;
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
    color: var(--p-count-fg, var(--ink-secondary, #334155));
    font-size: calc(0.74rem * var(--w-font-scale, 1) * var(--p-count-scale, 1));
    font-weight: 700;
    flex-shrink: 0;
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
    display: flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.36rem 0.65rem;
    border-radius: 0.55rem;
    background: var(--warning-soft, #fffbeb);
    border: 1px solid var(--warning-border, #fde68a);
    color: var(--warning-ink, #92400e);
    font-size: calc(clamp(0.7rem, 2.3cqi, 0.82rem) * var(--w-font-scale, 1));
    font-weight: 600;
    min-width: 0;
  }
  :global(.presence-stale-icon) {
    width: 0.95em !important;
    height: 0.95em !important;
    flex-shrink: 0;
  }
  .presence-list {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    gap: 0.45rem;
    min-width: 0;
  }
  .presence-item:global([hidden]),
  .presence-more:global([hidden]) {
    display: none;
  }
  .presence-more {
    font-size: calc(0.78rem * var(--w-font-scale, 1));
    font-weight: 600;
    color: var(--ink-muted, #526277);
    padding-inline: 0.2rem;
  }
  .presence-item {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.35rem 0.75rem;
    padding: clamp(0.5rem, 2.1cqi, 0.8rem) clamp(0.65rem, 2.5cqi, 0.95rem);
    border-radius: 0.75rem;
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
    min-width: 0;
  }
  .presence-item.is-present {
    background: linear-gradient(135deg, #f6fef9 0%, #ecfdf5 100%);
    border-color: var(--success-border, #a7f3d0);
  }
  .presence-item.is-unknown {
    background: linear-gradient(135deg, #fffdf5 0%, #fffbeb 100%);
    border-color: var(--warning-border, #fde68a);
  }
  .presence-identity {
    grid-column: 1;
    grid-row: 1;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 0.14rem;
    min-width: 0;
  }
  .presence-name {
    font-size: calc(clamp(0.84rem, 3.2cqi, 1.05rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1));
    font-weight: 680;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    line-height: 1.28;
    color: var(--p-name-fg, var(--w-fg, var(--ink-primary, #0f172a)));
    white-space: pre-wrap;
    overflow-wrap: break-word;
    text-wrap: pretty;
    max-width: 100%;
  }
  .presence-id {
    font-size: calc(clamp(0.68rem, 2.3cqi, 0.8rem) * var(--w-font-scale, 1) * var(--p-id-scale, 1));
    font-weight: 600;
    letter-spacing: calc(0.02em + var(--w-ls, 0) * 0.01em);
    color: var(--p-id-fg, var(--ink-muted, #526277));
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .presence-status-wrap {
    grid-column: 2;
    grid-row: 1 / span 2;
    align-self: center;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 0.24rem;
    justify-self: end;
    min-width: 0;
  }
  .presence-contact {
    grid-column: 1;
    grid-row: 2;
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    min-width: 0;
    max-width: 100%;
    justify-self: start;
    font-size: calc(clamp(0.72rem, 2.4cqi, 0.86rem) * var(--w-font-scale, 1) * var(--p-contact-scale, 1));
    font-weight: 550;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    line-height: 1.3;
    color: var(--p-contact-fg, var(--ink-secondary, #334155));
  }
  .presence-contact-text {
    overflow-wrap: anywhere;
    font-variant-numeric: tabular-nums;
  }
  :global(.presence-contact-icon) {
    width: 0.92em !important;
    height: 0.92em !important;
    flex-shrink: 0;
    opacity: 0.72;
  }
  .presence-badge {
    display: inline-flex;
    align-items: center;
    gap: 0.42rem;
    padding: 0.24rem 0.62rem;
    border-radius: 9999px;
    background: rgba(255, 255, 255, 0.9);
    border: 1px solid var(--border-strong, #cbd5e1);
    font-size: calc(clamp(0.7rem, 2.4cqi, 0.84rem) * var(--w-font-scale, 1) * var(--p-status-scale, 1));
    font-weight: 650;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    line-height: 1.25;
    color: var(--p-status-fg, var(--ink-secondary, #334155));
    white-space: nowrap;
    flex-shrink: 0;
  }
  .presence-badge.is-present {
    border-color: var(--success-border, #a7f3d0);
    color: var(--p-status-fg, var(--success-ink, #065f46));
  }
  .presence-badge.is-unknown {
    border-color: var(--warning-border, #fde68a);
    color: var(--p-status-fg, var(--warning-ink, #92400e));
  }
  .presence-dot {
    width: 0.48rem;
    height: 0.48rem;
    border-radius: 50%;
    flex-shrink: 0;
  }
  .presence-dot.is-present {
    background: var(--success, #059669);
    box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.2);
  }
  .presence-dot.is-absent {
    border: 2px solid #94a3b8;
    background: transparent;
  }
  :global(.presence-status-icon) {
    width: 0.9em !important;
    height: 0.9em !important;
    flex-shrink: 0;
  }
  .presence-row-stale {
    display: inline-flex;
    align-items: center;
    gap: 0.25rem;
    font-size: calc(clamp(0.64rem, 2cqi, 0.74rem) * var(--w-font-scale, 1));
    font-weight: 600;
    color: var(--warning-ink, #92400e);
  }
  .presence-empty-box {
    flex: 1;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 0.45rem;
    padding: 1rem;
    border: 1px dashed var(--border-strong, #cbd5e1);
    border-radius: 0.75rem;
    background: var(--bg-subtle, #f1f5f9);
    color: var(--ink-muted, #526277);
    text-align: center;
  }
  .presence-empty {
    margin: 0;
    font-size: calc(clamp(0.84rem, 2.8cqi, 0.96rem) * var(--w-font-scale, 1));
    font-weight: 500;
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
    grid-template-columns: auto minmax(0, 1fr);
  }
  :global(.block.widget-presence.sublayout-reverse) .presence-status-wrap {
    grid-column: 1;
    grid-row: 1 / span 2;
    align-self: center;
    justify-self: start;
    align-items: flex-start;
  }
  :global(.block.widget-presence.sublayout-reverse) .presence-identity {
    grid-column: 2;
    grid-row: 1;
    justify-self: end;
    align-items: flex-end;
    text-align: right;
  }
  :global(.block.widget-presence.sublayout-reverse) .presence-contact {
    grid-column: 2;
    grid-row: 2;
    justify-self: end;
    text-align: right;
    flex-direction: row-reverse;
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

  @container (min-width: 480px) {
    .presence-list.has-contact .presence-item {
      grid-template-columns: minmax(0, 1fr) minmax(7.5rem, 0.6fr) auto;
    }
    .presence-list.has-contact .presence-contact {
      grid-column: 2;
      grid-row: 1;
      justify-self: start;
    }
    .presence-list.has-contact .presence-status-wrap {
      grid-column: 3;
      grid-row: 1;
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-item {
      grid-template-columns: auto minmax(7.5rem, 0.6fr) minmax(0, 1fr);
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-status-wrap {
      grid-column: 1;
      grid-row: 1;
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-contact {
      grid-column: 2;
      grid-row: 1;
      justify-self: end;
      text-align: right;
      flex-direction: row-reverse;
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-identity {
      grid-column: 3;
      grid-row: 1;
    }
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
    .presence-item,
    .presence-list.has-contact .presence-item {
      grid-template-columns: minmax(0, 1fr);
    }
    .presence-contact,
    .presence-list.has-contact .presence-contact {
      grid-column: 1;
      grid-row: 2;
      justify-self: start;
    }
    .presence-status-wrap,
    .presence-list.has-contact .presence-status-wrap {
      grid-column: 1;
      grid-row: 3;
      justify-self: start;
      align-items: flex-start;
      align-self: auto;
    }
    .presence-badge {
      white-space: normal;
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-item,
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-item {
      grid-template-columns: minmax(0, 1fr);
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-identity,
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-identity {
      grid-column: 1;
      grid-row: 1;
      justify-self: stretch;
      align-items: flex-start;
      text-align: left;
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-contact,
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-contact {
      grid-column: 1;
      grid-row: 2;
      justify-self: start;
      text-align: left;
      flex-direction: row;
    }
    :global(.block.widget-presence.sublayout-reverse) .presence-status-wrap,
    :global(.block.widget-presence.sublayout-reverse) .presence-list.has-contact .presence-status-wrap {
      grid-column: 1;
      grid-row: 3;
    }
  }
</style>
