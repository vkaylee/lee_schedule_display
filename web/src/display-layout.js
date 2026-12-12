import { statusStateParts, widgetHideParts, widgetStyleParts } from './widgets/registry.js';

export const displayBlocks = ['clock', 'branding', 'room', 'roomName', 'status', 'upcoming', 'footer', 'presence'];
export const roomBlocks = ['room', 'status', 'upcoming'];
export const identifiedBlocks = [...roomBlocks, 'roomName'];
export { widgetHideParts as widgetParts, widgetStyleParts };

export const hexColorRe = /^#[a-fA-F0-9]{6}$/;
export const blockKey = block => block.id || block.type;

const spacingSides = ['top', 'right', 'bottom', 'left'];
const spacingNumber = value => Number.isInteger(value) && value >= 0 && value <= 128;
const spacingObject = value => value !== null && typeof value === 'object' && !Array.isArray(value);
const validSpacingValue = value => spacingNumber(value) || spacingObject(value) &&
  Object.keys(value).length === 4 && spacingSides.every(side => Object.hasOwn(value, side) && spacingNumber(value[side]));
export const validSpacing = value => value === undefined || spacingObject(value) &&
  Object.entries(value).every(([property, edges]) => ['padding', 'margin'].includes(property) && validSpacingValue(edges));

export function spacingEdges(value = 0) {
  return typeof value === 'number' ? Object.fromEntries(spacingSides.map(side => [side, value])) : { ...value };
}

export function spacingValue(target, property) {
  if (target.spacing?.[property] !== undefined) return target.spacing[property];
  const legacy = target[property];
  if (property === 'margin') return target.type === 'text' ? legacy : undefined;
  return target.type === 'text' || target.type === 'container' || legacy > 0 ? legacy : undefined;
}

export function setSpacing(target, property, value) {
  const next = { ...target, spacing: { ...target.spacing } };
  delete next[property];
  if (value === undefined) delete next.spacing[property];
  else next.spacing[property] = value;
  if (!Object.keys(next.spacing).length) delete next.spacing;
  return next;
}

export function spacingStyle(spacing) {
  return ['padding', 'margin'].filter(property => spacing?.[property] !== undefined).map(property => {
    const edges = spacingEdges(spacing[property]);
    return `${property}:${spacingSides.map(side => `${edges[side]}px`).join(' ')}`;
  }).join(';');
}

export const previewScenarios = {
  busy: ['Đang họp', 'In meeting'],
  available: ['Trống — có lịch sắp tới', 'Available — upcoming meetings'],
  empty: ['Trống — không có lịch', 'Available — no meetings'],
  unknown: ['Không xác định', 'Unknown']
};
const cleanPreviewScenarios = value => value && typeof value === 'object' && !Array.isArray(value)
  ? Object.fromEntries(Object.entries(value).filter(([, scenario]) => typeof scenario === 'string' && Object.hasOwn(previewScenarios, scenario))) : {};

export function loadPreviewScenarios(deviceId, storage) {
  try {
    return cleanPreviewScenarios(JSON.parse((storage ?? localStorage).getItem(`display-preview:${deviceId}`)));
  } catch { return {}; }
}

export function savePreviewScenarios(deviceId, scenarios, storage) {
  try {
    (storage ?? localStorage).setItem(`display-preview:${deviceId}`, JSON.stringify(cleanPreviewScenarios(scenarios)));
    return true;
  } catch { return false; }
}

export function flattenBlocks(blocks, parent = null, depth = 1) {
  return blocks.flatMap(block => [{ block, parent, depth }, ...flattenBlocks(block.children || [], block, depth + 1)]);
}

export function findBlock(blocks, key) {
  for (const block of blocks) {
    if (blockKey(block) === key) return { block, parent: null };
    const found = block.type === 'container' && findBlock(block.children, key);
    if (found) return { ...found, parent: found.parent || block };
  }
  return null;
}

export function updateBlock(blocks, key, update) {
  return blocks.map(block => blockKey(block) === key ? update(block) :
    block.type === 'container' ? { ...block, children: updateBlock(block.children, key, update) } : block);
}

export function removeBlock(blocks, key) {
  return blocks.filter(block => blockKey(block) !== key).map(block => block.type === 'container'
    ? { ...block, children: removeBlock(block.children, key) } : block);
}

export function reorderBlock(blocks, key, delta) {
  const index = blocks.findIndex(block => blockKey(block) === key);
  if (index < 0) return blocks.map(block => block.type === 'container'
    ? { ...block, children: reorderBlock(block.children, key, delta) } : block);
  const next = index + delta;
  if (next < 0 || next >= blocks.length) return blocks;
  const reordered = [...blocks];
  [reordered[index], reordered[next]] = [reordered[next], reordered[index]];
  return reordered;
}

export function reparentBlock(blocks, key, parentKey, cols, rows) {
  const source = findBlock(blocks, key);
  const target = parentKey ? findBlock(blocks, parentKey)?.block : null;
  if (!source || parentKey && (!target || target.type !== 'container') ||
      parentKey === key || source.block.type === 'container' && findBlock(source.block.children, parentKey) ||
      (source.parent ? blockKey(source.parent) : '') === parentKey) return blocks;
  const grid = target || { cols, rows };
  const w = Math.min(source.block.w, grid.cols), h = Math.min(source.block.h, grid.rows);
  const moved = { ...source.block, w, h, x: Math.min(source.block.x, grid.cols - w), y: Math.min(source.block.y, grid.rows - h) };
  const without = removeBlock(blocks, key);
  const result = target ? updateBlock(without, parentKey, b => ({ ...b, children: [...b.children, moved] })) : [...without, moved];
  return validDisplayLayout(result, cols, rows) ? result : blocks;
}

export function hasInvalidRoomAssignment(blocks, rooms, savedBlocks) {
  const savedNodes = flattenBlocks(savedBlocks);
  return flattenBlocks(blocks).some(({ block }) => roomBlocks.includes(block.type) && block.roomId &&
    !rooms.some(room => room.id === block.roomId && room.active) &&
    !savedNodes.some(({ block: saved }) => saved.id === block.id && saved.type === block.type && saved.roomId === block.roomId));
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
  const cell = Math.max(0, (size - paddingStart - paddingEnd - gap * (count - 1)) / count);
  return cell + gap > 0 ? Math.floor((position - start - paddingStart) / (cell + gap)) : 0;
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

export function validDisplayConfig(config) {
  if (!config || !validSpacing(config.spacing) || ![undefined, 1, 2].includes(config.version) || !Array.isArray(config.blocks)) return false;
  const width = config.width ?? 0, height = config.height ?? 0;
  if (![width, height].every(v => Number.isInteger(v) && v >= 0 && v <= 8192) || Boolean(width) !== Boolean(height)) return false;
  const cols = config.cols ?? 0, rows = config.rows ?? 0;
  const grid = gridForResolution(width, height);
  if (![cols, rows].every(Number.isInteger) || (!width && (cols !== 0 || rows !== 0)) ||
      (width && (cols !== 0 && cols !== grid.cols || rows !== 0 && rows !== grid.rows))) return false;
  if (!width) { grid.cols = defaultDisplayCols; grid.rows = 24; }
  return validDisplayLayout(config.blocks, grid.cols, config.width ? grid.rows : 24, config.version || 1);
}

export function validDisplayLayout(blocks, cols = defaultDisplayCols, rows = 24, version = 2) {
  const seen = new Set();
  let count = 0;
  function visit(nodes, cols, rows, depth) {
    if (!Array.isArray(nodes) || depth > 4 && nodes.length) return false;
    for (const block of nodes) {
      if (++count > 32) return false;
      const container = block?.type === 'container';
      if (container) {
        if (version !== 2 || ![block.cols, block.rows].every(v => Number.isInteger(v) && v >= 1 && v <= 32) ||
            !Array.isArray(block.children) || !visit(block.children, block.cols, block.rows, depth + 1)) return false;
      } else if (block && ['children', 'cols', 'rows'].some(field => Object.hasOwn(block, field))) return false;
      const custom = container || block?.type === 'text' || block?.type === 'rectangle';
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
      const containerStyleValid = !container || (
        optHex(block.bgColor) && optPadding(block.padding) &&
        ['roomId', 'partStyles', 'stateParts', 'hideParts', 'text', 'color', 'fontSize', 'margin', 'fontScale', 'letterSpacing', 'align', 'valign', 'subLayout', 'textColor', 'accentColor'].every(field => block[field] === undefined)
      );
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
      const identifiedWidget = identifiedBlocks.includes(block?.type);
      if (!block || !validSpacing(block.spacing) || !validStateParts(block) || (!custom && !displayBlocks.includes(block.type)) || seen.has(key) ||
          (custom && (!block.id || !/^layer_[a-zA-Z0-9_-]{1,58}$/.test(block.id))) ||
          (identifiedWidget && !/^[a-zA-Z0-9_-]{1,64}$/.test(block.id || '')) ||
          (!custom && !identifiedWidget && block.id) ||
          (identifiedWidget && block.type === 'roomName' && (typeof block.roomName !== 'string' || !block.roomName.trim() || /^[ \\t]|[ \\t]$/.test(block.roomName) || new TextEncoder().encode(block.roomName).length > 128)) ||
          (roomWidget && block.roomId !== undefined && (!Number.isSafeInteger(block.roomId) || block.roomId <= 0)) ||
          (block.type === 'roomName' && block.eyebrowLabel !== undefined && (typeof block.eyebrowLabel !== 'string' || new TextEncoder().encode(block.eyebrowLabel).length > 128)) ||
          (block.type !== 'roomName' && block.eyebrowLabel !== undefined) ||
          (block.type !== 'roomName' && block.roomName !== undefined) || (!roomWidget && block.roomId !== undefined) || !widgetStyleValid || !textStyleValid || !containerStyleValid ||
          (block.type === 'text' && (block.text !== undefined && typeof block.text !== 'string' || new TextEncoder().encode(block.text || '').length > 512)) ||
          (block.type === 'rectangle' && !hexColorRe.test(block.color || '')) ||
          (block.type === 'rectangle' && block.partStyles !== undefined) ||
          ![block.x, block.y, block.w, block.h].every(Number.isSafeInteger) ||
          block.x < 0 || block.y < 0 || block.w < 1 || block.h < 1 ||
          block.x + block.w > cols || block.y + block.h > rows) return false;
      seen.add(key);
    }
    return true;
  }
  return visit(blocks, cols, rows, 1);
}

export function validPresence(presence) {
  if (!presence || !Array.isArray(presence.employees) || presence.employees.length > 100 || typeof presence.url !== 'string' || new TextEncoder().encode(presence.url).length > 2048 || !presence.url.includes('{id}') || !presence.url.includes('{date}') || !Number.isInteger(presence.intervalSeconds) || presence.intervalSeconds < 10 || presence.intervalSeconds > 3600) return false;
  try {
    const substituted = presence.url.replaceAll('{id}', 'employee').replaceAll('{date}', '2000-01-01');
    const url = new URL(substituted);
    const authority = presence.url.match(/^https?:\/\/([^/?#]+)/)?.[1];
    if (!authority || /[{}]/.test(authority) || /[{}]/.test(decodeURIComponent(url.pathname + url.search)) || !['https:', 'http:'].includes(url.protocol) || url.username || url.password || url.hash || presence.url.includes('#')) return false;
  } catch { return false; }
  const ids = new Set();
  return presence.employees.every(employee => {
    if (!employee || typeof employee.id !== 'string' || typeof employee.name !== 'string' || (employee.contact !== undefined && typeof employee.contact !== 'string')) return false;
    const id = employee.id.trim(), name = employee.name.trim(), contact = (employee.contact ?? '').trim();
    if (!id || !name || id !== employee.id || name !== employee.name || (employee.contact !== undefined && contact !== employee.contact) || ['\0', '\r', '\n'].some(char => id.includes(char) || contact.includes(char)) || name.includes('\0') || new TextEncoder().encode(id).length > 64 || new TextEncoder().encode(name).length > 128 || new TextEncoder().encode(contact).length > 128 || ids.has(id)) return false;
    ids.add(id);
    return true;
  });
}

export function validPresenceBlocks(blocks) {
  return blocks.every(block => (block.type !== 'presence' || validPresence(block.presence)) && (!Array.isArray(block.blocks) || validPresenceBlocks(block.blocks)) && (!Array.isArray(block.children) || validPresenceBlocks(block.children)));
}
