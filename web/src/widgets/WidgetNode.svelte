<script>
  import WidgetNode from './WidgetNode.svelte';
  import PresenceWidget from './PresenceWidget.svelte';
  import ClockWidget from './ClockWidget.svelte';
  import BrandingWidget from './BrandingWidget.svelte';
  import RoomWidget from './RoomWidget.svelte';
  import StatusWidget from './StatusWidget.svelte';
  import UpcomingWidget from './UpcomingWidget.svelte';
  import FooterWidget from './FooterWidget.svelte';
  import { WIDGET_DEFS } from './registry.js';
  import { displaySchedule } from '../display-schedule.js';
  import { hexColorRe, resolveStatusBlock, previewScenarios, spacingStyle } from '../display-layout.js';
  import { translate } from '../i18n.js';
  let { block, onclipping = () => {}, parentGrid, cols, rows, data, statuses, statusPreview = null, previewScenario = 'busy', previewOpen = false, onpreview = () => {}, zone, clock, scheduleNow, language, stale, editing, overlayControls = false, renderingPreview = false, selected, fixed, labels, dragging, dragPreview, onselect, startDrag, startTouchDrag, moveTouchDrag, finishTouchDrag, cancelTouchDrag, cancelDrag, previewDrag, drop, startResize, updateResize, finishResize, cancelResize, handleKeyNudge, openInspect } = $props();
  let hasSpacing = $derived(block.spacing?.padding !== undefined || block.spacing?.margin !== undefined);
  let childGrid = $state();
  let clipped = $state({});
  let locale = $derived(language === 'en' ? 'en-US' : language === 'zh-CN' ? 'zh-CN' : 'vi-VN');
  const t = (vi, en) => translate(vi, en, language);
  const key = block => block.id || block.type;
  function warnClipping(node, blockKey) {
    if (!editing) return;
    let frame;
    const measure = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const allocation = node.parentElement;
        const style = getComputedStyle(node);
        const allocationClipped = allocation?.classList.contains('spaced') && (node.offsetWidth + parseFloat(style.marginLeft) + parseFloat(style.marginRight) > allocation.clientWidth + 1 || node.offsetHeight + parseFloat(style.marginTop) + parseFloat(style.marginBottom) > allocation.clientHeight + 1);
        const overflow = allocationClipped || node.scrollHeight > node.clientHeight + 1 || node.scrollWidth > node.clientWidth + 1 || [...node.querySelectorAll('.presence-more:not([hidden])')].length > 0 || [...node.querySelectorAll('.clock-zone, .clock-date, .branding-name, .room-name, .status-booking-title, .status-booking-organizer span, .upcoming-title, .upcoming-organizer span, .presence-name')].some(part => part.scrollWidth > part.clientWidth + 1 || part.scrollHeight > part.clientHeight + 1);
        if (Boolean(clipped[blockKey]) !== overflow) {
          clipped = { ...clipped, [blockKey]: overflow };
          onclipping(blockKey, overflow, block.type);
        }
      });
    };
    const resize = new ResizeObserver(measure);
    const mutation = new MutationObserver(measure);
    resize.observe(node);
    if (node.parentElement?.classList.contains('spaced')) resize.observe(node.parentElement);
    mutation.observe(node, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['style', 'hidden', 'class'] });
    document.fonts?.addEventListener('loadingdone', measure);
    measure();
    return { destroy() { resize.disconnect(); mutation.disconnect(); document.fonts?.removeEventListener('loadingdone', measure); cancelAnimationFrame(frame); onclipping(blockKey, false, block.type); } };
  }

  const hasPart = (block, part) => !block.hideParts?.includes(part);
  const xMap = { left: 'flex-start', center: 'center', right: 'flex-end' };
  const yMap = { top: 'flex-start', center: 'center', bottom: 'flex-end' };
  function allocationStyle(block) {
    const x = dragPreview?.key === key(block) ? dragPreview.x : block.x;
    const y = dragPreview?.key === key(block) ? dragPreview.y : block.y;
    return `grid-column:${x + 1} / span ${block.w};grid-row:${y + 1} / span ${block.h}`;
  }
  function blockStyle(block) {
    const x = dragPreview?.key === key(block) ? dragPreview.x : block.x;
    const y = dragPreview?.key === key(block) ? dragPreview.y : block.y;
    const parts = [`grid-column:${x + 1} / span ${block.w}`, `grid-row:${y + 1} / span ${block.h}`];
    if (block.type === 'rectangle') {
      if (hexColorRe.test(block.color || '')) parts.push(`background:${block.color}`);
      return [...parts, spacingStyle(block.spacing)].filter(Boolean).join(';');
    }
    if (hexColorRe.test(block.bgColor || '')) parts.push(`--w-bg:${block.bgColor}`);
    if (hexColorRe.test(block.textColor || '')) parts.push(`--w-fg:${block.textColor}`);
    if (hexColorRe.test(block.accentColor || '')) parts.push(`--w-accent:${block.accentColor}`);
    if (Number.isInteger(block.letterSpacing)) parts.push(`--w-ls:${block.letterSpacing}`);
    if (block.type === 'text') {
      parts.push(`padding:${Number.isInteger(block.padding) ? block.padding : 16}px`);
      parts.push(`margin:${Number.isInteger(block.margin) ? block.margin : 0}px`);
      parts.push(`justify-content:${yMap[block.valign] || 'center'}`);
      parts.push(`align-items:${xMap[block.align] || 'flex-start'}`);
      parts.push(`text-align:${block.align || 'left'}`);
      parts.push(`font-size:${Number.isInteger(block.fontSize) && block.fontSize >= 8 ? block.fontSize : 24}px`);
      return [...parts, spacingStyle(block.spacing)].filter(Boolean).join(';');
    }
    if (Number.isInteger(block.fontScale) && block.fontScale >= 60) parts.push(`--w-font-scale:${block.fontScale / 100}`);
    if (Number.isInteger(block.padding) && (block.padding > 0 || block.type === 'container')) parts.push(`padding:${block.padding}px`);
    if (block.align) { parts.push(`text-align:${block.align}`); parts.push(`--w-items-x:${xMap[block.align] || 'flex-start'}`); }
    if (block.valign) parts.push(`--w-items-y:${yMap[block.valign] || 'center'}`);
    if (block.partStyles) {
      for (const { id: part } of WIDGET_DEFS[block.type]?.parts || []) {
        const ps = block.partStyles[part];
        if (!ps) continue;
        if (hexColorRe.test(ps.textColor || '')) parts.push(`--p-${part}-fg:${ps.textColor}`);
        if (Number.isInteger(ps.fontScale) && ps.fontScale >= 60 && ps.fontScale <= 250) parts.push(`--p-${part}-scale:${ps.fontScale / 100}`);
      }
    }
    return [...parts, spacingStyle(block.spacing)].filter(Boolean).join(';');
  }

</script>
{#if block}
  {@const roomData = data?.rooms?.[block.roomId]}
    {@const preview = (editing || renderingPreview) && block.type === 'status' && selected === key(block) && statusPreview?.key === key(block) ? statusPreview : null}
    {@const status = preview?.status || statuses[block.roomId] || 'Không xác định'}
    {@const effectiveBlock = resolveStatusBlock(block, status)}
    {@const statusText = ({ 'Không xác định':t('Không xác định', 'Unknown'), 'Đang họp':t('Đang họp', 'In meeting'), 'Trống':t('Trống', 'Available') }[status] || status)}
    {@const schedule = displaySchedule(preview?.entries || roomData?.entries || [], scheduleNow ?? (stale ? data?.now : 0), stale ? null : roomData?.valid_until)}
    {#if editing && dragPreview?.key === key(block) && (dragPreview.x !== dragging.block.x || dragPreview.y !== dragging.block.y)}<div class="drag-origin" aria-hidden="true" style={`grid-column:${dragging.block.x + 1} / span ${block.w};grid-row:${dragging.block.y + 1} / span ${block.h}`}></div>{/if}
    <!-- ponytail: clip spacing to its grid allocation; no wrapper for legacy nodes. -->
    <div class="allocation tw:contents" class:spaced={hasSpacing} class:selected={editing && selected === key(block)} style={hasSpacing ? allocationStyle(block) : undefined}>
    <!-- Keyboard actions are available on the label button. -->
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <section
      class:editing
      class:fixed
      class="block widget-{block.type} {block.type} sublayout-{block.subLayout || 'default'}"
      data-block-key={key(block)}
      class:available={(block.type === 'status' || block.type === 'room') && status === 'Trống'}
      class:busy-status={(block.type === 'status' || block.type === 'room') && status === 'Đang họp'}
      class:unknown-status={(block.type === 'status' || block.type === 'room') && status === 'Không xác định'}
      class:has-custom-bg={block.type !== 'rectangle' && hexColorRe.test(block.bgColor || '')}
      class:has-custom-fg={block.type !== 'rectangle' && hexColorRe.test(block.textColor || '')}
      class:has-custom-accent={block.type !== 'rectangle' && hexColorRe.test(block.accentColor || '')}
      class:has-custom-align={block.type !== 'text' && Boolean(block.align)}
      class:has-custom-valign={block.type !== 'text' && Boolean(block.valign)}
      class:no-accent-bar={(block.type === 'room' || block.type === 'roomName') && !hasPart(block, 'accentBar')}
      class:is-selected={editing && selected === key(block)}
      class:drag-preview={dragPreview?.key === key(block)}
      style={blockStyle(effectiveBlock)}
      draggable={editing}
      use:warnClipping={key(block)}
      ondragstart={(event) => startDrag(event, block, parentGrid, cols, rows)}
      ondragend={cancelDrag}
      onpointerdown={(event) => { event.stopPropagation(); if (editing) onselect(key(block)); }}
      oncontextmenu={(event) => openInspect(event, block)}
      ondblclick={(event) => openInspect(event, block)}
    >
      {#if editing && !overlayControls && selected === key(block)}
        <div class="block-actions">
          <button type="button" class="block-label" onpointerdown={(event) => startTouchDrag(event, block, parentGrid, cols, rows)} onpointermove={moveTouchDrag} onpointerup={finishTouchDrag} onpointercancel={cancelTouchDrag} onlostpointercapture={cancelTouchDrag} onkeydown={(event) => handleKeyNudge(event, block, cols, rows)} onclick={(event) => { event.stopPropagation(); onselect(key(block)); }}>{labels[block.type]}</button>
          {#if block.type === 'status' && selected === key(block)}
            <button type="button" class="block-preview-btn" aria-haspopup="dialog" aria-expanded={previewOpen} onpointerdown={(event) => event.stopPropagation()} onclick={(event) => { event.stopPropagation(); onpreview(key(block), event.currentTarget); }}>{t('Xem thử:', 'Preview:')} {t(...previewScenarios[previewScenario])} ▾</button>
          {/if}
          {#if clipped[key(block)]}<span class="clip-warning" role="status" aria-label={t('Nội dung có thể bị cắt; hãy tăng kích thước widget.', 'Content may be clipped; increase widget size.')} title={t('Nội dung có thể bị cắt; hãy tăng kích thước widget.', 'Content may be clipped; increase widget size.')}>!</span>{/if}
          <button type="button" class="block-inspect-btn" aria-label={`${t('Thuộc tính', 'Properties')}: ${labels[block.type]}`} title={t('Nhấp phải hoặc bấm để chỉnh thuộc tính', 'Right-click or click to edit properties')} onclick={(event) => openInspect(event, block)}>⚙</button>
        </div>
      {/if}

      {#if block.type === 'presence'}
        <PresenceWidget {block} presence={data?.presence} {clock} {zone} {language} {stale} />
      {:else if block.type === 'clock'}
        <ClockWidget {block} {clock} {zone} {locale} />
      {:else if block.type === 'branding'}
        <BrandingWidget {block} {language} />
      {:else if block.type === 'room' || block.type === 'roomName'}
        <RoomWidget {block} {roomData} {language} />
      {:else if block.type === 'status'}
        <StatusWidget block={effectiveBlock} {status} {statusText} {schedule} {scheduleNow} {zone} {locale} {language} />
      {:else if block.type === 'upcoming'}
        <UpcomingWidget {block} {status} {schedule} {scheduleNow} {zone} {locale} {language} {stale} snapshotNow={data?.now} />
      {:else if block.type === 'text'}
        <span>{block.text}</span>
      {:else if block.type === 'footer'}
        <FooterWidget {block} data={stale ? null : data} {zone} {language} />
      {/if}

      {#if block.type === 'container'}
        <!-- Drop target; keyboard movement uses the label button. -->
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="child-grid tw:grid tw:gap-[4px] tw:w-full tw:h-full tw:min-w-0 tw:min-h-0 tw:overflow-hidden" bind:this={childGrid} style={`--child-cols:${block.cols};--child-rows:${block.rows}`} ondragover={previewDrag} ondrop={drop}>
          {#each block.children || [] as child (key(child))}
            <WidgetNode block={child} {onclipping} parentGrid={childGrid} cols={block.cols} rows={block.rows} {data} {statuses} {statusPreview} {previewScenario} {previewOpen} {onpreview} {zone} {clock} {scheduleNow} {language} {stale} {editing} {overlayControls} {renderingPreview} {selected} {fixed} {labels} {dragging} {dragPreview} {onselect} {startDrag} {startTouchDrag} {moveTouchDrag} {finishTouchDrag} {cancelTouchDrag} {cancelDrag} {previewDrag} {drop} {startResize} {updateResize} {finishResize} {cancelResize} {handleKeyNudge} {openInspect} />
          {/each}
        </div>
      {/if}

      {#if editing && !overlayControls && selected === key(block)}
        {#each ['n','s','e','w','ne','nw','se','sw'] as edge (edge)}
          <span class="resize {edge}" aria-hidden="true" onpointerdown={(event) => startResize(event, block, edge, parentGrid, cols, rows)} onpointermove={updateResize} onpointerup={finishResize} onpointercancel={cancelResize} onlostpointercapture={cancelResize}></span>
        {/each}
      {/if}
    </section>
    </div>

{/if}
<style>
  .allocation.spaced { display: grid; min-width: 0; min-height: 0; overflow: hidden; grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(0, 1fr); }
  .allocation.spaced.selected { outline: 2.5px solid var(--focus-ring, #2563eb); outline-offset: 2px; z-index: 2; }
  .allocation.spaced > .block { grid-column: 1 !important; grid-row: 1 !important; box-sizing: border-box; }
  .block.editing .resize { position: absolute; z-index: 3; touch-action: none; min-width: 0; min-height: 0; }
  .resize.n, .resize.s { height: 12px; left: 12px; right: 12px; cursor: ns-resize; }
  .resize.n { top: 0; bottom: auto; }
  .resize.s { bottom: 0; }
  .resize.e, .resize.w { width: 12px; top: 12px; bottom: 12px; cursor: ew-resize; }
  .resize.e { right: 0; }
  .resize.w { left: 0; right: auto; }
  .resize.ne, .resize.nw, .resize.se, .resize.sw { width: 16px; height: 16px; }
  .resize.ne { top: 0; right: 0; bottom: auto; cursor: nesw-resize; }
  .resize.nw { top: 0; left: 0; bottom: auto; right: auto; cursor: nwse-resize; }
  .resize.se { bottom: 0; right: 0; cursor: nwse-resize; }
  .resize.sw { bottom: 0; left: 0; right: auto; cursor: nesw-resize; }

  .block.editing.is-selected > .resize.ne::after,
  .block.editing.is-selected > .resize.nw::after,
  .block.editing.is-selected > .resize.se::after,
  .block.editing.is-selected > .resize.sw::after {
    content: '';
    position: absolute;
    width: 7px;
    height: 7px;
    border-radius: 2px;
    background: #ffffff;
    border: 2px solid var(--focus-ring, #2563eb);
  }
  .block.editing.is-selected > .resize.nw::after { top: 2px; left: 2px; }
  .block.editing.is-selected > .resize.ne::after { top: 2px; right: 2px; }
  .block.editing.is-selected > .resize.se::after { bottom: 2px; right: 2px; }
  .block.editing.is-selected > .resize.sw::after { bottom: 2px; left: 2px; }

  .block.fixed { min-height: 0; padding: clamp(0.45rem, 1.8cqmin, 1.35rem); }
  /* Base Widget Card */
  .block {
    position: relative;
    min-width: 0;
    min-height: 0;
    container-type: inline-size;
    overflow: hidden;
    background: linear-gradient(180deg, #ffffff 0%, #fcfdff 100%);
    border: 1px solid rgba(15, 23, 42, 0.08);
    border-radius: 1rem;
    padding: clamp(0.85rem, 1.6vw, 1.45rem);
    display: flex;
    flex-direction: column;
    justify-content: center;
    box-shadow:
      inset 0 1px 0 rgba(255, 255, 255, 0.95),
      0 1px 2px rgba(15, 23, 42, 0.04),
      0 12px 28px -12px rgba(15, 23, 42, 0.1);
    transition: border-color var(--duration-fast, 140ms) var(--ease-out, ease), box-shadow var(--duration-fast, 140ms) var(--ease-out, ease);
  }

  .block.rectangle {
    box-shadow: inset 0 0 0 1px rgba(15, 23, 42, 0.06), 0 4px 14px -6px rgba(15, 23, 42, 0.08);
    border-color: transparent;
  }

  .block.text {
    background: transparent;
    border-color: transparent;
    border-radius: 0;
    pointer-events: none;
    box-shadow: none;
    white-space: pre-wrap;
    overflow-wrap: break-word;
    line-height: 1.25;
    letter-spacing: calc(-0.01em + var(--w-ls, 0) * 0.01em);
  }
  .block.text.has-custom-bg {
    border-radius: 0.55rem;
  }
  .block.editing.text {
    pointer-events: auto;
    border: 1px dashed rgba(51, 65, 85, 0.3);
    border-radius: 0.45rem;
  }

  .block.editing { cursor: grab; }
  .block.editing:hover { border-color: rgba(79, 70, 229, 0.4); }
  .block.editing.is-selected {
    outline: 2.5px solid var(--focus-ring, #2563eb);
    outline-offset: 2px;
    z-index: 2;
  }

  .block-actions {
    position: absolute;
    top: 0.42rem;
    right: 0.95rem;
    z-index: 4;
    display: inline-flex;
    align-items: center;
    gap: 0.22rem;
  }
  .clip-warning {
    display: inline-grid;
    place-items: center;
    width: 1.2rem;
    height: 1.2rem;
    border-radius: 50%;
    background: #92400e;
    color: #fff;
    font-weight: 800;
    font-size: 0.75rem;
  }
  .block-label { touch-action: none; }
  .block-label,
  .block-inspect-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-height: 0 !important;
    padding: 0.16rem 0.5rem !important;
    border: 1px solid rgba(15, 23, 42, 0.12) !important;
    border-radius: 9999px !important;
    background: rgba(255, 255, 255, 0.92) !important;
    backdrop-filter: blur(6px);
    color: var(--ink-secondary, #334155) !important;
    font-size: 0.68rem !important;
    font-weight: 700 !important;
    letter-spacing: 0.02em;
    line-height: 1.2;
    cursor: pointer;
    box-shadow: 0 1px 3px rgba(15, 23, 42, 0.08);
  }
  .block-preview-btn {
    min-height: 32px;
    max-width: 240px;
    padding: 0.25rem 0.5rem;
    border-radius: 9999px;
    font-size: 0.75rem;
    white-space: normal;
  }
  .block-inspect-btn {
    padding: 0.16rem 0.42rem !important;
  }
  .block-label:hover:not(:disabled),
  .block-inspect-btn:hover:not(:disabled) {
    background: #ffffff !important;
    border-color: var(--accent, #4f46e5) !important;
    color: var(--accent-ink, #3730a3) !important;
  }
  .block.editing.is-selected > .block-actions .block-label,
  .block.editing.is-selected > .block-actions .block-label:hover:not(:disabled) {
    background: var(--focus-ring, #2563eb) !important;
    color: var(--ink-on-accent, #ffffff) !important;
    border-color: var(--focus-ring, #2563eb) !important;
  }
  .block.editing.is-selected > .block-actions .block-inspect-btn,
  .block.editing.is-selected > .block-actions .block-inspect-btn:hover:not(:disabled) {
    background: #ffffff !important;
    border-color: var(--focus-ring, #2563eb) !important;
    color: var(--focus-ring, #2563eb) !important;
  }

  .drag-origin {
    z-index: 0;
    border: 2px dashed var(--ink-secondary, #334155);
    border-radius: 1rem;
    background: repeating-linear-gradient(135deg, rgba(51, 65, 85, 0.1) 0 8px, transparent 8px 16px);
    pointer-events: none;
  }
  .drag-preview {
    z-index: 3;
    outline: 3px solid var(--accent, #4f46e5);
    outline-offset: 2px;
    opacity: 0.88;
    cursor: grabbing !important;
  }

  .block.has-custom-bg {
    background: var(--w-bg);
    border-color: color-mix(in srgb, var(--w-fg, #0f172a) 14%, transparent);
  }
  .block.has-custom-fg {
    color: var(--w-fg);
  }
  .block.has-custom-align {
    align-items: var(--w-items-x, stretch);
  }
  .block.has-custom-valign {
    justify-content: var(--w-items-y, center);
  }

  @media (max-width: 600px) {
    .block { padding: 0.6rem; border-radius: 0.8rem; }
  }

  @media (prefers-reduced-motion: reduce) {
    .block {
      animation: none !important;
      transition: none !important;
    }
  }

  .child-grid { --w-bg: initial; --w-fg: initial; --w-accent: initial; --w-ls: initial; --w-font-scale: initial; --w-items-x: initial; --w-items-y: initial; grid-template-columns: repeat(var(--child-cols), minmax(0, 1fr)); grid-template-rows: repeat(var(--child-rows), minmax(0, 1fr)); }
  .block.container { padding: 0; }
</style>
