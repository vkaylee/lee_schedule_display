<script>
  import Icon from '../Icon.svelte';
  import { fittingUpcomingCount, formatDuration, formatScheduleDateTime } from '../display-schedule.js';
  import { translate } from '../i18n.js';

  let { block, status = 'Không xác định', schedule, scheduleNow = null, zone = 'UTC', locale = 'vi-VN', language = 'vi', stale = false, snapshotNow = null } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
  const entryTitle = (entry) => (!entry || !hasPart('title')) ? '' : (entry.private ? t('Cuộc họp riêng tư', 'Private meeting') : (entry.title || ''));
  const entryOrganizer = (entry) => (!entry || entry.private || !hasPart('organizer')) ? '' : (entry.organizer || '');
  const languageLines = (value) => value.split(/\r\n|\r|\n/).filter(line => line.trim());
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

<div class="upcoming-head tw:flex tw:items-center tw:justify-between tw:gap-[0.5rem]">
  <span class="kicker tw:font-[750]">{stale ? t('LỊCH ĐÃ LƯU', 'SAVED SCHEDULE') : t('LỊCH TIẾP THEO', 'UPCOMING')}</span>
  {#if hasPart('count') && (stale || status !== 'Không xác định') && displayNow !== null && visibleEntries.length}
    <span class="upcoming-count mono tw:inline-grid tw:place-items-center tw:min-w-[1.5rem] tw:h-[1.5rem] tw:px-[0.4rem] tw:rounded-full tw:font-bold">{visibleEntries.length}</span>
  {/if}
</div>
{#if (stale || status !== 'Không xác định') && displayNow !== null && visibleEntries.length}
  <ul class="upcoming-list tw:m-0 tw:p-0 tw:list-none tw:grid tw:gap-[0.55rem]" use:fitUpcoming={{ entries: visibleEntries, block, scheduleNow: displayNow, more: t('lịch khác', 'more meetings') }}>
    {#each visibleEntries as entry, index (`${entry.starts}-${entry.ends}-${index}`)}
      {@const untilStart = index === 0 && !stale ? formatDuration(entry.starts - displayNow, language) : ''}
      {@const startTime = scheduleTime(entry.starts, displayNow)}
      {@const endTime = scheduleTime(entry.ends, entry.starts)}
      {@const slotDuration = formatDuration(entry.ends - entry.starts, language)}
      {@const itemTitle = entryTitle(entry)}
      {@const itemOrganizer = entryOrganizer(entry)}
      <li class="upcoming-item tw:grid tw:items-center tw:gap-y-[0.3rem] tw:gap-x-[0.65rem] tw:py-[clamp(0.55rem,2.4cqi,0.85rem)] tw:px-[clamp(0.65rem,2.6cqi,0.95rem)] tw:rounded-[0.75rem] tw:min-w-0" class:is-next={!stale && index === 0}>
        <div class="upcoming-time-wrap tw:col-start-1 tw:row-start-1 tw:flex tw:items-center tw:gap-[0.6rem] tw:min-w-0">
          <span class="upcoming-dot tw:w-[0.5rem] tw:h-[0.5rem] tw:rounded-full tw:shrink-0" aria-hidden="true"></span>
          <div>
            <strong class="upcoming-range tw:block tw:font-bold tw:tabular-nums tw:leading-[1.2]">{startTime} – {endTime}</strong>
            {#if !stale && index === 0 && hasPart('relative')}
              <span class="upcoming-relative tw:block tw:mt-[0.14rem] tw:font-semibold">{untilStart ? `${t('Kế tiếp', 'Next')} · ${t('Sau', 'In')} ${untilStart}` : t('Kế tiếp', 'Next')}</span>
            {/if}
          </div>
        </div>
        {#if itemTitle || itemOrganizer}
          <div class="upcoming-booking tw:col-span-full tw:row-start-2 tw:flex tw:items-baseline tw:gap-[0.35rem] tw:pl-[1.1rem] tw:min-w-0">
            {#if itemTitle}
              <span class={`upcoming-title tw:flex-[0_1_auto] tw:min-w-0 ${entry.private ? 'is-private tw:italic tw:font-[550] tw:opacity-[0.82]' : 'tw:font-[650]'}`}>{#each languageLines(itemTitle) as line, index (index)}<span class="language-segment">{line}{#if index < languageLines(itemTitle).length - 1}<span aria-hidden="true"> ·</span>{/if}</span> {/each}</span>
            {/if}
            {#if itemTitle && itemOrganizer}
              <span class="upcoming-sep tw:opacity-[0.65] tw:shrink-0" aria-hidden="true">·</span>
            {/if}
            {#if itemOrganizer}
              <span class="upcoming-organizer tw:inline-flex tw:items-center tw:gap-[0.28rem] tw:font-medium tw:min-w-0 tw:flex-[0_1_auto]">
                {#if !itemTitle}<Icon name="user" class="upcoming-org-icon tw:w-[0.95em] tw:h-[0.95em] tw:opacity-[0.78]" />{/if}
                <span class="tw:truncate">{itemOrganizer}</span>
              </span>
            {/if}
          </div>
        {/if}
        {#if slotDuration && hasPart('duration')}<span class="upcoming-duration tw:col-start-2 tw:row-start-1 tw:[justify-self:end] tw:py-[0.2rem] tw:px-[0.55rem] tw:rounded-full tw:font-[650] tw:tabular-nums tw:whitespace-nowrap tw:shrink-0">{slotDuration}</span>{/if}
      </li>
    {/each}
    <li class="upcoming-more" hidden></li>
  </ul>
{:else}
  <div class="upcoming-empty-box tw:flex-1 tw:flex tw:flex-col tw:items-center tw:justify-center tw:gap-[0.45rem] tw:p-[1rem] tw:rounded-[0.75rem] tw:text-center">
    <Icon name={status === 'Không xác định' ? 'warning' : 'calendar'} />
    <p class="upcoming-empty tw:m-0 tw:font-medium">{stale ? t('Không có lịch trong dữ liệu đã lưu', 'No meetings in saved data') : status === 'Không xác định' ? t('Không thể xác minh lịch', 'Schedule cannot be verified') : t('Không có lịch sắp tới', 'No upcoming meetings')}</p>
  </div>
{/if}

<style>
  :global(.block.widget-upcoming) {
    justify-content: flex-start;
    gap: 0.75rem;
  }
  .kicker {
    font-size: calc(clamp(0.7rem, 2.6cqi, 0.82rem) * var(--w-font-scale, 1) * var(--p-heading-scale, 1));
    letter-spacing: calc(0.13em + var(--w-ls, 0) * 0.01em);
    color: var(--p-heading-fg, var(--ink-muted, #526277));
  }
  .upcoming-count {
    background: var(--accent-soft, #eef2ff);
    border: 1px solid var(--accent-border, #c7d2fe);
    color: var(--p-count-fg, var(--accent-ink, #3730a3));
    font-size: calc(0.74rem * var(--w-font-scale, 1) * var(--p-count-scale, 1));
  }
  .upcoming-item:global([hidden]), .upcoming-more:global([hidden]) { display: none; }
  .upcoming-more {
    font-size: calc(0.78rem * var(--w-font-scale, 1));
    color: var(--ink-muted, #526277);
  }
  .upcoming-item {
    grid-template-columns: minmax(0, 1fr) auto;
    background: var(--bg-subtle, #f1f5f9);
    border: 1px solid var(--border-subtle, #e2e8f0);
  }
  .upcoming-duration {
    background: rgba(255, 255, 255, 0.88);
    border: 1px solid rgba(15, 23, 42, 0.08);
    font-size: calc(clamp(0.68rem, 2.3cqi, 0.8rem) * var(--w-font-scale, 1) * var(--p-duration-scale, 1));
    color: var(--p-duration-fg, var(--ink-secondary, #334155));
  }
  .upcoming-title {
    white-space: normal;
    overflow-wrap: anywhere;
    font-size: calc(clamp(0.78rem, 3cqi, 0.96rem) * var(--w-font-scale, 1) * var(--p-title-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-title-fg, var(--ink-primary, #0f172a));
  }
  .language-segment { display: inline-block; max-width: 100%; vertical-align: top; }
  .upcoming-sep {
    font-size: calc(0.78rem * var(--w-font-scale, 1));
    color: var(--ink-muted, #526277);
  }
  .upcoming-organizer {
    font-size: calc(clamp(0.72rem, 2.5cqi, 0.86rem) * var(--w-font-scale, 1) * var(--p-organizer-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-organizer-fg, var(--ink-muted, #526277));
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
    background: var(--border-strong, #cbd5e1);
  }
  .upcoming-item.is-next .upcoming-dot {
    background: var(--accent, #4f46e5);
    box-shadow: 0 0 0 3px rgba(79, 70, 229, 0.16);
  }
  .upcoming-range {
    font-size: calc(clamp(0.88rem, 3.6cqi, 1.12rem) * var(--w-font-scale, 1) * var(--p-time-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-time-fg, var(--w-fg, var(--ink-primary, #0f172a)));
  }
  .upcoming-relative {
    font-size: calc(clamp(0.7rem, 2.4cqi, 0.82rem) * var(--w-font-scale, 1) * var(--p-relative-scale, 1));
    color: var(--p-relative-fg, var(--accent-ink, #3730a3));
  }
  .upcoming-empty-box {
    border: 1px dashed var(--border-strong, #cbd5e1);
    background: var(--bg-subtle, #f1f5f9);
    color: var(--ink-muted, #526277);
  }
  .upcoming-empty {
    font-size: calc(clamp(0.84rem, 2.8cqi, 0.96rem) * var(--w-font-scale, 1));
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
