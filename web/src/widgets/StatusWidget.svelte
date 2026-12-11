<script>
  import Icon from '../Icon.svelte';
  import { formatDuration, meetingProgress } from '../display-schedule.js';
  import { translate } from '../i18n.js';

  let { block, status = 'Không xác định', statusText = '', schedule, scheduleNow = null, zone = 'UTC', locale = 'vi-VN', language = 'vi' } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
  const entryTitle = (entry) => (!entry || !hasPart('title')) ? '' : (entry.private ? t('Cuộc họp riêng tư', 'Private meeting') : (entry.title || ''));
  const entryOrganizer = (entry) => (!entry || entry.private || !hasPart('organizer')) ? '' : (entry.organizer || '');
  const languageLines = (value) => value.split(/\r\n|\r|\n/).filter(line => line.trim());
  const time = (seconds) => new Date(seconds * 1000).toLocaleTimeString(locale, { timeZone: zone, hour: '2-digit', minute: '2-digit' });
  let progress = $derived(status === 'Đang họp' && scheduleNow !== null ? meetingProgress(schedule.current, scheduleNow) : 0);
</script>

{#if hasPart('pill')}
  <div class="status-top tw:flex tw:items-center tw:justify-between">
    <span class="status-pill tw:inline-flex tw:items-center tw:gap-[0.45rem] tw:py-[0.28rem] tw:px-[0.7rem] tw:rounded-full tw:font-[750] tw:tracking-[0.11em]">
      <span class="status-beacon tw:w-[0.5rem] tw:h-[0.5rem] tw:rounded-full tw:shrink-0" aria-hidden="true"></span>
      <span>{t('HIỆN TẠI', 'CURRENT')}</span>
    </span>
  </div>
{/if}
<div class="status-main tw:flex tw:items-center tw:gap-[clamp(0.6rem,2.2cqi,1.15rem)] tw:min-w-0 tw:my-auto">
  {#if hasPart('icon')}
    <Icon name={status === 'Trống' ? 'check-circle' : status === 'Đang họp' ? 'clock' : 'warning'} class="widget-status-icon" />
  {/if}
  <strong class="state tw:font-[850] tw:leading-[1.02]" class:available={status === 'Trống'} class:busy={status === 'Đang họp'}>{statusText}</strong>
</div>
{#if status !== 'Không xác định' && scheduleNow !== null}
  {#if status === 'Đang họp' && schedule.current}
    {@const currentTitle = entryTitle(schedule.current)}
    {@const currentOrganizer = entryOrganizer(schedule.current)}
    {@const rem = formatDuration(schedule.current.ends - scheduleNow, language)}
    {#if currentTitle || currentOrganizer}
      <div class="status-booking tw:grid tw:gap-[0.28rem] tw:min-w-0 tw:mb-auto">
        {#if currentTitle}
          <p class={`status-booking-title tw:m-0 tw:font-[750] tw:leading-[1.25] tw:line-clamp-2 ${schedule.current.private ? 'is-private tw:italic tw:opacity-[0.85]' : ''}`.trim()}>{#each languageLines(currentTitle) as line, index (index)}<span class="language-segment">{line}{#if index < languageLines(currentTitle).length - 1}<span aria-hidden="true"> ·</span>{/if}</span> {/each}</p>
        {/if}
        {#if currentOrganizer}
          <p class="status-booking-organizer tw:m-0 tw:inline-flex tw:items-center tw:gap-[0.35rem] tw:min-w-0 tw:font-semibold">
            <Icon name="user" class="status-org-icon tw:w-[0.95em] tw:h-[0.95em] tw:opacity-[0.78]" />
            <span class="tw:truncate">{currentOrganizer}</span>
          </p>
        {/if}
      </div>
    {/if}
    {#if hasPart('until') || (hasPart('remaining') && rem) || hasPart('progress')}
      <div class="status-meta tw:grid tw:gap-[0.55rem] tw:pt-[0.65rem] tw:border-0 tw:border-t tw:border-solid tw:border-[rgba(15,23,42,0.08)]">
        {#if hasPart('until') || (hasPart('remaining') && rem)}
          <div class="status-window tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-y-[0.4rem] tw:gap-x-[0.75rem]">
            {#if hasPart('until')}<p class="status-until tw:m-0 tw:font-bold tw:tabular-nums">{t('Đến', 'Until')} {time(schedule.current.ends)}</p>{/if}
            {#if hasPart('remaining') && rem}<span class="status-remaining tw:py-[0.22rem] tw:px-[0.65rem] tw:rounded-full tw:font-bold tw:tabular-nums">{t('Còn', 'Remaining')} {rem}</span>{/if}
          </div>
        {/if}
        {#if hasPart('progress')}
          <div class="status-progress tw:rounded-full tw:overflow-hidden" aria-hidden="true">
            <span class="status-progress-fill tw:block tw:h-full tw:rounded-full" style={`width:${Math.round(progress * 100)}%`}></span>
          </div>
        {/if}
      </div>
    {/if}
  {:else if status === 'Trống' && schedule.upcoming.length}
    {@const nextEntry = schedule.upcoming[0]}
    {@const nextTitle = entryTitle(nextEntry)}
    {@const nextOrganizer = entryOrganizer(nextEntry)}
    {@const rem = formatDuration(nextEntry.starts - scheduleNow, language)}
    {#if hasPart('kicker') || nextTitle || nextOrganizer}
      <div class="status-booking status-next tw:grid tw:gap-[0.28rem] tw:min-w-0 tw:mb-auto">
        {#if hasPart('kicker')}
          <span class="status-booking-kicker tw:font-[750] tw:uppercase">{t('Sắp tới', 'Up next')}</span>
        {/if}
        {#if nextTitle}
          <p class={`status-booking-title tw:m-0 tw:font-[750] tw:leading-[1.25] tw:line-clamp-2 ${nextEntry.private ? 'is-private tw:italic tw:opacity-[0.85]' : ''}`.trim()}>{#each languageLines(nextTitle) as line, index (index)}<span class="language-segment">{line}{#if index < languageLines(nextTitle).length - 1}<span aria-hidden="true"> ·</span>{/if}</span> {/each}</p>
        {/if}
        {#if nextOrganizer}
          <p class="status-booking-organizer tw:m-0 tw:inline-flex tw:items-center tw:gap-[0.35rem] tw:min-w-0 tw:font-semibold">
            <Icon name="user" class="status-org-icon tw:w-[0.95em] tw:h-[0.95em] tw:opacity-[0.78]" />
            <span class="tw:truncate">{nextOrganizer}</span>
          </p>
        {/if}
      </div>
    {/if}
    {#if hasPart('until') || (hasPart('remaining') && rem)}
      <div class="status-meta tw:grid tw:gap-[0.55rem] tw:pt-[0.65rem] tw:border-0 tw:border-t tw:border-solid tw:border-[rgba(15,23,42,0.08)]">
        <div class="status-window tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-y-[0.4rem] tw:gap-x-[0.75rem]">
          {#if hasPart('until')}<p class="status-until tw:m-0 tw:font-bold tw:tabular-nums">{t('Trống đến', 'Free until')} {time(nextEntry.starts)}</p>{/if}
          {#if hasPart('remaining') && rem}<span class="status-remaining tw:py-[0.22rem] tw:px-[0.65rem] tw:rounded-full tw:font-bold tw:tabular-nums">{t('Còn', 'Remaining')} {rem}</span>{/if}
        </div>
      </div>
    {/if}
  {:else if status === 'Trống' && hasPart('emptyMessage')}
    <p class="status-note tw:m-0 tw:pt-[0.55rem] tw:border-0 tw:border-t tw:border-solid tw:border-[rgba(15,23,42,0.08)] tw:font-semibold" style="--note-fg:var(--p-emptyMessage-fg);--note-scale:var(--p-emptyMessage-scale, 1)">{t('Không có lịch kế tiếp', 'No upcoming meetings')}</p>
  {/if}
{:else if status === 'Không xác định' && hasPart('unknownMessage')}
  <p class="status-note tw:m-0 tw:pt-[0.55rem] tw:border-0 tw:border-t tw:border-solid tw:border-[rgba(15,23,42,0.08)] tw:font-semibold" style="--note-fg:var(--p-unknownMessage-fg);--note-scale:var(--p-unknownMessage-scale, 1)">{t('Đang chờ xác minh trạng thái', 'Awaiting server verification')}</p>
{/if}

<style>
  :global(.block.widget-status) {
    justify-content: space-between;
    gap: 0.85rem;
  }
  :global(.block.widget-status.available:not(.has-custom-bg)) {
    background:
      radial-gradient(circle at 92% 14%, rgba(16, 185, 129, 0.16), transparent 52%),
      linear-gradient(145deg, #f0fdf7 0%, #d1fae5 100%);
    border-color: var(--display-avail-border, #86efac);
  }
  :global(.block.widget-status.busy-status:not(.has-custom-bg)) {
    background:
      radial-gradient(circle at 92% 14%, rgba(225, 29, 72, 0.14), transparent 52%),
      linear-gradient(145deg, #fff5f7 0%, #ffe4e6 100%);
    border-color: var(--display-busy-border, #fda4af);
  }
  :global(.block.widget-status.unknown-status:not(.has-custom-bg)) {
    background:
      radial-gradient(circle at 92% 14%, rgba(71, 85, 105, 0.09), transparent 52%),
      linear-gradient(145deg, #f8fafc 0%, #e2e8f0 100%);
    border-color: var(--display-unknown-border, #cbd5e1);
  }
  .status-pill {
    background: rgba(255, 255, 255, 0.78);
    border: 1px solid rgba(15, 23, 42, 0.08);
    font-size: calc(0.72rem * var(--w-font-scale, 1) * var(--p-pill-scale, 1));
    color: var(--p-pill-fg, var(--ink-secondary, #334155));
  }
  .status-beacon {
    background: #64748b;
  }
  :global(.block.widget-status.available) .status-beacon {
    background: #10b981;
    box-shadow: 0 0 0 3px rgba(16, 185, 129, 0.22);
    animation: widget-pulse 2.4s ease-in-out infinite;
  }
  :global(.block.widget-status.busy-status) .status-beacon {
    background: #f43f5e;
    box-shadow: 0 0 0 3px rgba(244, 63, 94, 0.22);
    animation: widget-pulse 2.4s ease-in-out infinite;
  }
  @keyframes widget-pulse {
    0%, 100% { transform: scale(1); opacity: 1; }
    50% { transform: scale(1.18); opacity: 0.75; }
  }
  .status-main:has(+ .status-booking) {
    margin-bottom: 0;
  }
  .status-booking-kicker {
    font-size: calc(clamp(0.64rem, 2.2cqi, 0.78rem) * var(--w-font-scale, 1) * var(--p-kicker-scale, 1));
    letter-spacing: calc(0.11em + var(--w-ls, 0) * 0.01em);
    color: var(--p-kicker-fg, var(--accent, #4f46e5));
  }
  :global(.block.widget-status.available:not(.has-custom-fg)) .status-booking-kicker {
    color: var(--p-kicker-fg, var(--success-hover, #047857));
  }
  .status-booking-title {
    white-space: normal;
    overflow-wrap: anywhere;
    font-size: calc(clamp(0.98rem, 4.4cqi, 1.75rem) * var(--w-font-scale, 1) * var(--p-title-scale, 1));
    letter-spacing: calc(-0.02em + var(--w-ls, 0) * 0.01em);
    color: var(--p-title-fg, var(--ink-primary, #0f172a));
    line-clamp: 2;
  }
  .language-segment { display: inline-block; max-width: 100%; vertical-align: top; }
  .status-booking-organizer {
    font-size: calc(clamp(0.78rem, 2.8cqi, 1.05rem) * var(--w-font-scale, 1) * var(--p-organizer-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-organizer-fg, var(--ink-secondary, #334155));
  }
  :global(.widget-status-icon) {
    width: calc(clamp(1.8rem, 8.5cqi, 3.6rem) * var(--p-icon-scale, 1)) !important;
    height: calc(clamp(1.8rem, 8.5cqi, 3.6rem) * var(--p-icon-scale, 1)) !important;
    color: var(--p-icon-fg, var(--display-unknown-ink, #475569));
  }
  :global(.block.widget-status.available:not(.has-custom-accent)) :global(.widget-status-icon) { color: var(--p-icon-fg, var(--display-avail-ink, #065f46)); }
  :global(.block.widget-status.busy-status:not(.has-custom-accent)) :global(.widget-status-icon) { color: var(--p-icon-fg, var(--display-busy-ink, #9f1239)); }
  .state {
    font-size: calc(clamp(1.75rem, 10.5cqi, 4.6rem) * var(--w-font-scale, 1) * var(--p-state-scale, 1));
    letter-spacing: calc(-0.04em + var(--w-ls, 0) * 0.01em);
    color: var(--p-state-fg, var(--display-unknown-ink, #475569));
  }
  .state.available { color: var(--p-state-fg, var(--display-avail-ink, #065f46)); }
  .state.busy { color: var(--p-state-fg, var(--display-busy-ink, #9f1239)); }
  .status-until {
    font-size: calc(clamp(0.9rem, 3.6cqi, 1.25rem) * var(--w-font-scale, 1) * var(--p-until-scale, 1));
    letter-spacing: calc(var(--w-ls, 0) * 0.01em);
    color: var(--p-until-fg, var(--ink-primary, #0f172a));
  }
  .status-remaining {
    background: rgba(255, 255, 255, 0.82);
    border: 1px solid rgba(15, 23, 42, 0.08);
    font-size: calc(clamp(0.74rem, 2.4cqi, 0.9rem) * var(--w-font-scale, 1) * var(--p-remaining-scale, 1));
    color: var(--p-remaining-fg, var(--ink-secondary, #334155));
  }
  .status-progress {
    height: calc(6px * var(--p-progress-scale, 1));
    background: color-mix(in srgb, var(--p-progress-fg, #e11d48) 15%, transparent);
  }
  .status-progress-fill {
    background: var(--p-progress-fg, linear-gradient(90deg, #f43f5e, #e11d48));
    transition: width 350ms ease;
  }
  .status-note {
    font-size: calc(clamp(0.82rem, 2.8cqi, 1rem) * var(--w-font-scale, 1) * var(--note-scale, 1));
    color: var(--note-fg, var(--ink-secondary, #334155));
  }
  :global(.canvas.fixed) .state {
    font-size: calc(clamp(1.5rem, min(10.5cqi, 7cqh), 4.6rem) * var(--w-font-scale, 1) * var(--p-state-scale, 1));
  }
  :global(.canvas.fixed) .status-booking-title {
    font-size: calc(clamp(0.88rem, min(4.2cqi, 3.1cqh), 1.75rem) * var(--w-font-scale, 1) * var(--p-title-scale, 1));
  }
  :global(.canvas.fixed) .status-booking-organizer {
    font-size: calc(clamp(0.72rem, min(2.6cqi, 2cqh), 1.05rem) * var(--w-font-scale, 1) * var(--p-organizer-scale, 1));
  }
  :global(.block.has-custom-fg) .state { color: var(--p-state-fg, var(--w-fg)); }
  :global(.block.has-custom-fg) .status-booking-title { color: var(--p-title-fg, var(--w-fg)); }
  :global(.block.has-custom-fg) .status-until { color: var(--p-until-fg, var(--w-fg)); }
  :global(.block.has-custom-fg) .status-booking-kicker { color: var(--p-kicker-fg, color-mix(in srgb, var(--w-fg) 76%, transparent)); }
  :global(.block.has-custom-fg) .status-booking-organizer { color: var(--p-organizer-fg, color-mix(in srgb, var(--w-fg) 76%, transparent)); }
  :global(.block.has-custom-fg) .status-note {
    color: var(--note-fg, color-mix(in srgb, var(--w-fg) 76%, transparent));
    border-color: color-mix(in srgb, var(--w-fg) 16%, transparent);
  }
  :global(.block.has-custom-fg) .status-meta {
    border-color: color-mix(in srgb, var(--w-fg) 16%, transparent);
  }
  :global(.block.has-custom-fg) .status-pill,
  :global(.block.has-custom-fg) .status-remaining {
    background: color-mix(in srgb, var(--w-fg) 10%, transparent);
    border-color: color-mix(in srgb, var(--w-fg) 18%, transparent);
  }
  :global(.block.has-custom-fg) .status-pill { color: var(--p-pill-fg, var(--w-fg)); }
  :global(.block.has-custom-fg) .status-remaining { color: var(--p-remaining-fg, var(--w-fg)); }
  :global(.block.has-custom-accent) :global(.widget-status-icon) { color: var(--p-icon-fg, var(--w-accent)); }
  :global(.block.has-custom-accent) .status-progress-fill { background: var(--p-progress-fg, var(--w-accent)); }
  :global(.block.has-custom-accent) .status-progress {
    background: color-mix(in srgb, var(--p-progress-fg, var(--w-accent)) 18%, transparent);
  }
  :global(.block.has-custom-accent) .status-beacon {
    background: var(--w-accent);
    box-shadow: 0 0 0 3px color-mix(in srgb, var(--w-accent) 26%, transparent);
  }
  :global(.block.has-custom-align) .status-top,
  :global(.block.has-custom-align) .status-main,
  :global(.block.has-custom-align) .status-window {
    width: 100%;
    justify-content: var(--w-items-x, space-between);
  }
  :global(.block.has-custom-align) .status-booking {
    width: 100%;
    justify-items: var(--w-items-x, stretch);
  }
  :global(.block.has-custom-align) .status-booking-organizer {
    justify-content: var(--w-items-x, flex-start);
  }
  :global(.block.has-custom-align) .status-meta {
    width: 100%;
  }
  :global(.block.widget-status.sublayout-reverse) .status-meta,
  :global(.block.widget-status.sublayout-reverse) .status-note {
    order: -1;
    border-top: 0;
    border-bottom: 1px solid rgba(15, 23, 42, 0.08);
    padding-top: 0;
    padding-bottom: 0.55rem;
  }
  :global(.block.has-custom-fg.widget-status.sublayout-reverse) .status-meta,
  :global(.block.has-custom-fg.widget-status.sublayout-reverse) .status-note {
    border-bottom-color: color-mix(in srgb, var(--w-fg) 16%, transparent);
  }
  :global(.block.widget-status.sublayout-reverse) .status-top { order: 2; }
  :global(.block.widget-status.sublayout-compact) { gap: 0.4rem; }
  :global(.block.widget-status.sublayout-compact) .status-booking-title {
    -webkit-line-clamp: 1;
    line-clamp: 1;
  }
  :global(.block.widget-status.sublayout-compact) .status-meta { padding-top: 0.35rem; gap: 0.35rem; }
  @media (prefers-reduced-motion: reduce) {
    .status-beacon, .status-progress-fill {
      animation: none !important;
      transition: none !important;
    }
  }
</style>
