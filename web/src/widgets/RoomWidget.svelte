<script>
  import Icon from '../Icon.svelte';
  import { translate } from '../i18n.js';

  let { block, roomData, language = 'vi' } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const hasPart = (part) => !block.hideParts?.includes(part);
  let roomName = $derived(roomData?.room || block.roomName || (block.roomId ? t('Phòng không khả dụng', 'Room unavailable') : t('Chưa chọn phòng', 'No room selected')));
  let roomLines = $derived(block.type === 'roomName' ? roomName.split(/\r\n|\r|\n/) : roomName.split(/\r\n|\r|\n/).filter(line => line.trim()));
</script>

{#if hasPart('eyebrow')}
  <div class="room-eyebrow tw:inline-flex tw:items-center tw:gap-[0.35rem] tw:font-[750]">
    <Icon name="rooms" class="tw:w-[0.95em] tw:h-[0.95em]" />
    <span>{block.type === 'roomName' && block.eyebrowLabel !== undefined ? block.eyebrowLabel : t('PHÒNG HỌP', 'MEETING ROOM')}</span>
  </div>
{/if}
<h1 class="room-name tw:font-extrabold tw:leading-[1.25] tw:m-0 tw:line-clamp-2" class:static-room-name={block.type === 'roomName'}>{#each roomLines as line, index (index)}<span class="language-segment" class:static-room-line={block.type === 'roomName'}>{line}{#if block.type !== 'roomName' && index < roomLines.length - 1}<span aria-hidden="true"> ·</span>{/if}</span> {/each}</h1>

<style>
  :global(.block.widget-roomName) {
    padding-left: clamp(1.15rem, 4cqi, 1.75rem);
    gap: 0.2rem;
  }
  :global(.canvas.fixed .block.widget-roomName:not(.no-accent-bar):not(.sublayout-reverse)) {
    padding-left: clamp(0.95rem, 2.6cqmin, 1.75rem);
  }
  :global(.block.widget-roomName::before) {
    content: '';
    position: absolute;
    left: 0.5rem;
    top: 0.65rem;
    bottom: 0.65rem;
    width: calc(4px * var(--p-accentBar-scale, 1));
    border-radius: 9999px;
    background: var(--p-accentBar-fg, var(--w-accent, var(--ink-muted, #526277)));
  }
  :global(.block.widget-roomName.no-accent-bar) {
    padding-left: clamp(0.85rem, 1.6vw, 1.45rem);
  }
  :global(.block.widget-roomName.no-accent-bar::before) { display: none; }
  :global(.block.widget-roomName.sublayout-reverse:not(.no-accent-bar)) {
    padding-left: clamp(0.85rem, 1.6vw, 1.45rem);
    padding-right: clamp(1.15rem, 4cqi, 1.75rem);
  }
  :global(.block.widget-roomName.sublayout-reverse::before) {
    left: auto;
    right: 0.5rem;
  }
  :global(.block.widget-roomName.sublayout-reverse) .room-name { order: -1; }
  :global(.block.widget-roomName.sublayout-compact) {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
  }
  :global(.block.widget-roomName.has-custom-fg) .room-eyebrow { color: var(--p-eyebrow-fg, color-mix(in srgb, var(--w-fg) 76%, transparent)); }
  :global(.block.widget-roomName.has-custom-accent) .room-eyebrow :global(.icon) { color: var(--p-eyebrow-fg, var(--w-accent)); }
  :global(.canvas.fixed) .room-name { font-size: calc(clamp(1.05rem, min(4.4cqi, 4.4cqh), 3rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1)); }
  :global(.block.widget-room) {
    padding-left: clamp(1.15rem, 4cqi, 1.75rem);
    gap: 0.2rem;
  }
  :global(.canvas.fixed .block.widget-room:not(.no-accent-bar):not(.sublayout-reverse)) {
    padding-left: clamp(0.95rem, 2.6cqmin, 1.75rem);
  }
  :global(.block.widget-room::before) {
    content: '';
    position: absolute;
    left: 0.5rem;
    top: 0.65rem;
    bottom: 0.65rem;
    width: calc(4px * var(--p-accentBar-scale, 1));
    border-radius: 9999px;
    background: var(--p-accentBar-fg, var(--ink-muted, #526277));
  }
  :global(.block.widget-room.available::before) { background: var(--p-accentBar-fg, var(--success, #059669)); }
  :global(.block.widget-room.busy-status::before) { background: var(--p-accentBar-fg, var(--danger, #e11d48)); }
  :global(.block.widget-room.unknown-status::before) { background: var(--p-accentBar-fg, #64748b); }
  :global(.block.has-custom-accent.widget-room::before) { background: var(--p-accentBar-fg, var(--w-accent)); }
  :global(.block.widget-room.no-accent-bar) {
    padding-left: clamp(0.85rem, 1.6vw, 1.45rem);
  }
  :global(.block.widget-room.no-accent-bar::before) {
    display: none;
  }
  :global(.block.widget-room.sublayout-reverse:not(.no-accent-bar)) {
    padding-left: clamp(0.85rem, 1.6vw, 1.45rem);
    padding-right: clamp(1.15rem, 4cqi, 1.75rem);
  }
  :global(.block.widget-room.sublayout-reverse::before) {
    left: auto;
    right: 0.5rem;
  }
  :global(.block.widget-room.sublayout-reverse) .room-name { order: -1; }
  :global(.block.widget-room.sublayout-compact) {
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
  }
  .room-eyebrow {
    font-size: calc(0.68rem * var(--w-font-scale, 1) * var(--p-eyebrow-scale, 1));
    letter-spacing: calc(0.13em + var(--w-ls, 0) * 0.01em);
    color: var(--p-eyebrow-fg, var(--ink-muted, #526277));
  }
  .room-eyebrow :global(.icon) {
    color: var(--p-eyebrow-fg, var(--accent, #4f46e5));
  }
  :global(.block.widget-room.available:not(.has-custom-accent)) .room-eyebrow :global(.icon) { color: var(--p-eyebrow-fg, var(--success, #059669)); }
  :global(.block.widget-room.busy-status:not(.has-custom-accent)) .room-eyebrow :global(.icon) { color: var(--p-eyebrow-fg, var(--danger, #e11d48)); }
  :global(.block.has-custom-fg) .room-eyebrow { color: var(--p-eyebrow-fg, color-mix(in srgb, var(--w-fg) 76%, transparent)); }
  :global(.block.has-custom-accent) .room-eyebrow :global(.icon) { color: var(--p-eyebrow-fg, var(--w-accent)); }
  .room-name {
    white-space: normal;
    overflow-wrap: anywhere;
    font-size: calc(clamp(1.25rem, 4.4cqi, 3rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1));
    letter-spacing: calc(-0.03em + var(--w-ls, 0) * 0.01em);
    color: var(--p-name-fg, var(--w-fg, var(--ink-primary, #0f172a)));
    line-clamp: 2;
  }
  .language-segment { display: inline-block; max-width: 100%; vertical-align: top; }
  .static-room-name .static-room-line { display: block; }
  :global(.canvas.fixed) .room-name {
    font-size: calc(clamp(1.05rem, min(4.4cqi, 4.4cqh), 3rem) * var(--w-font-scale, 1) * var(--p-name-scale, 1));
  }
</style>
