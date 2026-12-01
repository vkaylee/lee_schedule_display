<script>
  import Icon from '../Icon.svelte';
  import { fittingUpcomingCount, formatDuration, formatScheduleDateTime } from '../display-schedule.js';
  import { translate } from '../i18n.js';

  let { block, status = 'Không xác định', schedule, scheduleNow = null, zone = 'UTC', locale = 'vi-VN', language = 'vi', stale = false, snapshotNow = null } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
  const entryTitle = (entry) => (!entry || !hasPart('title')) ? '' : (entry.private ? t('Cuộc họp riêng tư', 'Private meeting') : (entry.title || ''));
  const entryOrganizer = (entry) => (!entry || entry.private || !hasPart('organizer')) ? '' : (entry.organizer || '');
  const scheduleTime = (seconds, now) => stale ? new Intl.DateTimeFormat(locale, { timeZone: zone, day: 'numeric', month: 'numeric', year: 'numeric', hour: '2-digit', minute: '2-digit' }).format(new Date(seconds * 1000)) : formatScheduleDateTime(seconds, now, zone, locale);
  let visibleEntries = $derived(stale ? [schedule.current, ...schedule.upcoming].filter(Boolean) : schedule.upcoming);
  let displayNow = $derived(stale ? snapshotNow : scheduleNow);

  function fitUpcoming(list, options) {
    const widget = list.closest('.widget-upcoming');
    let frame;
    function measure() {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const items = [...list.querySelectorAll('.upcoming-item')];
        const more = list.querySelector('.upcoming-more');
        if (!more) return;
        for (const item of items) item.hidden = false;
        more.hidden = false;
        more.textContent = `+${items.length} ${options.more}`;
        const style = getComputedStyle(widget);
        const gap = parseFloat(getComputedStyle(list).rowGap) || 0;
        const available = widget.clientHeight - (parseFloat(style.paddingTop) || 0) - (parseFloat(style.paddingBottom) || 0) - widget.querySelector('.upcoming-head').offsetHeight - (parseFloat(style.rowGap) || 0);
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

<div class="upcoming-head">
  <span class="kicker">{stale ? t('LỊCH ĐÃ LƯU', 'SAVED SCHEDULE') : t('LỊCH TIẾP THEO', 'UPCOMING')}</span>
  {#if hasPart('count') && (stale || status !== 'Không xác định') && displayNow !== null && visibleEntries.length}
    <span class="upcoming-count mono">{visibleEntries.length}</span>
  {/if}
</div>
{#if (stale || status !== 'Không xác định') && displayNow !== null && visibleEntries.length}
  <ul class="upcoming-list" use:fitUpcoming={{ entries: visibleEntries, block, scheduleNow: displayNow, more: t('lịch khác', 'more meetings') }}>
    {#each visibleEntries as entry, index (`${entry.starts}-${entry.ends}-${index}`)}
      {@const untilStart = index === 0 && !stale ? formatDuration(entry.starts - displayNow, language) : ''}
      {@const startTime = scheduleTime(entry.starts, displayNow)}
      {@const endTime = scheduleTime(entry.ends, entry.starts)}
      {@const slotDuration = formatDuration(entry.ends - entry.starts, language)}
      {@const itemTitle = entryTitle(entry)}
      {@const itemOrganizer = entryOrganizer(entry)}
      <li class="upcoming-item" class:is-next={!stale && index === 0}>
        <div class="upcoming-time-wrap">
          <span class="upcoming-dot" aria-hidden="true"></span>
          <div>
            <strong class="upcoming-range">{startTime} – {endTime}</strong>
            {#if !stale && index === 0 && hasPart('relative')}
              <span class="upcoming-relative">{untilStart ? `${t('Kế tiếp', 'Next')} · ${t('Sau', 'In')} ${untilStart}` : t('Kế tiếp', 'Next')}</span>
            {/if}
          </div>
        </div>
        {#if itemTitle || itemOrganizer}
          <div class="upcoming-booking">
            {#if itemTitle}
              <span class="upcoming-title" class:is-private={entry.private}>{itemTitle}</span>
            {/if}
            {#if itemTitle && itemOrganizer}
              <span class="upcoming-sep" aria-hidden="true">·</span>
            {/if}
            {#if itemOrganizer}
              <span class="upcoming-organizer">
                {#if !itemTitle}<Icon name="user" class="upcoming-org-icon" />{/if}
                <span>{itemOrganizer}</span>
              </span>
            {/if}
          </div>
        {/if}
        {#if slotDuration && hasPart('duration')}<span class="upcoming-duration">{slotDuration}</span>{/if}
      </li>
    {/each}
    <li class="upcoming-more" hidden></li>
  </ul>
{:else}
  <div class="upcoming-empty-box">
    <Icon name={status === 'Không xác định' ? 'warning' : 'calendar'} />
    <p class="upcoming-empty">{stale ? t('Không có lịch trong dữ liệu đã lưu', 'No meetings in saved data') : status === 'Không xác định' ? t('Không thể xác minh lịch', 'Schedule cannot be verified') : t('Không có lịch sắp tới', 'No upcoming meetings')}</p>
  </div>
{/if}

<style>
  :global(.block.widget-upcoming) {
    justify-content: flex-start;
    gap: 0.75rem;
  }
  .upcoming-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
  .kicker {
    font-size: calc(clamp(0.7rem, 2.6cqi, 0.82rem) * var(--w-font-scale, 1) * var(--p-heading-scale, 1));
    font-weight: 750;
    letter-spacing: calc(0.13em + var(--w-ls, 0) * 0.01em);
    color: var(--p-heading-fg, var(--ink-muted, #526277));
  }
  .upcoming-count {
    display: inline-grid;
    place-items: center;
    min-width: 1.5rem;
    height: 1.5rem;
    padding-inline: 0.4rem;
    border-radius: 9999px;
    background: var(--accent-soft, #eef2ff);
    border: 1px solid var(--accent-border, #c7d2fe);
    color: var(--p-count-fg, var(--accent-ink, #3730a3));
    font-size: calc(0.74rem * var(--w-font-scale, 1) * var(--p-count-scale, 1));
    font-weight: 700;
  }
  .upcoming-list {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    gap: 0.55rem;
  }
  .upcoming-item:global([hidden]), .upcoming-more:global([hidden]) { display: none; }
  .upcoming-more {
    font-size: calc(0.78rem * var(--w-font-scale, 1));
    color: var(--ink-muted, #526277);
  }
  .upcoming-item {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: 0.3rem 0.65rem;
    padding: clamp(0.55rem, 2.4cqi, 0.85rem) clamp(0.65rem, 2.6cqi, 0.95rem);
    border-radius: 0.75rem;
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
    min-width: 0;
  }
  .upcoming-time-wrap {
    grid-column: 1;
    grid-row: 1;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    min-width: 0;
  }
  .upcoming-duration {
    grid-column: 2;
    grid-row: 1;
    justify-self: end;
    padding: 0.2rem 0.55rem;
    border-radius: 9999px;
    background: rgba(255, 255, 255, 0.88);
    border: 1px solid rgba(15, 23, 42, 0.08);
    font-size: calc(clamp(0.68rem, 2.3cqi, 0.8rem) * var(--w-font-scale, 1) * var(--p-duration-scale, 1));
    font-weight: 650;
    font-variant-numeric: tabular-nums;
    color: var(--p-duration-fg, var(--ink-secondary, #334155));
    white-space: nowrap;
    flex-shrink: 0;
  }
  .upcoming-booking {
    grid-column: 1 / -1;
    grid-row: 2;
    display: flex;
    align-items: baseline;
    gap: 0.35rem;
    padding-left: 1.1rem;
    min-width: 0;
  }
  .upcoming-title {
    font-size: calc(clamp(0.78rem, 3cqi, 0.96rem) * var(--w-font-scale, 1) * var(--p-title-scale, 1));
    font-weight: 650;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-title-fg, var(--ink-primary, #0f172a));
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    flex: 0 1 auto;
    min-width: 0;
  }
  .upcoming-title.is-private {
    font-style: italic;
    font-weight: 550;
    opacity: 0.82;
  }
  .upcoming-sep {
    font-size: calc(0.78rem * var(--w-font-scale, 1));
    color: var(--ink-muted, #526277);
    opacity: 0.65;
    flex-shrink: 0;
  }
  .upcoming-organizer {
    display: inline-flex;
    align-items: center;
    gap: 0.28rem;
    font-size: calc(clamp(0.72rem, 2.5cqi, 0.86rem) * var(--w-font-scale, 1) * var(--p-organizer-scale, 1));
    font-weight: 500;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-organizer-fg, var(--ink-muted, #526277));
    min-width: 0;
    flex: 0 1 auto;
  }
  .upcoming-organizer span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  :global(.upcoming-org-icon) {
    width: 0.95em !important;
    height: 0.95em !important;
    flex-shrink: 0;
    opacity: 0.78;
  }
  @container (min-width: 440px) {
    .upcoming-item {
      grid-template-columns: minmax(clamp(9.5rem, 24cqi, 13rem), auto) minmax(0, 1fr) auto;
      gap: 0.5rem clamp(0.75rem, 2.2cqi, 1.35rem);
    }
    .upcoming-booking {
      grid-column: 2;
      grid-row: 1;
      padding-left: 0;
    }
    .upcoming-duration {
      grid-column: 3;
      grid-row: 1;
    }
    .upcoming-title {
      font-size: calc(clamp(0.84rem, 2.2cqi, 1.05rem) * var(--w-font-scale, 1) * var(--p-title-scale, 1));
    }
    .upcoming-organizer {
      font-size: calc(clamp(0.76rem, 1.8cqi, 0.92rem) * var(--w-font-scale, 1) * var(--p-organizer-scale, 1));
    }
  }
  .upcoming-item.is-next {
    background: linear-gradient(135deg, #f5f7ff 0%, #eef2ff 100%);
    border-color: var(--accent-border, #c7d2fe);
    box-shadow: 0 2px 10px -4px rgba(79, 70, 229, 0.16);
  }
  .upcoming-dot {
    width: 0.5rem;
    height: 0.5rem;
    border-radius: 50%;
    background: var(--border-strong, #cbd5e1);
    flex-shrink: 0;
  }
  .upcoming-item.is-next .upcoming-dot {
    background: var(--accent, #4f46e5);
    box-shadow: 0 0 0 3px rgba(79, 70, 229, 0.16);
  }
  .upcoming-range {
    display: block;
    font-size: calc(clamp(0.88rem, 3.6cqi, 1.12rem) * var(--w-font-scale, 1) * var(--p-time-scale, 1));
    font-weight: 700;
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    font-variant-numeric: tabular-nums;
    color: var(--p-time-fg, var(--w-fg, var(--ink-primary, #0f172a)));
    line-height: 1.2;
  }
  .upcoming-relative {
    display: block;
    margin-top: 0.14rem;
    font-size: calc(clamp(0.7rem, 2.4cqi, 0.82rem) * var(--w-font-scale, 1) * var(--p-relative-scale, 1));
    font-weight: 600;
    color: var(--p-relative-fg, var(--accent-ink, #3730a3));
  }
  .upcoming-empty-box {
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
  .upcoming-empty {
    margin: 0;
    font-size: calc(clamp(0.84rem, 2.8cqi, 0.96rem) * var(--w-font-scale, 1));
    font-weight: 500;
  }
  @container (max-width: 220px) {
    .upcoming-item { grid-template-columns: minmax(0, 1fr); }
    .upcoming-booking { flex-wrap: wrap; }
    .upcoming-duration { grid-column: 1; grid-row: 3; justify-self: start; }
    .upcoming-organizer { overflow-wrap: anywhere; }
  }
  :global(.block.has-custom-fg) .upcoming-title { color: var(--p-title-fg, var(--w-fg)); }
  :global(.block.has-custom-fg) .kicker { color: var(--p-heading-fg, color-mix(in srgb, var(--w-fg) 76%, transparent)); }
  :global(.block.has-custom-fg) .upcoming-sep,
  :global(.block.has-custom-fg) .upcoming-empty,
  :global(.block.has-custom-fg) .upcoming-empty-box {
    color: color-mix(in srgb, var(--w-fg) 76%, transparent);
  }
  :global(.block.has-custom-fg) .upcoming-organizer { color: var(--p-organizer-fg, color-mix(in srgb, var(--w-fg) 76%, transparent)); }
  :global(.block.has-custom-fg) .upcoming-duration {
    background: color-mix(in srgb, var(--w-fg) 10%, transparent);
    border-color: color-mix(in srgb, var(--w-fg) 18%, transparent);
    color: var(--p-duration-fg, var(--w-fg));
  }
  :global(.block.has-custom-fg) .upcoming-item,
  :global(.block.has-custom-fg) .upcoming-empty-box {
    background: color-mix(in srgb, var(--w-fg) 7%, transparent);
    border-color: color-mix(in srgb, var(--w-fg) 14%, transparent);
  }
  :global(.block.has-custom-fg) .upcoming-item.is-next {
    background: color-mix(in srgb, var(--w-accent, var(--w-fg)) 13%, transparent);
    border-color: color-mix(in srgb, var(--w-accent, var(--w-fg)) 32%, transparent);
  }
  :global(.block.has-custom-accent) .upcoming-relative { color: var(--p-relative-fg, var(--w-accent)); }
  :global(.block.has-custom-accent) .upcoming-count {
    background: color-mix(in srgb, var(--w-accent) 16%, transparent);
    border-color: color-mix(in srgb, var(--w-accent) 34%, transparent);
    color: var(--p-count-fg, var(--w-accent));
  }
  :global(.block.has-custom-accent) .upcoming-item.is-next .upcoming-dot {
    background: var(--w-accent);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--w-accent) 26%, transparent);
  }
  :global(.block.has-custom-align) .upcoming-head {
    width: 100%;
    justify-content: var(--w-items-x, space-between);
  }
  :global(.block.has-custom-align) .upcoming-booking {
    justify-content: var(--w-items-x, flex-start);
  }
  :global(.block.has-custom-align) .upcoming-list {
    width: 100%;
  }
  :global(.block.widget-upcoming.sublayout-reverse) .upcoming-head { order: 2; }
  :global(.block.widget-upcoming.sublayout-reverse) .upcoming-item { grid-template-columns: auto minmax(0, 1fr); }
  :global(.block.widget-upcoming.sublayout-reverse) .upcoming-duration { grid-column: 1; justify-self: start; }
  :global(.block.widget-upcoming.sublayout-reverse) .upcoming-time-wrap { grid-column: 2; flex-direction: row-reverse; justify-self: end; text-align: right; }
  :global(.block.widget-upcoming.sublayout-reverse) .upcoming-booking { padding-left: 0; padding-right: 1.1rem; justify-content: flex-end; }
  @container (min-width: 440px) {
    :global(.block.widget-upcoming.sublayout-reverse) .upcoming-item { grid-template-columns: auto minmax(0, 1fr) minmax(clamp(9.5rem, 24cqi, 13rem), auto); }
    :global(.block.widget-upcoming.sublayout-reverse) .upcoming-booking { grid-column: 2; grid-row: 1; padding-right: 0; }
    :global(.block.widget-upcoming.sublayout-reverse) .upcoming-time-wrap { grid-column: 3; }
  }
  :global(.block.widget-upcoming.sublayout-compact) .upcoming-list { gap: 0.35rem; }
  :global(.block.widget-upcoming.sublayout-compact) .upcoming-item { padding: 0.38rem 0.6rem; gap: 0.2rem 0.6rem; }
</style>
