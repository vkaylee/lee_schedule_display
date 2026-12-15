<script>
  import { untrack } from 'svelte';
  import { fitCamera, zoomCamera, panCamera } from './editor-camera.js';
  import WidgetNode from './widgets/WidgetNode.svelte';
  import { findBlock, canvasScale, gridCell, gridForConfig, moveBlock, resizeEdges, spacingEdges, spacingStyle } from './display-layout.js';
  import { translate } from './i18n.js';
  import { WIDGET_DEFS } from './widgets/registry.js';

  let { config, data, statuses = {}, statusPreview = null, previewScenario = 'busy', previewOpen = false, onpreview = () => {}, zone = 'UTC', clock = new Date(), scheduleNow = null, language = 'vi', stale = false, editing = false, bounded = false, interactionsEnabled = true, cameraEnabled = false, cameraTool = 'select', cameraCommand = null, oncamerachange = () => {}, previewOnly = false, selected = '', zoomMode = 'width', zoom = 1, onmove = () => {}, onresize = () => {}, oncancelresize = onresize, onselect = () => {}, oninspect = () => {} } = $props();

  const t = (vi, en) => translate(vi, en, language);
  let viewportWidth = $state(0), viewportContentWidth = $state(0), viewportContentHeight = $state(0), windowHeight = $state(0);
  function measureViewport(node) {
    const observer = new ResizeObserver(([entry]) => {
      viewportContentWidth = entry.contentRect.width;
      viewportContentHeight = entry.contentRect.height;
    });
    observer.observe(node);
    return { destroy() { observer.disconnect(); } };
  }
  let resizeStart = null;
  let dragging = $state(null);
  let dragOffset = { x: 0, y: 0 };
  let dragPreview = $state(null);
  let canvas = $state();
  let selectionRect = $state(null);
  let measureSelection = () => {};
  const selectedNode = $derived(findBlock(config.blocks, selected));
  const overlayControls = $derived(editing && bounded);
  function observeSelection(node) {
    if (!overlayControls) return;
    let frame;
    const measure = () => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const block = [...canvas.querySelectorAll('[data-block-key]')].find(el => el.dataset.blockKey === selected);
        if (!block || !editing || previewOnly) { selectionRect = null; return; }
        const bounds = block.getBoundingClientRect(), origin = node.getBoundingClientRect();
        selectionRect = { left: bounds.left - origin.left, top: bounds.top - origin.top, width: bounds.width, height: bounds.height, grid: block.parentElement.closest('.child-grid') || canvas };
      });
    };
    measureSelection = measure;
    const resize = new ResizeObserver(measure);
    const mutation = new MutationObserver(measure);
    resize.observe(node);
    mutation.observe(canvas, { subtree: true, childList: true, attributes: true, characterData: true });
    measure();
    return { destroy() { resize.disconnect(); mutation.disconnect(); cancelAnimationFrame(frame); measureSelection = () => {}; } };
  }
  $effect(() => {
    void selected; void config; void scale; void previewOnly;
    measureSelection();
  });
  function selectionGrid() {
    return { canvas: selectionRect.grid, cols: selectedNode.parent?.cols || colCount, rows: selectedNode.parent?.rows || rowCount };
  }
  function dragSelection(event) {
    const { canvas, cols, rows } = selectionGrid();
    startTouchDrag(event, selectedNode.block, canvas, cols, rows, true);
  }
  function resizeSelection(event, edge) {
    const { canvas, cols, rows } = selectionGrid();
    startResize(event, selectedNode.block, edge, canvas, cols, rows);
  }
  function nudgeSelection(event) {
    const { cols, rows } = selectionGrid();
    handleKeyNudge(event, selectedNode.block, cols, rows);
  }

  let grid = $derived(gridForConfig(config));
  let colCount = $derived(grid.cols);
  let rowCount = $derived(grid.rows);
  let frameWidth = $derived(config.width || (editing ? 1280 : 0));
  let frameHeight = $derived(config.height || (editing ? 720 : 0));
  let isFixed = $derived(Boolean(frameWidth && frameHeight));
  const cameraActive = $derived(editing && bounded && cameraEnabled);
  let camera = $state({ x: 0, y: 0, scale: 1 }), cameraFit = $state(true);
  let panStart = null, spaceHeld = $state(false), panning = $state(false);
  function fitView() {
    cameraFit = true;
    camera = fitCamera(frameWidth, frameHeight, viewportContentWidth, viewportContentHeight);
  }
  $effect(() => {
    const dimensions = [cameraActive, frameWidth, frameHeight];
    untrack(() => { if (dimensions[0]) fitView(); });
  });
  $effect(() => {
    void viewportContentWidth; void viewportContentHeight;
    if (cameraActive && cameraFit) untrack(fitView);
  });
  $effect(() => { if (cameraActive) oncamerachange({ ...camera }); });
  let lastCameraCommand = null;
  $effect(() => {
    const command = cameraCommand;
    if (!interactionsEnabled || !cameraActive || !command || command === lastCameraCommand) return;
    lastCameraCommand = command;
    untrack(() => {
      resetPan();
      if (command.type === 'fit') fitView();
      else if (command.type === 'zoom') {
        cameraFit = false;
        camera = zoomCamera(camera, command.scale, { x: viewportContentWidth / 2, y: viewportContentHeight / 2 });
      } else if (command.type === 'pan') {
        cameraFit = false;
        camera = panCamera(camera, command.dx, command.dy);
      }
    });
  });
  const editingTarget = target => target?.closest?.('input,textarea,select,button,a,summary,[contenteditable]:not([contenteditable="false"]),[role="textbox"],[role="dialog"],dialog');
  function resetPan() {
    const active = panStart;
    panStart = null; panning = false; spaceHeld = false;
    if (active?.node.hasPointerCapture(active.pointer)) active.node.releasePointerCapture(active.pointer);
  }
  function cameraEvents(node) {
    const down = event => {
      if (!interactionsEnabled || !cameraActive || dragging || resizeStart || !event.isPrimary || !(event.button === 1 || (event.button === 0 && (cameraTool === 'hand' || spaceHeld)))) return;
      event.preventDefault(); event.stopImmediatePropagation();
      cameraFit = false;
      panStart = { node, pointer: event.pointerId, x: event.clientX, y: event.clientY, camera: { ...camera } };
      panning = true;
      node.setPointerCapture(event.pointerId);
    };
    const move = event => {
      if (panStart?.pointer !== event.pointerId) return;
      event.preventDefault(); event.stopImmediatePropagation();
      camera = panCamera(panStart.camera, event.clientX - panStart.x, event.clientY - panStart.y);
    };
    const end = event => {
      if (panStart?.pointer !== event.pointerId) return;
      event.stopImmediatePropagation();
      const active = panStart;
      panStart = null; panning = false;
      if (active.node.hasPointerCapture(active.pointer)) active.node.releasePointerCapture(active.pointer);
    };
    const wheel = event => {
      if (!interactionsEnabled || !cameraActive || event.ctrlKey || event.metaKey || dragging || resizeStart || panStart || !event.deltaY || editingTarget(event.target)) return;
      for (let target = event.target; target && target !== node; target = target.parentElement) {
        if (target.nodeType !== 1) continue;
        const style = node.ownerDocument.defaultView.getComputedStyle(target);
        if ((/(auto|scroll)/.test(style.overflowY) && target.scrollHeight > target.clientHeight) || (/(auto|scroll)/.test(style.overflowX) && target.scrollWidth > target.clientWidth)) return;
      }
      event.preventDefault();
      cameraFit = false;
      const unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? viewportContentHeight : 1;
      const rect = node.getBoundingClientRect();
      camera = zoomCamera(camera, camera.scale * Math.exp(-event.deltaY * unit * 0.002), { x: event.clientX - rect.left, y: event.clientY - rect.top });
    };
    const keydown = event => {
      if (!interactionsEnabled || !cameraActive) return;
      if (event.key === 'Escape' && panStart) { camera = panStart.camera; resetPan(); event.preventDefault(); event.stopImmediatePropagation(); return; }
      if (editingTarget(event.target) || event.ctrlKey || event.metaKey || event.altKey) return;
      if (event.code === 'Space') { event.preventDefault(); spaceHeld = true; }
      if (event.target === node && !panStart) {
        const delta = { ArrowLeft: [80, 0], ArrowRight: [-80, 0], ArrowUp: [0, 80], ArrowDown: [0, -80] }[event.key];
        if (delta) { event.preventDefault(); cameraFit = false; camera = panCamera(camera, ...delta); }
      }
    };
    const keyup = event => { if (event.code === 'Space') spaceHeld = false; };
    const blur = () => { resetPan(); cancelResize(); cancelDrag(); };
    const win = node.ownerDocument.defaultView;
    node.addEventListener('pointerdown', down, true);
    node.addEventListener('pointermove', move, true);
    for (const name of ['pointerup', 'pointercancel', 'lostpointercapture']) node.addEventListener(name, end, true);
    node.addEventListener('wheel', wheel, { passive: false });
    win.addEventListener('keydown', keydown, true); win.addEventListener('keyup', keyup); win.addEventListener('blur', blur);
    return { destroy() {
      node.removeEventListener('pointerdown', down, true); node.removeEventListener('pointermove', move, true);
      for (const name of ['pointerup', 'pointercancel', 'lostpointercapture']) node.removeEventListener(name, end, true);
      node.removeEventListener('wheel', wheel); win.removeEventListener('keydown', keydown, true); win.removeEventListener('keyup', keyup); win.removeEventListener('blur', blur);
      resetPan();
    } };
  }
  $effect(() => { void cameraActive; untrack(() => { resetPan(); cancelResize(); cancelDrag(); }); });
  $effect(() => {
    if (!interactionsEnabled) untrack(() => { resetPan(); cancelResize(); cancelDrag(); });
  });
  $effect(() => { void cameraTool; untrack(resetPan); });
  let scale = $derived(cameraActive ? camera.scale : canvasScale(frameWidth, frameHeight, editing && bounded ? viewportContentWidth : viewportWidth, editing ? (bounded ? viewportContentHeight : Math.max(280, windowHeight * 0.7)) : windowHeight, editing ? zoomMode : 'fit', editing ? zoom : 1));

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
  function pointerGridStep(canvas, cols, rows) {
    const style = getComputedStyle(canvas);
    const factor = canvas.getBoundingClientRect().width / canvas.offsetWidth || 1;
    const gapX = parseFloat(style.columnGap) || 0, gapY = parseFloat(style.rowGap) || 0;
    return {
      x: ((canvas.offsetWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight) + gapX) / cols) * factor,
      y: ((canvas.offsetHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom) + gapY) / rows) * factor
    };
  }
  function startDrag(event, block, canvas, cols, rows) {
    if (!interactionsEnabled || !editing || previewOnly) { event.preventDefault(); return; }
    event.stopPropagation();
    const cell = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    onselect(key(block));
    dragging = { key:key(block), block:{ ...block }, canvas, cols, rows };
    dragOffset = { x: cell.x - block.x, y: cell.y - block.y };
    dragPreview = { key:key(block), ...moveBlock(block, 0, 0, rows, cols) };
    event.dataTransfer.setData('text/plain', key(block));
    event.dataTransfer.effectAllowed = 'move';
  }
  function startTouchDrag(event, block, canvas, cols, rows, allPointers = false) {
    if (!interactionsEnabled || !editing || previewOnly || (!allPointers && event.pointerType !== 'touch') || !event.isPrimary || event.button !== 0 || dragging) return;
    event.preventDefault();
    event.stopPropagation();
    const cell = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    onselect(key(block));
    dragging = { key:key(block), block:{ ...block }, canvas, cols, rows, pointer:event.pointerId,
      origin: allPointers ? { x:event.clientX, y:event.clientY, step:pointerGridStep(canvas, cols, rows) } : null };
    dragOffset = { x:cell.x - block.x, y:cell.y - block.y };
    dragPreview = { key:key(block), ...moveBlock(block, 0, 0, rows, cols) };
    event.currentTarget.setPointerCapture(event.pointerId);
  }
  function moveTouchDrag(event) {
    if (dragging?.pointer !== event.pointerId) return;
    event.stopPropagation();
    const { canvas, cols, rows, block, origin } = dragging;
    const cell = cellAt(canvas, event.clientX, event.clientY, cols, rows);
    const dx = origin ? Math.round((event.clientX - origin.x) / origin.step.x) : cell.x - dragOffset.x - block.x;
    const dy = origin ? Math.round((event.clientY - origin.y) / origin.step.y) : cell.y - dragOffset.y - block.y;
    dragPreview = { key:dragging.key, ...moveBlock(block, dx, dy, rows, cols) };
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
  $effect(() => {
    if (previewOnly) { cancelResize(); cancelDrag(); }
  });
  function previewDrag(event) {
    if (!interactionsEnabled || !editing || previewOnly || !dragging) return;
    event.preventDefault();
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
    if (!interactionsEnabled || !editing || previewOnly || !event.isPrimary || event.button !== 0 || resizeStart) return;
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
    oncancelresize(key(block), { x:block.x, y:block.y, w:block.w, h:block.h });
  }
  function handleKeyNudge(event, block, cols, rows) {
    if (!interactionsEnabled || !editing || previewOnly) return;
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
    if (!interactionsEnabled || !editing || previewOnly) return;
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
  function handleInteractionKeyDown(event) {
    if (event.key === 'Escape' && (resizeStart || dragging)) {
      event.preventDefault();
      event.stopImmediatePropagation();
      cancelResize(); cancelDrag();
    }
  }
  function interactionKeys(node) {
    node.ownerDocument.defaultView.addEventListener('keydown', handleInteractionKeyDown, true);
    return { destroy() { node.ownerDocument.defaultView.removeEventListener('keydown', handleInteractionKeyDown, true); } };
  }
</script>
<svelte:window bind:innerHeight={windowHeight} onblur={cancelResize} />
<div use:interactionKeys class="canvas-container" class:camera-mode={cameraActive} class:bounded={editing && bounded}>
{#if editing && !previewOnly && (screenClipped || clippingCount)}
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
{#if overlayControls && !previewOnly && selectedNode}
  <div class="selection-tools" role="group" aria-label={t('Thuộc tính', 'Properties')}>
    <button type="button" class="selection-move" disabled={!selectionRect} onpointerdown={dragSelection} onpointermove={moveTouchDrag} onpointerup={finishTouchDrag} onpointercancel={cancelTouchDrag} onlostpointercapture={cancelTouchDrag} onkeydown={nudgeSelection}>{labels[selectedNode.block.type] || selectedNode.block.type}</button>
    <button type="button" onclick={(event) => openInspect(event, selectedNode.block)}>{t('Thuộc tính', 'Properties')}</button>
    {#if selectedNode.block.type === 'status'}
      <button type="button" aria-haspopup="dialog" aria-expanded={previewOpen} onclick={(event) => onpreview(selected, event.currentTarget)}>{t('Xem thử:', 'Preview:')}</button>
    {/if}
  </div>
{/if}
<!-- svelte-ignore a11y_no_noninteractive_tabindex (Focusable workspace supports keyboard pan without moving widgets.) -->
<div class="viewport" class:camera-workspace={cameraActive} class:hand={cameraActive && (cameraTool === 'hand' || spaceHeld)} class:panning class:fixed={isFixed} class:editing class:bounded={editing && bounded} bind:clientWidth={viewportWidth} use:measureViewport use:cameraEvents tabindex={cameraActive ? 0 : undefined} role={cameraActive ? 'region' : undefined} aria-label={cameraActive ? t('Không gian thiết kế: cuộn để thu phóng, Space kéo để di chuyển; phím mũi tên di chuyển khi vùng này được focus.', 'Design workspace: scroll to zoom, Space-drag to pan; arrow keys pan when this region is focused.') : undefined}>
<div class="canvas-size tw:relative" use:observeSelection style={isFixed ? `width:${frameWidth * scale}px;height:${frameHeight * scale}px;${cameraActive ? `position:absolute;left:${camera.x}px;top:${camera.y}px;` : ''}` : ''}>
{#if cameraActive}<span class="artboard-label">{frameWidth} × {frameHeight}</span>{/if}
<div class="screen-frame" class:inset={screenMargin !== undefined} class:editing class:fixed={isFixed} style={screenMargin !== undefined ? `grid-template-columns:minmax(0,${marginEdges.left}px) minmax(0,1fr) minmax(0,${marginEdges.right}px);grid-template-rows:minmax(0,${marginEdges.top}px) minmax(0,1fr) minmax(0,${marginEdges.bottom}px);${isFixed ? `width:${frameWidth}px;height:${frameHeight}px;transform:scale(${scale});` : ''}` : ''}>
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="canvas" bind:this={canvas} use:warnScreenClipping class:editing={editing && !previewOnly} class:fixed={isFixed} class:inset={screenMargin !== undefined} class:has-spacing={!!config.spacing} style={`--cols:${colCount};--rows:${rowCount};${isFixed && screenMargin === undefined ? `width:${frameWidth}px;height:${frameHeight}px;transform:scale(${scale});` : ''}${spacingStyle(config.spacing?.padding === undefined ? undefined : { padding: config.spacing.padding })}` } ondragover={previewDrag} ondrop={drop}>
  {#each config.blocks as block (key(block))}
    <WidgetNode {block} onclipping={reportClipping} parentGrid={canvas} cols={colCount} rows={rowCount} {data} {statuses} {statusPreview} {previewScenario} {previewOpen} {onpreview} {zone} {clock} {scheduleNow} {language} {stale} editing={editing && !previewOnly} renderingPreview={editing && previewOnly} {selected} overlayControls={overlayControls && !previewOnly} fixed={isFixed} {labels} {dragging} {dragPreview} {onselect} {startDrag} {startTouchDrag} {moveTouchDrag} {finishTouchDrag} {cancelTouchDrag} {cancelDrag} {previewDrag} {drop} {startResize} {updateResize} {finishResize} {cancelResize} {handleKeyNudge} {openInspect} />
  {/each}
</div>
</div>
{#if overlayControls && !previewOnly && selectedNode}
  {#if selectionRect}
    <div class="selection-overlay" style={`left:${selectionRect.left}px;top:${selectionRect.top}px;width:${selectionRect.width}px;height:${selectionRect.height}px`}>
      {#each ['n','s','e','w','ne','nw','se','sw'] as edge (edge)}
        {#if edge.length === 2 || ((edge === 'n' || edge === 's') ? selectionRect.width >= 132 : selectionRect.height >= 132)}
          <span class="resize {edge}" aria-hidden="true" onpointerdown={(event) => resizeSelection(event, edge)} onpointermove={updateResize} onpointerup={finishResize} onpointercancel={cancelResize} onlostpointercapture={cancelResize}></span>
        {/if}
      {/each}
    </div>
  {/if}
{/if}
</div>
</div>
</div>
<style>
  .canvas-container.camera-mode { position: relative; }
  .camera-mode > .clipping-notice { position: absolute; z-index: 8; top: 8px; right: 8px; max-width: min(28rem, calc(100% - 16px)); }
  .camera-mode > .selection-tools { position: absolute; z-index: 7; bottom: 12px; left: 12px; background: var(--bg-surface, #fff); border: 1px solid var(--border-subtle, #cbd5e1); border-radius: var(--radius-sm, 0.5rem); }
  @media (max-height: 600px) { .camera-mode > .selection-tools { bottom: 76px; } }
  .viewport.editing.bounded.camera-workspace { position: relative; display: block; overflow: hidden; padding: 0; border: 0; border-radius: 0; background-image: radial-gradient(var(--border-strong, #94a3b8) 1px, transparent 1px); background-size: 24px 24px; touch-action: pinch-zoom; }
  .viewport.editing.bounded.camera-workspace .canvas-size { margin: 0; box-shadow: 0 4px 24px rgb(0 0 0 / 15%); outline: 1px solid var(--border-strong, #94a3b8); }
  .camera-workspace.hand { cursor: grab; }
  .camera-workspace.panning { cursor: grabbing; }
  .camera-workspace.hand :global(.widget-node) { cursor: inherit; }
  .artboard-label { position: absolute; bottom: calc(100% + 8px); left: 0; white-space: nowrap; font-size: 12px; color: var(--ink-secondary, #475569); pointer-events: none; }
  .viewport.editing.bounded .canvas-size { overflow: visible; }
  .selection-tools { flex: none; display: flex; flex-wrap: wrap; gap: 0.5rem; max-width: 100%; padding: 0.5rem; box-sizing: border-box; }
  .selection-tools button { min-width: 44px; min-height: 44px; padding: 0.5rem 0.75rem; border: 1px solid var(--border-strong, #94a3b8); border-radius: var(--radius-sm, 0.5rem); background: var(--bg-surface, #fff); color: var(--ink-primary, #0f172a); font: inherit; cursor: pointer; }
  .selection-tools .selection-move { touch-action: none; cursor: grab; }
  .selection-overlay { position: absolute; z-index: 4; outline: 2px solid var(--focus-ring, #2563eb); pointer-events: none; }
  .selection-overlay .resize { position: absolute; width: 44px; height: 44px; pointer-events: auto; touch-action: none; }
  .selection-overlay .resize::after { content: ''; position: absolute; inset: 16px; border: 2px solid var(--focus-ring, #2563eb); border-radius: 3px; background: var(--bg-surface, #fff); }
  .selection-overlay .n { top: -22px; left: calc(50% - 22px); cursor: ns-resize; }
  .selection-overlay .s { bottom: -22px; left: calc(50% - 22px); cursor: ns-resize; }
  .selection-overlay .e { right: -22px; top: calc(50% - 22px); cursor: ew-resize; }
  .selection-overlay .w { left: -22px; top: calc(50% - 22px); cursor: ew-resize; }
  .selection-overlay .ne { top: -22px; right: -22px; cursor: nesw-resize; }
  .selection-overlay .nw { top: -22px; left: -22px; cursor: nwse-resize; }
  .selection-overlay .se { bottom: -22px; right: -22px; cursor: nwse-resize; }
  .selection-overlay .sw { bottom: -22px; left: -22px; cursor: nesw-resize; }
  .canvas-container.bounded { display: flex; flex-direction: column; height: 100%; min-height: 0; }
  .canvas-container.bounded .viewport { flex: 1 1 0; }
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
  .viewport.editing.bounded { box-sizing: border-box; width: 100%; height: 100%; min-height: 0; overflow: auto; display: flex; }
  .viewport.editing.bounded .canvas-size { flex: none; margin: auto; }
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

  .canvas.editing.fixed { min-height: 0; grid-template-rows: repeat(var(--rows), minmax(0, 1fr)); }

  @media (max-width: 600px) {
    .canvas { padding: 0.5rem; gap: 0.4rem; grid-template-rows: repeat(var(--rows), minmax(3.2rem, 1fr)); }
  }
  .viewport.editing .canvas.fixed { grid-template-rows: repeat(var(--rows), minmax(0, 1fr)); }
</style>
