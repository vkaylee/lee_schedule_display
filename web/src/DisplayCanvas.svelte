<script>
  import WidgetNode from './widgets/WidgetNode.svelte';
  import { canvasScale, gridCell, gridForConfig, moveBlock, resizeEdges, spacingEdges, spacingStyle } from './display-layout.js';
  import { translate } from './i18n.js';
  import { WIDGET_DEFS } from './widgets/registry.js';

  let { config, data, statuses = {}, statusPreview = null, previewScenario = 'busy', previewOpen = false, onpreview = () => {}, zone = 'UTC', clock = new Date(), scheduleNow = null, language = 'vi', stale = false, editing = false, selected = '', zoomMode = 'width', zoom = 1, onmove = () => {}, onresize = () => {}, onselect = () => {}, oninspect = () => {} } = $props();

  const t = (vi, en) => translate(vi, en, language);
  let viewportWidth = $state(0), windowHeight = $state(0);
  let resizeStart = null;
  let dragging = $state(null);
  let dragOffset = { x: 0, y: 0 };
  let dragPreview = $state(null);
  let canvas = $state();

  let grid = $derived(gridForConfig(config));
  let colCount = $derived(grid.cols);
  let rowCount = $derived(grid.rows);
  let scale = $derived(canvasScale(config.width, config.height, viewportWidth, editing ? Math.max(280, windowHeight * 0.7) : windowHeight, editing ? zoomMode : 'fit', editing ? zoom : 1));

  let screenMargin = $derived(config.spacing?.margin ?? (config.spacing?.padding !== undefined ? 0 : undefined));
  let marginEdges = $derived(spacingEdges(screenMargin));
  let labels = $derived(Object.fromEntries(Object.entries(WIDGET_DEFS).map(([key, def]) => [key, t(...def.label)])));

  let screenClipped = $state(false);
  let clippedWidgets = $state({});
  let clippingCount = $derived(Object.keys(clippedWidgets).length);
  function inspectClipped(id, event) {
    onselect(id);
    const rect = event.currentTarget.getBoundingClientRect();
    oninspect(id, { x: rect.right, y: rect.bottom });
  }
  const setScreenClipped = value => screenClipped = value;
  function reportClipping(id, clipped, type) {
    if (Boolean(clippedWidgets[id]) === clipped) return;
    const next = { ...clippedWidgets };
    if (clipped) next[id] = type;
    else delete next[id];
    clippedWidgets = next;
  }
  function warnScreenClipping(node) {
    if (!editing) return;
    let frame;
    const parent = node.parentElement;
    const measure = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const style = getComputedStyle(node);
        const horizontal = parseFloat(style.paddingLeft) + parseFloat(style.paddingRight);
        const vertical = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom);
        setScreenClipped(parent.scrollWidth > parent.clientWidth + 1 || parent.scrollHeight > parent.clientHeight + 1 || horizontal >= node.clientWidth || vertical >= node.clientHeight);
      });
    };
    const resize = new ResizeObserver(measure);
    const mutation = new MutationObserver(measure);
    resize.observe(node);
    resize.observe(parent);
    mutation.observe(node, { attributes: true, attributeFilter: ["style", "class"] });
    mutation.observe(parent, { attributes: true, attributeFilter: ["style", "class"] });
    measure();
    return { destroy() { resize.disconnect(); mutation.disconnect(); cancelAnimationFrame(frame); } };
  }
  const key = block => block.id || block.type;
  function cellAt(canvas, clientX, clientY, cols, rows) {
    const rect = canvas.getBoundingClientRect();
    const style = getComputedStyle(canvas);
    const left = parseFloat(style.paddingLeft), right = parseFloat(style.paddingRight);
    const top = parseFloat(style.paddingTop), bottom = parseFloat(style.paddingBottom);
    const columnGap = parseFloat(style.columnGap), rowGap = parseFloat(style.rowGap);
    const factor = rect.width / canvas.offsetWidth || 1;
    return { x: gridCell((clientX - rect.left) / factor, 0, canvas.offsetWidth, left, right, columnGap, cols), y: gridCell((clientY - rect.top) / factor, 0, canvas.offsetHeight, top, bottom, rowGap, rows) };
  }
  function startDrag(event, block, canvas, cols, rows) {
    event.stopPropagation();
    const cell = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    onselect(key(block));
    dragging = { key:key(block), block:{ ...block }, canvas, cols, rows };
    dragOffset = { x: cell.x - block.x, y: cell.y - block.y };
    dragPreview = { key:key(block), ...moveBlock(block, 0, 0, rows, cols) };
    event.dataTransfer.setData('text/plain', key(block));
    event.dataTransfer.effectAllowed = 'move';
  }
  function startTouchDrag(event, block, canvas, cols, rows) {
    if (event.pointerType !== 'touch' || !event.isPrimary || dragging) return;
    event.stopPropagation();
    const cell = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    onselect(key(block));
    dragging = { key:key(block), block:{ ...block }, canvas, cols, rows, pointer:event.pointerId };
    dragOffset = { x:cell.x - block.x, y:cell.y - block.y };
    dragPreview = { key:key(block), ...moveBlock(block, 0, 0, rows, cols) };
    event.currentTarget.setPointerCapture(event.pointerId);
  }
  function moveTouchDrag(event) {
    if (dragging?.pointer !== event.pointerId) return;
    event.stopPropagation();
    const { canvas, cols, rows, block } = dragging;
    const cell = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    dragPreview = { key:dragging.key, ...moveBlock(block, cell.x - dragOffset.x - block.x, cell.y - dragOffset.y - block.y, rows, cols) };
  }
  function finishTouchDrag(event) {
    if (dragging?.pointer !== event.pointerId) return;
    moveTouchDrag(event);
    if (dragPreview) onmove(dragging.key, dragPreview.x, dragPreview.y);
    cancelDrag();
  }
  function cancelTouchDrag(event) {
    if (dragging?.pointer === event.pointerId) cancelDrag();
  }
  function previewDrag(event) {
    event.preventDefault();
    if (!editing || !dragging) return;
    event.stopPropagation();
    const { canvas, cols, rows } = dragging;
    const cell = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    dragPreview = { key:dragging.key, ...moveBlock(dragging.block, cell.x - dragOffset.x - dragging.block.x, cell.y - dragOffset.y - dragging.block.y, rows, cols) };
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
  function startResize(event, block, edges, canvas, cols, rows) {
    if (!event.isPrimary || event.button !== 0 || resizeStart) return;
    event.preventDefault();
    event.stopPropagation();
    onselect(key(block));
    resizeStart = { block: { ...block }, canvas, cols, rows, edges, cell:cellAt(canvas, event.clientX, event.clientY, cols, rows), pointer:event.pointerId };
    event.currentTarget.setPointerCapture(event.pointerId);
  }
  function updateResize(event) {
    if (!resizeStart || event.pointerId !== resizeStart.pointer) return;
    const { block, canvas, cols, rows, edges, cell } = resizeStart;
    const end = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    onresize(key(block), resizeEdges(block, edges, end.x - cell.x, end.y - cell.y, rows, cols));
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
  function handleKeyNudge(event, block, cols, rows) {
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
      onresize(key(block), resizeEdges(block, edges, dx, dy, rows, cols));
    } else {
      const moved = moveBlock(block, dx, dy, rows, cols);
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
<svelte:window bind:innerHeight={windowHeight} onkeydown={(event) => { if (event.key === 'Escape' && (resizeStart || dragging)) { event.preventDefault(); cancelResize(); cancelDrag(); } }} onblur={cancelResize} />
{#if editing && (screenClipped || clippingCount)}
  <!-- ponytail: native disclosure keeps diagnostics outside clipped boxes without a second panel. -->
  <details class="clipping-notice tw:mb-[0.5rem] tw:border tw:border-solid tw:border-[var(--warning-border,#d6b97d)] tw:rounded-[var(--radius-sm,0.5rem)] tw:text-[var(--warning-text,#78350f)] tw:bg-[var(--warning-bg,#fffbeb)] tw:text-[0.85rem]">
    <summary><span role="status">{screenClipped ? t('Khoảng cách màn hình quá lớn', 'Screen spacing is too large') : `${clippingCount} ${t('widget có thể bị cắt', 'widgets may be clipped')}`}</span></summary>
    <div class="clipping-details">
      {#if screenClipped}<p>{t('Giảm khoảng đệm/lề hoặc tăng độ phân giải màn hình.', 'Reduce padding/margin or increase screen resolution.')}</p>{/if}
      {#if clippingCount}
        <p>{t('Chọn widget để tăng kích thước hoặc giảm khoảng cách.', 'Select a widget to increase its size or reduce spacing.')}</p>
        <ul>{#each Object.entries(clippedWidgets) as [id, type], index (id)}
          <li><button type="button" class="clipped-widget" onclick={(event) => inspectClipped(id, event)}>{labels[type] || t('Widget', 'Widget')} {index + 1}<span aria-hidden="true"> ↗</span></button></li>
        {/each}</ul>
      {/if}
    </div>
  </details>
{/if}
<div class="viewport" class:fixed={!!config.width} class:editing bind:clientWidth={viewportWidth}>
<div class="canvas-size tw:relative" style={config.width ? `width:${config.width * scale}px;height:${config.height * scale}px` : ''}>
<div class="screen-frame" class:inset={screenMargin !== undefined} class:editing class:fixed={!!config.width} style={screenMargin !== undefined ? `grid-template-columns:minmax(0,${marginEdges.left}px) minmax(0,1fr) minmax(0,${marginEdges.right}px);grid-template-rows:minmax(0,${marginEdges.top}px) minmax(0,1fr) minmax(0,${marginEdges.bottom}px);${config.width ? `width:${config.width}px;height:${config.height}px;transform:scale(${scale});` : ''}` : ''}>
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="canvas" bind:this={canvas} use:warnScreenClipping class:editing class:fixed={!!config.width} class:inset={screenMargin !== undefined} class:has-spacing={!!config.spacing} style={`--cols:${colCount};--rows:${rowCount};${config.width && screenMargin === undefined ? `width:${config.width}px;height:${config.height}px;transform:scale(${scale});` : ''}${spacingStyle(config.spacing?.padding === undefined ? undefined : { padding: config.spacing.padding })}` } ondragover={previewDrag} ondrop={drop}>
  {#each config.blocks as block (key(block))}
    <WidgetNode {block} onclipping={reportClipping} parentGrid={canvas} cols={colCount} rows={rowCount} {data} {statuses} {statusPreview} {previewScenario} {previewOpen} {onpreview} {zone} {clock} {scheduleNow} {language} {stale} {editing} {selected} fixed={!!config.width} {labels} {dragging} {dragPreview} {onselect} {startDrag} {startTouchDrag} {moveTouchDrag} {finishTouchDrag} {cancelTouchDrag} {cancelDrag} {previewDrag} {drop} {startResize} {updateResize} {finishResize} {cancelResize} {handleKeyNudge} {openInspect} />
  {/each}
</div>
</div>
</div>
</div>
<style>
  .clipping-notice summary { padding: 0.65rem 0.75rem; cursor: pointer; font-weight: 600; }
  .clipping-details { padding: 0 0.75rem 0.6rem; }
  .clipping-details p { margin: 0 0 0.5rem; }
  .clipping-details ul { display: flex; flex-wrap: wrap; gap: 0.4rem; list-style: none; padding: 0; margin: 0; }
  .clipped-widget { min-height: 2.5rem; padding: 0.35rem 0.65rem; border: 1px solid var(--warning-border, #d6b97d); background: var(--bg-surface, #fff); color: inherit; border-radius: 0.4rem; font-size: inherit; }
  .screen-frame.inset { display: grid; box-sizing: border-box; overflow: hidden; transform-origin: top left; }
  .screen-frame.inset > .canvas { grid-column: 2; grid-row: 2; }
  .screen-frame.inset:not(.fixed) { min-height: 100dvh; display: grid; }
  .screen-frame.inset.editing:not(.fixed) { min-height: 28rem; }
  .screen-frame.inset > .canvas { min-height: 0; }
  .canvas.inset.fixed { width: 100%; height: 100%; }
  .canvas.has-spacing { box-sizing: border-box; overflow: hidden; }
  .viewport.editing {
    background: var(--display-stage-bg, #e2e8f0);
    border: 1px solid var(--display-stage-border, #cbd5e1);
    border-radius: var(--radius-md, 0.7rem);
    padding: 0.5rem;
  }
  .viewport.editing.fixed { overflow-x: auto; }
  .viewport.fixed .canvas-size { overflow: hidden; }
  .viewport:not(.fixed) .canvas-size { width: 100%; }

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

  .canvas.editing.fixed { min-height: 0; }

  @media (max-width: 600px) {
    .canvas { padding: 0.5rem; gap: 0.4rem; grid-template-rows: repeat(var(--rows), minmax(3.2rem, 1fr)); }
  }
</style>
