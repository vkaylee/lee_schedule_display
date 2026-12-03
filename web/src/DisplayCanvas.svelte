<script>
  import ClockWidget from './widgets/ClockWidget.svelte';
  import BrandingWidget from './widgets/BrandingWidget.svelte';
  import RoomWidget from './widgets/RoomWidget.svelte';
  import StatusWidget from './widgets/StatusWidget.svelte';
  import UpcomingWidget from './widgets/UpcomingWidget.svelte';
  import FooterWidget from './widgets/FooterWidget.svelte';
  import { WIDGET_DEFS } from './widgets/registry.js';
  import { displaySchedule } from './display-schedule.js';
  import { canvasScale, gridCell, gridForConfig, hexColorRe, moveBlock, resizeEdges, resolveStatusBlock } from './display-layout.js';
  import { translate } from './i18n.js';

  let { config, data, statuses = {}, zone = 'UTC', clock = new Date(), scheduleNow = null, language = 'vi', stale = false, editing = false, selected = '', zoomMode = 'width', zoom = 1, onmove = () => {}, onresize = () => {}, onselect = () => {}, oninspect = () => {} } = $props();

  const t = (vi, en) => translate(vi, en, language);
  let locale = $derived(language === 'en' ? 'en-US' : language === 'zh-CN' ? 'zh-CN' : 'vi-VN');
  let viewportWidth = $state(0), windowHeight = $state(0);
  let resizeStart = null;
  let dragging = $state(null);
  let dragOffset = { x: 0, y: 0 };
  let dragPreview = $state(null);
  let clipped = $state({});

  function warnClipping(node, blockKey) {
    if (!editing) return;
    let frame;
    const measure = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const overflow = node.scrollHeight > node.clientHeight + 1 || node.scrollWidth > node.clientWidth + 1 || [...node.querySelectorAll('.clock-zone, .clock-date, .branding-name, .room-name, .status-booking-title, .status-booking-organizer span, .upcoming-title, .upcoming-organizer span')].some(part => part.scrollWidth > part.clientWidth + 1 || part.scrollHeight > part.clientHeight + 1);
        if (Boolean(clipped[blockKey]) !== overflow) clipped = { ...clipped, [blockKey]: overflow };
      });
    };
    const resize = new ResizeObserver(measure);
    const mutation = new MutationObserver(measure);
    resize.observe(node);
    mutation.observe(node, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['style', 'hidden', 'class'] });
    document.fonts?.addEventListener('loadingdone', measure);
    measure();
    return { destroy() { resize.disconnect(); mutation.disconnect(); document.fonts?.removeEventListener('loadingdone', measure); cancelAnimationFrame(frame); } };
  }

  let grid = $derived(gridForConfig(config));
  let colCount = $derived(grid.cols);
  let rowCount = $derived(grid.rows);
  let scale = $derived(canvasScale(config.width, config.height, viewportWidth, editing ? Math.max(280, windowHeight * 0.7) : windowHeight, editing ? zoomMode : 'fit', editing ? zoom : 1));

  let labels = $derived(Object.fromEntries(Object.entries({ clock: ['Giờ và ngày', 'Clock & date'], branding: ['Tổ chức', 'Organization'], room: ['Tên phòng', 'Room name'], status: ['Trạng thái', 'Status'], upcoming: ['Lịch tiếp theo', 'Upcoming'], footer: ['Kết nối', 'Connection'], text: ['Chữ', 'Text'], rectangle: ['Hình chữ nhật', 'Rectangle'] }).map(([key, values]) => [key, t(...values)])));

  const key = block => block.id || block.type;
  const hasPart = (block, part) => !block.hideParts?.includes(part);
  const xMap = { left: 'flex-start', center: 'center', right: 'flex-end' };
  const yMap = { top: 'flex-start', center: 'center', bottom: 'flex-end' };
  function blockStyle(block) {
    const x = dragPreview?.key === key(block) ? dragPreview.x : block.x;
    const y = dragPreview?.key === key(block) ? dragPreview.y : block.y;
    const parts = [`grid-column:${x + 1} / span ${block.w}`, `grid-row:${y + 1} / span ${block.h}`];
    if (block.type === 'rectangle') {
      if (hexColorRe.test(block.color || '')) parts.push(`background:${block.color}`);
      return parts.join(';');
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
      return parts.join(';');
    }
    if (Number.isInteger(block.fontScale) && block.fontScale >= 60) parts.push(`--w-font-scale:${block.fontScale / 100}`);
    if (Number.isInteger(block.padding) && block.padding > 0) parts.push(`padding:${block.padding}px`);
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
    return parts.join(';');
  }

  function cellAt(canvas, clientX, clientY) {
    const rect = canvas.getBoundingClientRect();
    const style = getComputedStyle(canvas);
    const left = parseFloat(style.paddingLeft), right = parseFloat(style.paddingRight);
    const top = parseFloat(style.paddingTop), bottom = parseFloat(style.paddingBottom);
    const columnGap = parseFloat(style.columnGap), rowGap = parseFloat(style.rowGap);
    const factor = rect.width / canvas.offsetWidth || 1;
    return { x: gridCell((clientX - rect.left) / factor, 0, canvas.offsetWidth, left, right, columnGap, colCount), y: gridCell((clientY - rect.top) / factor, 0, canvas.offsetHeight, top, bottom, rowGap, rowCount) };
  }
  function startDrag(event, block) {
    const cell = cellAt(event.currentTarget.parentElement, event.clientX, event.clientY);
    onselect(key(block));
    dragging = { key:key(block), block:{ ...block } };
    dragOffset = { x: cell.x - block.x, y: cell.y - block.y };
    dragPreview = { key:key(block), ...moveBlock(block, 0, 0, rowCount, colCount) };
    event.dataTransfer.setData('text/plain', key(block));
    event.dataTransfer.effectAllowed = 'move';
  }
  function previewDrag(event) {
    event.preventDefault();
    if (!editing || !dragging) return;
    const cell = cellAt(event.currentTarget, event.clientX, event.clientY);
    dragPreview = { key:dragging.key, ...moveBlock(dragging.block, cell.x - dragOffset.x - dragging.block.x, cell.y - dragOffset.y - dragging.block.y, rowCount, colCount) };
  }
  function drop(event) {
    previewDrag(event);
    if (dragging && dragPreview) onmove(dragging.key, dragPreview.x, dragPreview.y);
    dragging = null;
    dragPreview = null;
  }
  function cancelDrag() {
    dragging = null;
    dragPreview = null;
  }
  function startResize(event, block, edges) {
    if (!event.isPrimary || event.button !== 0 || resizeStart) return;
    event.preventDefault();
    event.stopPropagation();
    onselect(key(block));
    const canvas = event.currentTarget.closest('.canvas');
    resizeStart = { block: { ...block }, canvas, edges, cell:cellAt(canvas, event.clientX, event.clientY), pointer:event.pointerId };
    event.currentTarget.setPointerCapture(event.pointerId);
  }
  function updateResize(event) {
    if (!resizeStart || event.pointerId !== resizeStart.pointer) return;
    const { block, canvas, edges, cell } = resizeStart;
    const end = cellAt(canvas, event.clientX, event.clientY);
    onresize(key(block), resizeEdges(block, edges, end.x - cell.x, end.y - cell.y, rowCount, colCount));
  }
  function finishResize(event) {
    if (!resizeStart || event.pointerId !== resizeStart.pointer) return;
    updateResize(event);
    resizeStart = null;
  }
  function cancelResize() {
    if (!resizeStart) return;
    const { block } = resizeStart;
    resizeStart = null;
    onresize(key(block), { x:block.x, y:block.y, w:block.w, h:block.h });
  }
  function handleKeyNudge(event, block) {
    if (!editing) return;
    if (event.key === 'F2' || (event.key === 'Enter' && event.shiftKey)) {
      event.preventDefault();
      const rect = event.currentTarget.getBoundingClientRect();
      onselect(key(block));
      oninspect(key(block), { x: rect.right, y: rect.bottom });
      return;
    }
    const deltas = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
    const delta = deltas[event.key];
    if (!delta) return;
    event.preventDefault();
    const [dx, dy] = delta;
    if (event.shiftKey) {
      const edges = `${dx < 0 ? 'w' : dx > 0 ? 'e' : ''}${dy < 0 ? 'n' : dy > 0 ? 's' : ''}`;
      onresize(key(block), resizeEdges(block, edges, dx, dy, rowCount, colCount));
    } else {
      const moved = moveBlock(block, dx, dy, rowCount, colCount);
      onmove(key(block), moved.x, moved.y);
    }
  }
  function openInspect(event, block) {
    if (!editing) return;
    event.preventDefault();
    event.stopPropagation();
    const k = key(block);
    onselect(k);
    if (event.type === 'click') {
      const rect = event.currentTarget.getBoundingClientRect();
      oninspect(k, { x: rect.left, y: rect.bottom + 6 });
    } else {
      oninspect(k, { x: event.clientX, y: event.clientY });
    }
  }
</script>
<svelte:window bind:innerHeight={windowHeight} onkeydown={(event) => { if (event.key === 'Escape' && resizeStart) { event.preventDefault(); cancelResize(); } }} onblur={cancelResize} />
<div class="viewport" class:fixed={!!config.width} class:editing bind:clientWidth={viewportWidth}>
<div class="canvas-size" style={config.width ? `width:${config.width * scale}px;height:${config.height * scale}px` : ''}>
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="canvas" class:editing class:fixed={!!config.width} style={`--cols:${colCount};--rows:${rowCount};${config.width ? `width:${config.width}px;height:${config.height}px;transform:scale(${scale});` : ''}`} ondragover={previewDrag} ondrop={drop}>
  {#each config.blocks as block (key(block))}
    {@const roomData = data?.rooms?.[block.roomId]}
    {@const status = statuses[block.roomId] || 'Không xác định'}
    {@const effectiveBlock = resolveStatusBlock(block, status)}
    {@const statusText = ({ 'Không xác định':t('Không xác định', 'Unknown'), 'Đang họp':t('Đang họp', 'In meeting'), 'Trống':t('Trống', 'Available') }[status] || status)}
    {@const schedule = displaySchedule(roomData?.entries || [], scheduleNow ?? (stale ? data?.now : 0), stale ? null : roomData?.valid_until)}
    {#if editing && dragPreview?.key === key(block) && (dragPreview.x !== dragging.block.x || dragPreview.y !== dragging.block.y)}<div class="drag-origin" aria-hidden="true" style={`grid-column:${dragging.block.x + 1} / span ${block.w};grid-row:${dragging.block.y + 1} / span ${block.h}`}></div>{/if}
    <section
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
      class:no-accent-bar={block.type === 'room' && !hasPart(block, 'accentBar')}
      class:is-selected={editing && selected === key(block)}
      class:drag-preview={dragPreview?.key === key(block)}
      style={blockStyle(effectiveBlock)}
      draggable={editing}
      use:warnClipping={key(block)}
      ondragstart={(event) => startDrag(event, block)}
      ondragend={cancelDrag}
      onpointerdown={() => { if (editing) onselect(key(block)); }}
      oncontextmenu={(event) => openInspect(event, block)}
      ondblclick={(event) => openInspect(event, block)}
    >
      {#if editing}
        <div class="block-actions">
          <button type="button" class="block-label" onkeydown={(event) => handleKeyNudge(event, block)} onclick={() => onselect(key(block))}>{labels[block.type]}</button>
          {#if clipped[key(block)]}<span class="clip-warning" role="status" aria-label={t('Nội dung có thể bị cắt; hãy tăng kích thước widget.', 'Content may be clipped; increase widget size.')} title={t('Nội dung có thể bị cắt; hãy tăng kích thước widget.', 'Content may be clipped; increase widget size.')}>!</span>{/if}
          <button type="button" class="block-inspect-btn" aria-label={`${t('Thuộc tính', 'Properties')}: ${labels[block.type]}`} title={t('Nhấp phải hoặc bấm để chỉnh thuộc tính', 'Right-click or click to edit properties')} onclick={(event) => openInspect(event, block)}>⚙</button>
        </div>
      {/if}

      {#if block.type === 'clock'}
        <ClockWidget {block} {clock} {zone} {locale} />
      {:else if block.type === 'branding'}
        <BrandingWidget {block} {language} />
      {:else if block.type === 'room'}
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

      {#if editing}
        {#each ['n','s','e','w','ne','nw','se','sw'] as edge (edge)}
          <span class="resize {edge}" aria-hidden="true" onpointerdown={(event) => startResize(event, block, edge)} onpointermove={updateResize} onpointerup={finishResize} onpointercancel={cancelResize} onlostpointercapture={cancelResize}></span>
        {/each}
      {/if}
    </section>
  {/each}
</div>
</div>
</div>
<style>
  .viewport.editing {
    background: var(--display-stage-bg, #e2e8f0);
    border: 1px solid var(--display-stage-border, #cbd5e1);
    border-radius: var(--radius-md, 0.7rem);
    padding: 0.5rem;
  }
  .viewport.editing.fixed { overflow-x: auto; }
  .canvas-size { position: relative; }
  .viewport:not(.fixed) .canvas-size { width: 100%; }

  .editing .resize { position: absolute; z-index: 3; touch-action: none; min-width: 0; min-height: 0; }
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

  .editing .block.is-selected .resize.ne::after,
  .editing .block.is-selected .resize.nw::after,
  .editing .block.is-selected .resize.se::after,
  .editing .block.is-selected .resize.sw::after {
    content: '';
    position: absolute;
    width: 7px;
    height: 7px;
    border-radius: 2px;
    background: #ffffff;
    border: 2px solid var(--focus-ring, #2563eb);
  }
  .editing .block.is-selected .resize.nw::after { top: 2px; left: 2px; }
  .editing .block.is-selected .resize.ne::after { top: 2px; right: 2px; }
  .editing .block.is-selected .resize.se::after { bottom: 2px; right: 2px; }
  .editing .block.is-selected .resize.sw::after { bottom: 2px; left: 2px; }

  .viewport.fixed:not(.editing) { overflow: hidden; }
  .viewport.fixed:not(.editing) .canvas-size { margin-left: auto; }
  .canvas.fixed {
    box-sizing: border-box;
    min-height: 0;
    transform-origin: top left;
    grid-template-rows: repeat(var(--rows), minmax(0, 1fr));
    container-type: size;
    padding: clamp(0.65rem, 2cqmin, 1.5rem);
    gap: clamp(0.4rem, 1.1cqmin, 0.85rem);
  }
  .canvas.fixed .block {
    min-height: 0;
    padding: clamp(0.45rem, 1.8cqmin, 1.35rem);
  }

  .canvas {
    display: grid;
    grid-template-columns: repeat(var(--cols, 12), minmax(0, 1fr));
    grid-template-rows: repeat(var(--rows), minmax(4.5rem, 1fr));
    gap: 0.85rem;
    background:
      radial-gradient(circle at 12% 10%, rgba(79, 70, 229, 0.08), transparent 44%),
      radial-gradient(circle at 88% 88%, rgba(14, 165, 233, 0.07), transparent 48%),
      var(--display-canvas-bg, #f1f5f9);
    padding: clamp(0.85rem, 1.6vw, 1.5rem);
    color: var(--ink-primary, #0f172a);
    font-family: var(--font-sans, system-ui, sans-serif);
    min-height: 100vh;
    min-height: 100dvh;
  }
  .canvas.editing {
    min-height: 28rem;
    border-radius: 0.5rem;
    background-image:
      linear-gradient(to right, rgba(15, 23, 42, 0.05) 1px, transparent 1px),
      linear-gradient(to bottom, rgba(15, 23, 42, 0.05) 1px, transparent 1px);
    background-size: calc(100% / var(--cols, 12)) calc(100% / var(--rows));
  }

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
  .canvas .block.text.has-custom-bg {
    border-radius: 0.55rem;
  }
  .editing .block.text {
    pointer-events: auto;
    border: 1px dashed rgba(51, 65, 85, 0.3);
    border-radius: 0.45rem;
  }

  .editing .block { cursor: grab; }
  .editing .block:hover { border-color: rgba(79, 70, 229, 0.4); }
  .editing .block.is-selected {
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
  .block-inspect-btn {
    padding: 0.16rem 0.42rem !important;
  }
  .block-label:hover:not(:disabled),
  .block-inspect-btn:hover:not(:disabled) {
    background: #ffffff !important;
    border-color: var(--accent, #4f46e5) !important;
    color: var(--accent-ink, #3730a3) !important;
  }
  .editing .block.is-selected .block-label,
  .editing .block.is-selected .block-label:hover:not(:disabled) {
    background: var(--focus-ring, #2563eb) !important;
    color: var(--ink-on-accent, #ffffff) !important;
    border-color: var(--focus-ring, #2563eb) !important;
  }
  .editing .block.is-selected .block-inspect-btn,
  .editing .block.is-selected .block-inspect-btn:hover:not(:disabled) {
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

  .canvas .block.has-custom-bg {
    background: var(--w-bg);
    border-color: color-mix(in srgb, var(--w-fg, #0f172a) 14%, transparent);
  }
  .canvas .block.has-custom-fg {
    color: var(--w-fg);
  }
  .canvas .block.has-custom-align {
    align-items: var(--w-items-x, stretch);
  }
  .canvas .block.has-custom-valign {
    justify-content: var(--w-items-y, center);
  }

  @media (max-width: 600px) {
    .canvas { padding: 0.5rem; gap: 0.4rem; grid-template-rows: repeat(var(--rows), minmax(3.2rem, 1fr)); }
    .block { padding: 0.6rem; border-radius: 0.8rem; }
  }

  @media (prefers-reduced-motion: reduce) {
    .block {
      animation: none !important;
      transition: none !important;
    }
  }
</style>
