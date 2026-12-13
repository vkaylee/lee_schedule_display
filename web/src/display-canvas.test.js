import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { compile } from 'svelte/compiler';
import { render } from 'svelte/server';
const server = await import('svelte/internal/' + 'server');
import * as layout from './display-layout.js';
import * as i18n from './i18n.js';
import * as registry from './widgets/registry.js';
import * as cameraMath from './editor-camera.js';
import { untrack } from 'svelte';

const source = readFileSync(new URL('./DisplayCanvas.svelte', import.meta.url), 'utf8');
const code = compile(source, { generate: 'server' }).js.code
  .replace("import * as $ from 'svelte/internal/server';", '')
  .replace(/import \{([^}]+)\} from 'svelte';/, 'const {$1} = svelte;')
  .replace(/import \{([^}]+)\} from '\.\/editor-camera\.js';/, 'const {$1} = cameraMath;')
  .replace(/import WidgetNode from [^;]+;/, '')
  .replace(/import \{([^}]+)\} from '\.\/display-layout\.js';/, 'const {$1} = layout;')
  .replace(/import \{([^}]+)\} from '\.\/i18n\.js';/, 'const {$1} = i18n;')
  .replace(/import \{([^}]+)\} from '\.\/widgets\/registry\.js';/, 'const {$1} = registry;')
  .replace('export default function', 'return function');
const widgetProps = [];
const WidgetNode = (_renderer, props) => widgetProps.push(props);
const Canvas = new Function('$', 'WidgetNode', 'layout', 'i18n', 'registry', 'cameraMath', 'svelte', code)(server, WidgetNode, layout, i18n, registry, cameraMath, { untrack });

test('legacy editor preview uses fixed frame without changing grid or config', () => {
  const config = { blocks: [{ type: 'clock', x: 0, y: 9, w: 2, h: 1 }] };
  const before = structuredClone(config);
  widgetProps.length = 0;
  const html = render(Canvas, { props: { config, editing: true, bounded: true, zoomMode: 'fit' } }).body;
  assert.match(html, /width:1280px;height:720px/);
  assert.deepEqual(layout.gridForConfig(config), { cols: 12, rows: 10 });
  assert.deepEqual(config, before);
  assert.equal(widgetProps[0].rows, 10);
  assert.equal(widgetProps[0].fixed, true);
});

test('preview disables editor interactions but preserves draft status rendering', () => {
  widgetProps.length = 0;
  const result = render(Canvas, { props: { config: { blocks: [{ type: 'status', id: 'status', x: 0, y: 0, w: 2, h: 1 }] }, editing: true, previewOnly: true } });
  assert.ok(result.body);
  assert.equal(widgetProps[0].editing, false);
  assert.equal(widgetProps[0].renderingPreview, true);
});

test('bounded editor moves interaction chrome outside transformed widgets', () => {
  widgetProps.length = 0;
  const config = { blocks: [{ type: 'clock', x: 0, y: 0, w: 2, h: 1 }] };
  const html = render(Canvas, { props: { config, editing: true, bounded: true, selected: 'clock' } }).body;
  assert.equal(widgetProps[0].overlayControls, true);
  assert.match(html, /class="selection-tools/);
  assert.match(source, /class="selection-overlay/);
});

test('scaled pointer coordinates use root and nested grid dimensions', () => {
  const fn = source.slice(source.indexOf('  function cellAt('), source.indexOf('  function startDrag('));
  const cellAt = new Function('getComputedStyle', 'gridCell', `${fn}; return cellAt;`)(
    () => ({ paddingLeft: '0', paddingRight: '0', paddingTop: '0', paddingBottom: '0', columnGap: '0', rowGap: '0' }), layout.gridCell);
  for (const scale of [0.25, 0.5, 1, 2, 4]) {
    for (const [left, top] of [[80,40],[-731,121]]) {
      const root = { offsetWidth: 1200, offsetHeight: 720, getBoundingClientRect: () => ({ left, top, width: 1200 * scale }) };
      assert.deepEqual(cellAt(root, left + 350 * scale, top + 180 * scale, 12, 10), { x: 3, y: 2 });
      const child = { offsetWidth: 400, offsetHeight: 300, getBoundingClientRect: () => ({ left:left+20, top:top+40, width: 400 * scale }) };
      assert.deepEqual(cellAt(child, left+20 + 250 * scale, top+40 + 175 * scale, 4, 6), { x: 2, y: 3 });
    }
  }
});

test('toolbar drag ignores grid phase and rounds pointer displacement', () => {
  const start = source.slice(source.indexOf('  function startTouchDrag('), source.indexOf('  function finishTouchDrag('));
  const distance = source.slice(source.indexOf('  function cellAt('), source.indexOf('  function startDrag('));
  const create = new Function('getComputedStyle', 'gridCell', 'moveBlock', `
    let interactionsEnabled = true, editing = true, previewOnly = false, dragging = null, dragOffset, dragPreview;
    const key = block => block.id, onselect = () => {};
    ${distance}
    ${start}
    return { startTouchDrag, moveTouchDrag, result: () => dragPreview };
  `);
  for (const scale of [0.25, 0.5, 1, 2, 4]) {
    const canvas = { offsetWidth: 1200, offsetHeight: 700, getBoundingClientRect: () => ({ left: 0, top: 0, width: 1200 * scale }) };
    let prevented = false;
    const events = (x, y) => ({ clientX: x, clientY: y, pointerType: 'mouse', isPrimary: true, button: 0, pointerId: 1, preventDefault() { prevented = true; }, stopPropagation() {}, currentTarget: { setPointerCapture() {} } });
    const drag = create(() => ({ paddingLeft:'0', paddingRight:'0', paddingTop:'0', paddingBottom:'0', columnGap:'0', rowGap:'0' }), layout.gridCell, layout.moveBlock);
    drag.startTouchDrag(events(99 * scale, -101 * scale), { id:'text', x:2, y:2, w:2, h:2 }, canvas, 12, 7, true);
    assert.equal(prevented, true, 'pointerdown must suppress native drag cancellation');
    drag.moveTouchDrag(events(101 * scale, -99 * scale));
    assert.deepEqual(drag.result(), { key:'text', x:2, y:2 });
    drag.moveTouchDrag(events(199 * scale, -1 * scale));
    assert.deepEqual(drag.result(), { key:'text', x:3, y:3 });
  }
});

test('fit and width zoom respect viewport dimensions', () => {
  assert.equal(layout.canvasScale(1280, 720, 800, 400, 'fit'), 400 / 720);
  assert.equal(layout.canvasScale(720, 1280, 800, 400, 'fit'), 400 / 1280);
  assert.equal(layout.canvasScale(1280, 720, 800, 400, 'width', 2), 1.25);
});
