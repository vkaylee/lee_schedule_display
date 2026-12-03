import { statusStateParts, widgetHideParts, widgetStyleParts } from './widgets/registry.js';

export const displayBlocks = ['clock', 'branding', 'room', 'status', 'upcoming', 'footer'];
export const roomBlocks = ['room', 'status', 'upcoming'];
export { widgetHideParts as widgetParts, widgetStyleParts };

export const hexColorRe = /^#[a-fA-F0-9]{6}$/;
export const blockKey = block => block.id || block.type;

export function hasInvalidRoomAssignment(blocks, rooms, savedBlocks) {
  return blocks.some(block => roomBlocks.includes(block.type) && block.roomId &&
    !rooms.some(room => room.id === block.roomId && room.active) &&
    !savedBlocks.some(saved => saved.id === block.id && saved.type === block.type && saved.roomId === block.roomId));
}

export function contrastRatio(hexA, hexB) {
  if (!hexColorRe.test(hexA || '') || !hexColorRe.test(hexB || '')) return null;
  const lum = (hex) => {
    const ch = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255).map(v => v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    return 0.2126 * ch[0] + 0.7152 * ch[1] + 0.0722 * ch[2];
  };
  const a = lum(hexA), b = lum(hexB);
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

export const defaultDisplayCols = 12;
export const defaultDisplayRows = 7;
const autoGridTargetArea = 336;
const autoGridMin = 8;
const autoGridMax = 32;

export const defaultDisplayLayout = [
  { type: 'clock', x: 0, y: 0, w: 3, h: 1 },
  { type: 'branding', x: 3, y: 0, w: 9, h: 1 },
  { id: 'room', type: 'room', x: 0, y: 1, w: 12, h: 1 },
  { id: 'status', type: 'status', x: 0, y: 2, w: 7, h: 4 },
  { id: 'upcoming', type: 'upcoming', x: 7, y: 2, w: 5, h: 4 },
  { type: 'footer', x: 0, y: 6, w: 12, h: 1 }
];

export function gridForResolution(width, height) {
  if (!Number.isInteger(width) || !Number.isInteger(height) || width <= 0 || height <= 0) {
    return { cols: defaultDisplayCols, rows: defaultDisplayRows };
  }
  const aspect = width / height;
  const clamp = v => Math.max(autoGridMin, Math.min(autoGridMax, v));
  return {
    cols: clamp(Math.round(Math.sqrt(autoGridTargetArea * aspect))),
    rows: clamp(Math.round(Math.sqrt(autoGridTargetArea / aspect)))
  };
}

export function gridForConfig(config) {
  if (config?.width > 0 && config?.height > 0) {
    return gridForResolution(config.width, config.height);
  }
  const blocks = Array.isArray(config?.blocks) ? config.blocks : [];
  return {
    cols: defaultDisplayCols,
    rows: Math.max(defaultDisplayRows, ...blocks.map(block => block.y + block.h))
  };
}

function scaleGridSpan(pos, size, fromMax, toMax) {
  const safeFrom = fromMax > 0 ? fromMax : 1;
  const safeTo = toMax > 0 ? toMax : 1;
  const clampedPos = Math.max(0, Math.min(safeFrom - 1, pos));
  const clampedEnd = Math.min(safeFrom, clampedPos + Math.max(1, size));
  const start = Math.max(0, Math.min(safeTo - 1, Math.round(clampedPos * safeTo / safeFrom)));
  const finish = Math.min(safeTo, Math.max(start + 1, Math.round(clampedEnd * safeTo / safeFrom)));
  return [start, finish - start];
}

export function fitBlocksToGrid(blocks, fromCols, fromRows, toCols, toRows) {
  if (fromCols === toCols && fromRows === toRows) return blocks.map(block => ({ ...block }));
  return blocks.map(block => {
    const [x, w] = scaleGridSpan(block.x, block.w, fromCols, toCols);
    const [y, h] = scaleGridSpan(block.y, block.h, fromRows, toRows);
    return { ...block, x, y, w, h };
  });
}

export function defaultLayoutForGrid(cols, rows) {
  return fitBlocksToGrid(defaultDisplayLayout, defaultDisplayCols, defaultDisplayRows, cols, rows);
}

export function gridCell(position, start, size, paddingStart, paddingEnd, gap, count) {
  const cell = (size - paddingStart - paddingEnd - gap * (count - 1)) / count;
  return Math.floor((position - start - paddingStart) / (cell + gap));
}

export function canvasScale(width, height, availableWidth, availableHeight, mode, zoom = 1) {
  if (!width || !height || !availableWidth) return 1;
  const fitWidth = availableWidth / width;
  return mode === 'width' ? fitWidth * zoom : Math.min(fitWidth, (availableHeight || height) / height) * zoom;
}

export function clampPopoverPos(pos, popoverSize, viewport, margin = 12) {
  const maxX = Math.max(margin, viewport.width - popoverSize.width - margin);
  const maxY = Math.max(margin, viewport.height - popoverSize.height - margin);
  return {
    x: Math.round(Math.max(margin, Math.min(pos.x, maxX))),
    y: Math.round(Math.max(margin, Math.min(pos.y, maxY)))
  };
}

export function placePopover(avoidRect, popoverSize, viewport, preferredPoint = null, margin = 12, gap = 12) {
  const vw = viewport.width || 1280;
  const vh = viewport.height || 800;
  const pw = popoverSize.width;
  const ph = popoverSize.height;
  const vp = { width: vw, height: vh };
  if (!avoidRect) {
    const raw = preferredPoint || { x: (vw - pw) / 2, y: (vh - ph) / 2 };
    return clampPopoverPos(raw, popoverSize, vp, margin);
  }
  const anchorX = preferredPoint
    ? Math.min(Math.max(preferredPoint.x - pw / 2, avoidRect.left), Math.max(avoidRect.left, avoidRect.right - pw))
    : avoidRect.left;
  const anchorY = preferredPoint
    ? Math.min(Math.max(preferredPoint.y - 24, avoidRect.top), Math.max(avoidRect.top, avoidRect.bottom - ph))
    : avoidRect.top;
  const candidates = [
    { x: avoidRect.right + gap, y: anchorY },
    { x: avoidRect.left - pw - gap, y: anchorY },
    { x: anchorX, y: avoidRect.bottom + gap },
    { x: anchorX, y: avoidRect.top - ph - gap },
    { x: vw - pw - margin, y: margin },
    { x: margin, y: margin },
    { x: vw - pw - margin, y: vh - ph - margin },
    { x: margin, y: vh - ph - margin }
  ].map(pos => clampPopoverPos(pos, popoverSize, vp, margin));

  let best = candidates[0];
  let bestOverlap = Infinity;
  for (const c of candidates) {
    const ix = Math.max(0, Math.min(c.x + pw, avoidRect.right) - Math.max(c.x, avoidRect.left));
    const iy = Math.max(0, Math.min(c.y + ph, avoidRect.bottom) - Math.max(c.y, avoidRect.top));
    const overlap = ix * iy;
    if (overlap === 0) return c;
    if (overlap < bestOverlap) {
      bestOverlap = overlap;
      best = c;
    }
  }
  return best;
}

export function moveBlock(block, dx, dy, rows, cols = defaultDisplayCols) {
  return {
    x: Math.max(0, Math.min(cols - block.w, block.x + dx)),
    y: Math.max(0, Math.min(rows - block.h, block.y + dy))
  };
}

export function resizeEdges(block, edges, dx, dy, rows, cols = defaultDisplayCols) {
  const left = edges.includes('w') ? Math.max(0, Math.min(block.x + block.w - 1, block.x + dx)) : block.x;
  const right = edges.includes('e') ? Math.min(cols, Math.max(block.x + 1, block.x + block.w + dx)) : block.x + block.w;
  const top = edges.includes('n') ? Math.max(0, Math.min(block.y + block.h - 1, block.y + dy)) : block.y;
  const bottom = edges.includes('s') ? Math.min(rows, Math.max(block.y + 1, block.y + block.h + dy)) : block.y + block.h;
  return { x:left, y:top, w:right-left, h:bottom-top };
}

export function resolveStatusBlock(block, status) {
  if (block.type !== 'status') return block;
  const state = status === 'Đang họp' ? 'busy' : status === 'Trống' ? 'available' : 'unknown';
  const override = block.stateParts?.[state];
  const hidden = new Set(block.hideParts || []);
  const partStyles = { ...block.partStyles };
  // Legacy notes inherit Common until only, never state-specific time overrides.
  for (const note of ['emptyMessage', 'unknownMessage']) {
    if (hidden.has('until')) hidden.add(note);
    if (block.partStyles?.until) partStyles[note] = { ...block.partStyles.until };
  }
  for (const [part, visible] of Object.entries(override?.visibility || {})) {
    if (visible) hidden.delete(part); else hidden.add(part);
  }
  for (const [part, style] of Object.entries(override?.partStyles || {})) {
    const effective = { ...partStyles[part] };
    if (style.textColor) effective.textColor = style.textColor;
    if (style.fontScale) effective.fontScale = style.fontScale;
    partStyles[part] = effective;
  }
  return { ...block, hideParts: [...hidden], partStyles };
}

function validStateParts(block) {
  if (block.stateParts === undefined) return true;
  const object = v => v && typeof v === 'object' && !Array.isArray(v);
  if (block.type !== 'status' || !object(block.stateParts)) return false;
  return Object.entries(block.stateParts).every(([state, override]) => {
    const allowed = statusStateParts[state];
    if (!Object.hasOwn(statusStateParts, state) || !object(override) || Object.keys(override).some(k => !['visibility', 'partStyles'].includes(k))) return false;
    if (override.visibility !== undefined && (!object(override.visibility) || !Object.entries(override.visibility).every(([part, visible]) =>
      part !== 'state' && allowed.includes(part) && typeof visible === 'boolean'))) return false;
    return override.partStyles === undefined || object(override.partStyles) && Object.entries(override.partStyles).every(([part, style]) =>
      allowed.includes(part) && object(style) && Object.keys(style).every(k => ['textColor', 'fontScale'].includes(k)) &&
      (style.textColor === undefined || style.textColor === '' || typeof style.textColor === 'string' && hexColorRe.test(style.textColor)) &&
      (style.fontScale === undefined || style.fontScale === 0 || Number.isInteger(style.fontScale) && style.fontScale >= 60 && style.fontScale <= 250));
  });
}

export function validDisplayLayout(blocks, cols = defaultDisplayCols, rows = 24) {
  if (!Array.isArray(blocks) || blocks.length > 32) return false;
  const seen = new Set();
  for (const block of blocks) {
    const custom = block?.type === 'text' || block?.type === 'rectangle';
    const optHex = (v) => v === undefined || v === '' || hexColorRe.test(v);
    const optAlign = (v) => v === undefined || v === '' || ['left', 'center', 'right'].includes(v);
    const optValign = (v) => v === undefined || v === '' || ['top', 'center', 'bottom'].includes(v);
    const optPadding = (v) => v === undefined || Number.isInteger(v) && v >= 0 && v <= 128;
    const optLs = (v) => v === undefined || Number.isInteger(v) && v >= -4 && v <= 20;
    const optPartStyles = (v, type) => {
      if (v === undefined) return true;
      if (!v || typeof v !== 'object' || Array.isArray(v)) return false;
      const entries = Object.entries(v);
      const allowed = widgetStyleParts[type] || [];
      return entries.length <= allowed.length && entries.every(([part, s]) =>
        allowed.includes(part) && s && typeof s === 'object' && !Array.isArray(s) &&
        optHex(s.textColor) &&
        (s.fontScale === undefined || s.fontScale === 0 || (Number.isInteger(s.fontScale) && s.fontScale >= 60 && s.fontScale <= 250))
      );
    };
    const widgetStyleValid = custom || (
      optHex(block?.bgColor) && optHex(block?.textColor) && optHex(block?.accentColor) &&
      (block?.fontScale === undefined || block.fontScale === 0 || Number.isInteger(block.fontScale) && block.fontScale >= 60 && block.fontScale <= 250) &&
      optLs(block?.letterSpacing) && optPadding(block?.padding) &&
      optAlign(block?.align) && optValign(block?.valign) &&
      (block?.subLayout === undefined || block.subLayout === '' || ['default', 'reverse', 'compact'].includes(block.subLayout)) &&
      (block?.hideParts === undefined || Array.isArray(block.hideParts) && block.hideParts.length <= (widgetHideParts[block.type] || []).length &&
        new Set(block.hideParts).size === block.hideParts.length &&
        block.hideParts.every(p => (widgetHideParts[block.type] || []).includes(p))) &&
      optPartStyles(block?.partStyles, block?.type)
    );
    const textStyleValid = block?.type !== 'text' || (
      optHex(block.bgColor) && optHex(block.textColor) && optLs(block.letterSpacing) &&
      (block.fontSize === undefined || Number.isInteger(block.fontSize) && block.fontSize >= 8 && block.fontSize <= 256) &&
      optPadding(block.padding) &&
      (block.margin === undefined || Number.isInteger(block.margin) && block.margin >= 0 && block.margin <= 128) &&
      optAlign(block.align) && optValign(block.valign) &&
      block.partStyles === undefined
    );
    const key = block?.id || block?.type;
    const roomWidget = roomBlocks.includes(block?.type);
    if (!block || !validStateParts(block) || (!custom && !displayBlocks.includes(block.type)) || seen.has(key) ||
        (custom && (!block.id || !/^layer_[a-zA-Z0-9_-]{1,58}$/.test(block.id))) ||
        (roomWidget && !/^[a-zA-Z0-9_-]{1,64}$/.test(block.id || '')) ||
        (!custom && !roomWidget && block.id) ||
        (roomWidget && block.roomId !== undefined && (!Number.isSafeInteger(block.roomId) || block.roomId <= 0)) ||
        (!roomWidget && block.roomId !== undefined) || !widgetStyleValid || !textStyleValid ||
        (block.type === 'rectangle' && block.partStyles !== undefined) ||
        ![block.x, block.y, block.w, block.h].every(Number.isSafeInteger) ||
        block.x < 0 || block.y < 0 || block.w < 1 || block.h < 1 ||
        block.x + block.w > cols || block.y + block.h > rows) return false;
    seen.add(key);
  }
  return true;
}
