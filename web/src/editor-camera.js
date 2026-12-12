const finite = (value, fallback = 0) => Number.isFinite(value) ? value : fallback;

export function manualScale(value, fallback = 1) {
  return Math.min(4, Math.max(0.1, finite(value, fallback)));
}

export function fitCamera(width, height, viewportWidth, viewportHeight) {
  const vw = Math.max(1, finite(viewportWidth)), vh = Math.max(1, finite(viewportHeight));
  const padding = Math.min(48, vw / 4, vh / 4);
  const scale = Math.min((vw - padding * 2) / Math.max(1, finite(width, 1)), (vh - padding * 2) / Math.max(1, finite(height, 1)));
  return { x: (vw - width * scale) / 2, y: (vh - height * scale) / 2, scale };
}

export function designPoint(view, point) {
  return { x: (point.x - view.x) / view.scale, y: (point.y - view.y) / view.scale };
}

export function screenPoint(view, point) {
  return { x: view.x + point.x * view.scale, y: view.y + point.y * view.scale };
}

export function zoomCamera(view, scale, anchor) {
  const point = designPoint(view, anchor), next = manualScale(scale, view.scale);
  return { x: anchor.x - point.x * next, y: anchor.y - point.y * next, scale: next };
}

export function panCamera(view, dx, dy) {
  return { ...view, x: view.x + finite(dx), y: view.y + finite(dy) };
}
