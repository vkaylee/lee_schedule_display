import { test, expect } from 'bun:test';
import { fitCamera, zoomCamera, panCamera, designPoint, screenPoint, manualScale } from './editor-camera.js';

test('fit centers portrait and landscape with padding, including tiny fits', () => {
  for (const [width, height] of [[1920, 1080], [1080, 1920], [20000, 20000]]) {
    const view = fitCamera(width, height, 1000, 700);
    expect(width * view.scale).toBeLessThanOrEqual(904);
    expect(height * view.scale).toBeLessThanOrEqual(604);
    expect(view.x + width * view.scale / 2).toBeCloseTo(500);
    expect(view.y + height * view.scale / 2).toBeCloseTo(350);
  }
  expect(fitCamera(20000, 20000, 1000, 700).scale).toBeLessThan(0.1);
});
test('unmeasured viewport has a finite camera and small viewport remains usable', () => {
  for (const size of [0, 30, NaN]) {
    const view = fitCamera(1280, 720, size, size);
    expect(Number.isFinite(view.scale) && view.scale > 0).toBe(true);
    expect(Number.isFinite(view.x) && Number.isFinite(view.y)).toBe(true);
  }
});
test('screen/design round trip includes translation at every supported scale', () => {
  for (const scale of [0.25, 1, 2, 4]) {
    const view = { x: -731, y: 121, scale };
    const point = { x: 392, y: 206 };
    expect(designPoint(view, screenPoint(view, point))).toEqual(point);
  }
});
test('zoom keeps the design point under its anchor fixed and clamps manual scale', () => {
  const view = { x: -100, y: 50, scale: 0.6 }, anchor = { x: 389, y: 299 };
  for (const scale of [0.1, 1, 4, 100]) {
    const zoomed = zoomCamera(view, scale, anchor);
    const before = designPoint(view, anchor), after = designPoint(zoomed, anchor);
    expect(after.x).toBeCloseTo(before.x);
    expect(after.y).toBeCloseTo(before.y);
    expect(zoomed.scale).toBe(Math.min(4, scale));
  }
  expect(manualScale(0)).toBe(0.1);
  expect(manualScale(NaN, 0.6)).toBe(0.6);
  expect(manualScale(Infinity, 0.6)).toBe(0.6);
});
test('pan is view-only and does not mutate its input', () => {
  const view = Object.freeze({ x: 5, y: -6, scale: 1 });
  expect(panCamera(view, 75, -80)).toEqual({ x: 80, y: -86, scale: 1 });
  expect(view).toEqual({ x: 5, y: -6, scale: 1 });
});
