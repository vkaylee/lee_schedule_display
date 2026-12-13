import { strict as assert } from 'node:assert';
import { readFileSync } from 'node:fs';
import { compile } from 'svelte/compiler';
import { render } from 'svelte/server';
import * as scheduleHelpers from './display-schedule.js';
import * as layoutHelpers from './display-layout.js';
import * as widgetRegistry from './widgets/registry.js';
import * as i18nHelpers from './i18n.js';
import { displaySaveError } from './api.js';
import { displayDiagnostics } from './display-diagnostics.js';

// Diagnostics expose layout measurements, never employee content or URL credentials.
const diagnosticStatus = { getBoundingClientRect: () => ({ left: 420, width: 260 }) };
const diagnosticRow = {
  hidden: false,
  textContent: 'PRIVATE_EMPLOYEE_CONTACT',
  getBoundingClientRect: () => ({ left: 20, width: 680 }),
  querySelector: () => diagnosticStatus,
};
const diagnosticDocument = {
  querySelectorAll: selector => selector.includes('stylesheet')
    ? [{ href: 'https://example.test/assets/index-test.css?token=PRIVATE_TOKEN' }]
    : [diagnosticRow, { hidden: true }],
};
const diagnosticWindow = {
  navigator: { userAgent: 'Test WebView' },
  innerWidth: 800, innerHeight: 600, devicePixelRatio: 2,
  CSS: { supports: (property, value) => property === 'display' && value === 'grid' },
  getComputedStyle: () => ({ display: 'grid', gridTemplateColumns: '396px 264px' }),
};
const diagnostics = displayDiagnostics(diagnosticDocument, diagnosticWindow);
assert.equal(diagnostics.userAgent, 'Test WebView');
assert.deepEqual(diagnostics.css, ['index-test.css']);
assert.equal(diagnostics.support.grid, true);
assert.equal(diagnostics.support.subgrid, false);
assert.deepEqual(diagnostics.rows, [{ row: 1, width: 680, display: 'grid', columns: '396px 264px', statusOffset: 400, statusWidth: 260 }]);
assert.doesNotMatch(JSON.stringify(diagnostics), /PRIVATE_|example\.test/);
assert.equal(displayDiagnostics(diagnosticDocument, { ...diagnosticWindow, CSS: undefined }).support.grid, false);
const { blockKey, canvasScale, clampPopoverPos, contrastRatio, defaultDisplayLayout, defaultLayoutForGrid, fitBlocksToGrid, gridCell, gridForConfig, gridForResolution, hasInvalidRoomAssignment, moveBlock, placePopover, resizeEdges, validDisplayLayout } = layoutHelpers;

const compositionFixtures = JSON.parse(readFileSync(new URL('../../testdata/widget-composition.json', import.meta.url), 'utf8'));
for (const config of compositionFixtures.valid) assert.equal(layoutHelpers.validDisplayConfig(config), true, JSON.stringify(config));
for (const config of compositionFixtures.invalid) assert.equal(layoutHelpers.validDisplayConfig(config), false, JSON.stringify(config));

// Spacing preserves explicit zero, legacy fallback, and independent properties.
const { spacingEdges, spacingValue, setSpacing, spacingStyle } = layoutHelpers;
assert.deepEqual(spacingEdges(4), { top: 4, right: 4, bottom: 4, left: 4 });
assert.equal(spacingValue({ type: 'status', padding: 0 }, 'padding'), undefined);
assert.equal(spacingValue({ type: 'text', padding: 0 }, 'padding'), 0);
const spacingTarget = { type: 'text', padding: 16, margin: 8, spacing: { margin: 0 } };
assert.equal(spacingValue(spacingTarget, 'padding'), 16);
assert.equal(spacingValue(spacingTarget, 'margin'), 0);
const spaced = setSpacing(spacingTarget, 'padding', { top: 0, right: 2, bottom: 3, left: 4 });
assert.equal(spaced.padding, undefined);
assert.equal(spaced.margin, 8);
assert.deepEqual(spacingTarget.spacing, { margin: 0 }, 'spacing edits are immutable');
assert.equal(spacingStyle(spaced.spacing), 'padding:0px 2px 3px 4px;margin:0px 0px 0px 0px');
const resetSpacing = setSpacing(setSpacing(spaced, 'padding', undefined), 'margin', undefined);
assert.equal(resetSpacing.spacing, undefined);
assert.equal(resetSpacing.margin, undefined, 'reset cannot resurrect legacy value');
for (const bad of [null, [], { padding: null }, { padding: -1 }, { margin: 129 }, { padding: 0.5 }, { padding: '2' }, { padding: { top: 1 } }, { padding: { top: 1, right: 2, bottom: 3, left: 4, extra: 0 } }, { extra: 0 }]) {
  assert.equal(layoutHelpers.validDisplayConfig({ blocks: [], spacing: bad }), false, JSON.stringify(bad));
  assert.equal(validDisplayLayout([{ type: 'clock', x: 0, y: 0, w: 1, h: 1, spacing: bad }]), false);
}
assert.equal(layoutHelpers.validDisplayConfig({ blocks: [], spacing: { padding: 0, margin: { top: 1, right: 2, bottom: 3, left: 4 } } }), true);

const previewStorage = new Map();
const storage = { getItem: key => previewStorage.get(key) ?? null, setItem: (key, value) => previewStorage.set(key, value) };
layoutHelpers.savePreviewScenarios(1, { status: 'empty', other_status: 'unknown' }, storage);
assert.deepEqual(layoutHelpers.loadPreviewScenarios(1, storage), { status: 'empty', other_status: 'unknown' });
assert.deepEqual(layoutHelpers.loadPreviewScenarios(2, storage), {}, 'preview preferences are device-specific');
layoutHelpers.savePreviewScenarios(1, { status: 'invalid', other_status: 'available' }, storage);
assert.deepEqual(layoutHelpers.loadPreviewScenarios(1, storage), { other_status: 'available' }, 'unknown scenarios rejected');
const brokenStorage = { getItem() { throw new Error('blocked'); }, setItem() { throw new Error('quota'); } };
assert.deepEqual(layoutHelpers.loadPreviewScenarios(1, brokenStorage), {});
assert.equal(layoutHelpers.savePreviewScenarios(1, { status: 'empty' }, brokenStorage), false);
assert.deepEqual(layoutHelpers.loadPreviewScenarios(1, { getItem: () => '{bad json' }), {});
assert.deepEqual(layoutHelpers.loadPreviewScenarios(1, { getItem: () => '[]' }), {});
assert.deepEqual(layoutHelpers.loadPreviewScenarios(1, { getItem: () => '{"status":"invalid","other_status":"empty"}' }), { other_status: 'empty' });

// Nested nodes share one identity space and use their immediate parent's grid.
const nestedText = { id: 'layer_nested', type: 'text', text: 'Nested', x: 0, y: 0, w: 2, h: 1 };
const nestedLayout = [{ id: 'layer_group', type: 'container', x: 0, y: 0, w: 6, h: 4, cols: 4, rows: 3, children: [nestedText] }];
assert.equal(validDisplayLayout(nestedLayout), true);
assert.equal(layoutHelpers.validDisplayConfig({ version: 2, blocks: nestedLayout }), true);
assert.equal(layoutHelpers.validDisplayConfig({ blocks: nestedLayout }), false);
assert.equal(layoutHelpers.validDisplayConfig({ version: 3, blocks: [] }), false);
assert.equal(layoutHelpers.validDisplayConfig({ blocks: [null] }), false);
assert.equal(layoutHelpers.validDisplayConfig({ blocks: [], width: 100, height: 0 }), false);
assert.equal(layoutHelpers.validDisplayConfig({ blocks: [], width: 8193, height: 100 }), false);
assert.equal(layoutHelpers.validDisplayConfig({ blocks: [], cols: 12 }), false);
assert.equal(validDisplayLayout([{ ...nestedLayout[0], children: [{ ...nestedText, x: 3 }] }]), false);
assert.equal(validDisplayLayout([...nestedLayout, nestedText]), false);
assert.equal(validDisplayLayout([{ ...nestedText, children: [] }]), false);
assert.equal(validDisplayLayout([{ ...nestedText, type: 'rectangle', text: undefined, color: '' }]), false);
assert.equal(validDisplayLayout([{ ...nestedLayout[0], cols: 33 }]), false);
assert.equal(validDisplayLayout([{ ...nestedLayout[0], children: null }]), false);
assert.equal(validDisplayLayout([{ ...nestedText, text: 'é'.repeat(257) }]), false);
const branch = (child, id) => ({ ...nestedLayout[0], id: `layer_${id}`, cols: 12, rows: 7, children: [child] });
assert.equal(validDisplayLayout([branch(branch(branch(nestedText, 'a'), 'b'), 'c')]), true);
assert.equal(validDisplayLayout([branch(branch(branch(branch(nestedText, 'a'), 'b'), 'c'), 'd')]), false);
assert.equal(validDisplayLayout([{ ...nestedLayout[0], children: Array.from({ length: 32 }, (_, i) => ({ ...nestedText, id: `layer_${i}` })) }]), false);
assert.equal(layoutHelpers.findBlock(nestedLayout, 'layer_nested').parent.id, 'layer_group');
assert.equal(layoutHelpers.findBlock(nestedLayout, 'absent'), null);
const updatedTree = layoutHelpers.updateBlock(nestedLayout, 'layer_nested', b => ({ ...b, text: 'Changed' }));
assert.equal(updatedTree[0].children[0].text, 'Changed');
assert.equal(nestedLayout[0].children[0].text, 'Nested');
assert.equal(layoutHelpers.removeBlock(nestedLayout, 'layer_group').length, 0);
assert.equal(layoutHelpers.removeBlock(nestedLayout, 'layer_nested')[0].children.length, 0);
const peer = { ...nestedText, id: 'layer_peer', x: 8, y: 6, w: 4, h: 1 };
const reparented = layoutHelpers.reparentBlock([...nestedLayout, peer], peer.id, 'layer_group', 12, 7);
assert.equal(reparented.length, 1);
assert.deepEqual(reparented[0].children[1], { ...peer, x: 0, y: 2 });
assert.equal(layoutHelpers.reparentBlock(nestedLayout, 'layer_group', 'layer_group', 12, 7), nestedLayout);
assert.equal(layoutHelpers.reparentBlock([branch(nestedLayout[0], 'outer')], 'layer_outer', 'layer_group', 12, 7)[0].id, 'layer_outer');
const siblings = [{ ...nestedLayout[0], children: [nestedText, { ...nestedText, id: 'layer_second' }] }];
assert.equal(layoutHelpers.reorderBlock(siblings, 'layer_nested', 1)[0].children[1].id, 'layer_nested');
assert.equal(hasInvalidRoomAssignment([{ ...nestedLayout[0], children: [{ id: 'room', type: 'room', roomId: 9 }] }], [], []), true);
assert.equal(hasInvalidRoomAssignment([{ ...nestedLayout[0], children: [{ id: 'room', type: 'room', roomId: 9 }] }], [], [{ id: 'room', type: 'room', roomId: 9 }]), false);
assert.deepEqual(fitBlocksToGrid(nestedLayout, 12, 7, 24, 14)[0].children, [nestedText]);

assert.equal(canvasScale(1080, 1920, 810, 700, 'width'), 0.75);
assert.equal(canvasScale(1080, 1920, 810, 700, 'fit'), 700 / 1920);
assert.equal(canvasScale(1080, 1920, 810, 700, 'width', 1.5), 1.125);
assert.equal(canvasScale(1080, 1920, 0, 700, 'width'), 1);

const rectangle = { x:2, y:2, w:4, h:3 };
assert.deepEqual(moveBlock(rectangle, 2, -1, 7), { x:4, y:1 });
assert.deepEqual(moveBlock(rectangle, 99, 99, 7), { x:8, y:4 });
assert.deepEqual(moveBlock(rectangle, 99, 99, 14, 24), { x:20, y:11 });
assert.deepEqual(moveBlock(rectangle, -99, -99, 7), { x:0, y:0 });
assert.deepEqual(resizeEdges(rectangle, 'nw', -2, -1, 7), { x:0, y:1, w:6, h:4 });
assert.deepEqual(resizeEdges(rectangle, 'se', 20, 20, 7), { x:2, y:2, w:10, h:5 });
assert.deepEqual(resizeEdges(rectangle, 'se', 99, 99, 14, 24), { x:2, y:2, w:22, h:12 });
assert.deepEqual(resizeEdges(rectangle, 'w', 20, 0, 7), { x:5, y:2, w:1, h:3 });

assert.deepEqual(gridForResolution(0, 0), { cols: 12, rows: 7 });
assert.deepEqual(gridForResolution(1920, 1080), { cols: 24, rows: 14 });
assert.deepEqual(gridForResolution(1280, 720), { cols: 24, rows: 14 });
assert.deepEqual(gridForResolution(3840, 2160), { cols: 24, rows: 14 });
assert.deepEqual(gridForResolution(1080, 1920), { cols: 14, rows: 24 });
assert.deepEqual(gridForResolution(1024, 768), { cols: 21, rows: 16 });
assert.deepEqual(gridForResolution(1000, 1000), { cols: 18, rows: 18 });
assert.deepEqual(gridForConfig({ width: 1920, height: 1080, blocks: defaultDisplayLayout }), { cols: 24, rows: 14 });
assert.deepEqual(gridForConfig({ blocks: defaultDisplayLayout }), { cols: 12, rows: 7 });

const hdLayout = defaultLayoutForGrid(24, 14);
assert.equal(validDisplayLayout(hdLayout, 24, 14), true);
assert.deepEqual(hdLayout[0], { type: 'clock', x: 0, y: 0, w: 6, h: 2 });
assert.deepEqual(hdLayout[5], { type: 'footer', x: 0, y: 12, w: 24, h: 2 });

const portraitLayout = fitBlocksToGrid(hdLayout, 24, 14, 14, 24);
assert.equal(validDisplayLayout(portraitLayout, 14, 24), true);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 20, y: 0, w: 4, h: 1 }], 24, 14), true);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 21, y: 0, w: 4, h: 1 }], 24, 14), false);

assert.equal(gridCell(126, 100, 262, 10, 10, 2, 12), 0);
assert.equal(gridCell(132, 100, 262, 10, 10, 2, 12), 1);
assert.equal(gridCell(342, 100, 262, 10, 10, 2, 12), 11);
assert.equal(gridCell(109, 100, 262, 10, 10, 2, 12), -1);
assert.equal(validDisplayLayout(defaultDisplayLayout), true);
assert.equal(validDisplayLayout([]), true);
assert.equal(validDisplayLayout([...defaultDisplayLayout, defaultDisplayLayout[0]]), false);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 11, y: 0, w: 2, h: 1 }]), false);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 0, y: 0, w: 2, h: 1 }, { type: 'clock', x: 1, y: 0, w: 2, h: 1 }]), true);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1, fontSize: 48, align: 'center', padding: 12, margin: 8 }]), true);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1, fontSize: 257 }]), false);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1, align: 'justify' }]), false);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1, padding: -1 }]), false);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1, margin: 129 }]), false);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1 }, { type: 'text', id: 'layer_t2', x: 0, y: 0, w: 2, h: 1 }]), true);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1 }, { type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1 }]), false);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 0, y: 0, w: 1, h: 25 }]), false);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 0.5, y: 0, w: 1, h: 1 }]), false);
assert.equal(validDisplayLayout([{ type: 'unknown', x: 0, y: 0, w: 1, h: 1 }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, bgColor: '#0f172a', textColor: '#f8fafc', accentColor: '#22c55e', fontScale: 115, letterSpacing: 3, padding: 18, align: 'center', valign: 'center', subLayout: 'reverse', hideParts: ['pill', 'kicker', 'title', 'organizer', 'progress'], partStyles: { pill: { textColor: '#abcdef' }, icon: { fontScale: 110 }, state: { textColor: '#ffffff', fontScale: 120 }, kicker: { textColor: '#94a3b8', fontScale: 90 }, title: { textColor: '#123456', fontScale: 140 }, organizer: { fontScale: 85 }, until: { fontScale: 105 }, remaining: { fontScale: 95 }, progress: { textColor: '#22c55e', fontScale: 130 } } }]), true);
assert.equal(validDisplayLayout([{ type: 'clock', x: 0, y: 0, w: 3, h: 1, partStyles: { time: { textColor: '#111111', fontScale: 130 }, zone: { fontScale: 90 } } }]), true);
assert.equal(validDisplayLayout([{ type: 'branding', x: 3, y: 0, w: 9, h: 1, partStyles: { name: { textColor: '#111111', fontScale: 125 } } }]), true);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 0, y: 1, w: 12, h: 1, partStyles: { name: { textColor: '#111111', fontScale: 120 } } }]), true);
assert.equal(validDisplayLayout([{ id: 'upcoming', type: 'upcoming', x: 0, y: 0, w: 6, h: 4, hideParts: ['count', 'title', 'organizer', 'relative', 'duration'], partStyles: { heading: { fontScale: 110 }, time: { textColor: '#111111', fontScale: 115 }, title: { textColor: '#ffffff', fontScale: 100 } } }]), true);
assert.equal(validDisplayLayout([{ type: 'footer', x: 0, y: 6, w: 12, h: 1, partStyles: { status: { textColor: '#f8fafc', fontScale: 110 } } }]), true);
assert.equal(validDisplayLayout([{ type: 'clock', x: 0, y: 0, w: 3, h: 1, hideParts: ['time'] }]), false);
assert.equal(validDisplayLayout([{ type: 'branding', x: 3, y: 0, w: 9, h: 1, hideParts: ['name'] }]), false);
assert.equal(validDisplayLayout([{ id: 'room', type: 'room', x: 0, y: 1, w: 12, h: 1, hideParts: ['name'] }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 2, w: 7, h: 4, hideParts: ['state'] }]), false);
assert.equal(validDisplayLayout([{ id: 'upcoming', type: 'upcoming', x: 7, y: 2, w: 5, h: 4, hideParts: ['heading'] }]), false);
assert.equal(validDisplayLayout([{ id: 'upcoming', type: 'upcoming', x: 7, y: 2, w: 5, h: 4, hideParts: ['time'] }]), false);
assert.equal(validDisplayLayout([{ type: 'footer', x: 0, y: 6, w: 12, h: 1, hideParts: ['status'] }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, partStyles: { unknownPart: { fontScale: 110 } } }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, partStyles: { title: { textColor: 'red' } } }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, partStyles: { title: { fontScale: 59 } } }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, partStyles: { title: { fontScale: 251 } } }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, partStyles: [] }]), false);
assert.equal(validDisplayLayout([{ type: 'text', id: 'layer_t1', x: 0, y: 0, w: 2, h: 1, partStyles: { title: { fontScale: 110 } } }]), false);
assert.equal(validDisplayLayout([{ type: 'rectangle', id: 'layer_r1', x: 0, y: 0, w: 2, h: 1, color: '#ffffff', partStyles: { title: { fontScale: 110 } } }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, bgColor: 'invalid' }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, fontScale: 250 }]), true);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, fontScale: 251 }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, fontScale: 50 }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, letterSpacing: 25 }]), false);
assert.equal(validDisplayLayout([{ id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4, subLayout: 'diagonal' }]), false);
assert.equal(validDisplayLayout([{ type: 'clock', x: 0, y: 0, w: 3, h: 1, hideParts: ['progress'] }]), false);
assert.equal(validDisplayLayout([{ type: 'clock', x: 0, y: 0, w: 3, h: 1, hideParts: ['zone', 'zone'] }]), false);
const roomA = { id: 'room_a', type: 'room', roomId: 1, x: 0, y: 0, w: 2, h: 1 };
const roomB = { ...roomA, id: 'room_b', roomId: 2 };
assert.equal(blockKey({ type: 'clock' }), 'clock');
assert.equal(blockKey(roomA), 'room_a');
const rooms = [{ id: 1, active: false }, { id: 2, active: true }];
assert.equal(hasInvalidRoomAssignment([roomA], rooms, [roomA]), false);
assert.equal(hasInvalidRoomAssignment([{ ...roomA, x: 4 }], rooms, [roomA]), false);
assert.equal(hasInvalidRoomAssignment([{ ...roomA, id: 'new' }], rooms, [roomA]), true);
assert.equal(hasInvalidRoomAssignment([{ ...roomA, type: 'status' }], rooms, [roomA]), true);
assert.equal(hasInvalidRoomAssignment([roomA], rooms, [roomB]), true);
assert.equal(hasInvalidRoomAssignment([roomB], rooms, []), false);
assert.equal(hasInvalidRoomAssignment([{ ...roomA, roomId: undefined }], rooms, []), false);
assert.equal(validDisplayLayout([roomA, roomB]), true);
assert.equal(validDisplayLayout([roomA, { ...roomB, id: roomA.id }]), false);
assert.equal(validDisplayLayout([{ ...roomA, roomId: '1' }]), false);
assert.equal(validDisplayLayout([{ ...roomA, roomId: -1 }]), false);
assert.equal(validDisplayLayout([{ type: 'roomName', id: 'room_label', roomName: 'Conférence · 会議室', x: 0, y: 0, w: 6, h: 1 }]), true);
assert.equal(validDisplayLayout([{ type: 'roomName', id: 'room_label', roomName: '', x: 0, y: 0, w: 6, h: 1 }]), false);
assert.equal(validDisplayLayout([{ type: 'roomName', id: 'room_label', roomName: ' Room ', x: 0, y: 0, w: 6, h: 1 }]), false);
assert.equal(validDisplayLayout([{ type: 'roomName', id: 'room_label', roomName: 'R'.repeat(129), x: 0, y: 0, w: 6, h: 1 }]), false);
assert.equal(validDisplayLayout([{ type: 'roomName', roomName: 'Room', x: 0, y: 0, w: 6, h: 1 }]), false);
assert.equal(validDisplayLayout([{ type: 'roomName', id: 'room_label', roomName: 'Room', roomId: 1, x: 0, y: 0, w: 6, h: 1 }]), false);
assert.equal(validDisplayLayout([{ type: 'clock', roomId: 1, x: 0, y: 0, w: 1, h: 1 }]), false);
assert.equal(validDisplayLayout([{ ...roomA, id: '' }]), false);
assert.equal(contrastRatio('#000000', '#ffffff') > 20, true);
assert.equal(contrastRatio('#777777', '#888888') < 2, true);
assert.equal(contrastRatio('bad', '#ffffff'), null);

const statusBase = { id: 'status', type: 'status', x: 0, y: 0, w: 6, h: 4 };
const stateParts = {
  busy: { visibility: { organizer: false }, partStyles: { title: { textColor: '#123456', fontScale: 100 } } },
  available: { visibility: { title: true, emptyMessage: true }, partStyles: { emptyMessage: { fontScale: 100 } } },
  unknown: { partStyles: { unknownMessage: { textColor: '#abcdef' } } }
};
assert.equal(validDisplayLayout([{ ...statusBase, stateParts }]), true);
for (const invalid of [
  null, [], { empty: {} }, { constructor: {} }, { toString: {} }, { busy: null }, { busy: [] }, { busy: { extra: {} } },
  { busy: { visibility: null } }, { busy: { partStyles: null } },
  { busy: { partStyles: { title: null } } },
  { busy: { partStyles: { title: { textColor: null } } } },
  { busy: { partStyles: { title: { fontScale: null } } } },
  { busy: { visibility: { state: false } } }, { busy: { visibility: { title: null } } },
  { busy: { visibility: { title: 'false' } } }, { unknown: { visibility: { title: true } } },
  { busy: { partStyles: { emptyMessage: { fontScale: 100 } } } },
  { available: { partStyles: { unknownMessage: {} } } },
  { available: { partStyles: { title: { textColor: 'red' } } } },
  { busy: { partStyles: { title: { fontScale: 59 } } } },
  { busy: { partStyles: { title: { fontScale: 251 } } } },
  { busy: { partStyles: { title: { typo: 100 } } } },
]) assert.equal(validDisplayLayout([{ ...statusBase, stateParts: invalid }]), false, JSON.stringify(invalid));
for (const type of ['clock', 'text', 'rectangle']) {
  const sample = type === 'clock' ? { type, x: 0, y: 0, w: 1, h: 1 } : { type, id: 'layer_state', x: 0, y: 0, w: 1, h: 1 };
  assert.equal(validDisplayLayout([{ ...sample, stateParts: {} }]), false, type);
}
assert.equal(validDisplayLayout([{ ...statusBase, hideParts: ['emptyMessage'] }]), false);
assert.equal(validDisplayLayout([{ ...statusBase, partStyles: { unknownMessage: {} } }]), false);

const inheritedStatus = {
  ...statusBase, hideParts: ['title', 'until'],
  partStyles: { title: { textColor: '#112233', fontScale: 140 }, until: { textColor: '#334455', fontScale: 120 } },
  stateParts: {
    busy: { visibility: { title: true }, partStyles: { title: { fontScale: 100 } } },
    available: { visibility: { emptyMessage: true }, partStyles: { until: { textColor: '#ff0000' }, emptyMessage: { fontScale: 100 } } }
  }
};
const originalStatus = JSON.stringify(inheritedStatus);
const resolvedBusy = layoutHelpers.resolveStatusBlock(inheritedStatus, 'Đang họp');
assert.deepEqual(resolvedBusy.partStyles.title, { textColor: '#112233', fontScale: 100 });
assert.equal(resolvedBusy.hideParts.includes('title'), false);
const resolvedAvailable = layoutHelpers.resolveStatusBlock(inheritedStatus, 'Trống');
assert.equal(resolvedAvailable.hideParts.includes('title'), true);
assert.equal(resolvedAvailable.hideParts.includes('emptyMessage'), false);
assert.deepEqual(resolvedAvailable.partStyles.emptyMessage, { textColor: '#334455', fontScale: 100 });
assert.deepEqual(resolvedAvailable.partStyles.until, { textColor: '#ff0000', fontScale: 120 });
const resolvedUnknown = layoutHelpers.resolveStatusBlock(inheritedStatus, undefined);
assert.equal(resolvedUnknown.hideParts.includes('unknownMessage'), true);
assert.deepEqual(resolvedUnknown.partStyles.unknownMessage, inheritedStatus.partStyles.until);
assert.equal(JSON.stringify(inheritedStatus), originalStatus, 'resolver must not mutate persisted block');
assert.equal(layoutHelpers.resolveStatusBlock(roomA, 'Đang họp'), roomA);

const vp = { width: 1280, height: 800 };
const pop = { width: 380, height: 400 };
assert.deepEqual(clampPopoverPos({ x: -50, y: 900 }, pop, vp), { x: 12, y: 388 });
assert.deepEqual(clampPopoverPos({ x: 1200, y: 20 }, pop, vp), { x: 888, y: 20 });

// Places right of widget when space available
assert.deepEqual(
  placePopover({ left: 40, top: 120, right: 440, bottom: 320 }, pop, vp),
  { x: 452, y: 120 }
);
// Falls back to left of widget when right edge is blocked
assert.deepEqual(
  placePopover({ left: 600, top: 120, right: 1100, bottom: 320 }, pop, vp),
  { x: 208, y: 120 }
);
// Falls back below widget when neither left nor right fits
assert.deepEqual(
  placePopover({ left: 200, top: 40, right: 1080, bottom: 200 }, pop, vp, { x: 500, y: 100 }),
  { x: 310, y: 212 }
);
// Falls back above widget when left, right, and below don't fit
assert.deepEqual(
  placePopover({ left: 200, top: 500, right: 1080, bottom: 760 }, pop, vp, { x: 500, y: 600 }),
  { x: 310, y: 88 }
);
// Minimizes overlap when widget covers most of viewport
const giantPos = placePopover({ left: 20, top: 20, right: 1260, bottom: 700 }, pop, vp);
assert.equal(giantPos.y, 388);
// Uses preferred point when avoidRect is null
assert.deepEqual(placePopover(null, pop, vp, { x: 100, y: 150 }), { x: 100, y: 150 });

// ponytail: renders the editor's select in isolation; use browser tests for interactive flows.
const editor = readFileSync(new URL('./DisplayEditor.svelte', import.meta.url), 'utf8');
const nestedStaticRoomTree = [
  { id: 'layer_outer', type: 'container', x: 0, y: 0, w: 12, h: 7, cols: 12, rows: 7, children: [
    { id: 'layer_inner', type: 'container', x: 0, y: 0, w: 12, h: 7, cols: 12, rows: 7, children: [] }
  ] }
];
const addMethod = editor.slice(editor.indexOf('  function add(type) {'), editor.indexOf('  function reorder('));
const addStaticRoomName = new Function('validDisplayLayout', 'fitBlocksToGrid', 'updateBlock', 'roomBlocks', 'defaultDisplayLayout', 'nestedStaticRoomTree', 'layoutHelpers', `
  let canEdit = true;
  const crypto = { getRandomValues: bytes => bytes.fill(1) };
  const t = (vi, en) => en;
  const setMessage = (vi, en) => { message = vi ? [vi, en] : null; };
  const selectLayer = value => { selected = value; selectedNode = layoutHelpers.findBlock(config.blocks, value); block = selectedNode?.block; };
  let config = { version: 2, blocks: nestedStaticRoomTree };
  let selected = 'layer_inner', block = layoutHelpers.findBlock(config.blocks, selected).block;
  let selectedNode = layoutHelpers.findBlock(config.blocks, selected);
  let key = block => block.id || block.type;
  let tree = layoutHelpers.flattenBlocks(config.blocks), grid = { cols: 12, rows: 7 };
  let message = null;
  ${addMethod}
  add('roomName');
  return { config, selected, message };
`)(validDisplayLayout, layoutHelpers.fitBlocksToGrid, layoutHelpers.updateBlock, layoutHelpers.roomBlocks, defaultDisplayLayout, nestedStaticRoomTree, layoutHelpers);
assert.equal(addStaticRoomName.message, null, 'adding Static room name inside selected container should not report depth error');
assert.equal(addStaticRoomName.config.blocks[0].children[0].children[0].roomName, 'Room name', 'new widget retains its non-empty default name');
assert.equal(addStaticRoomName.config.blocks[0].children[0].children[0].type, 'roomName');
const editorMutations = editor.slice(editor.indexOf('  function cleanBlock('), editor.indexOf('  function add('));
const editStatus = new Function('validDisplayLayout', 'updateBlock', `
  let config = { blocks: [${JSON.stringify(inheritedStatus)}] };
  let canEdit = true, roomsStatus = 'ready';
  let selected = 'status', block = config.blocks[0], editState = 'busy';
  const grid = { cols: 12, rows: 7 }, key = b => b.id || b.type;
  const setMessage = () => {};
  ${editorMutations}
  return {
    get: () => config.blocks[0],
    scenario: state => { editState = state; block = config.blocks[0]; },
    style: (part, updates) => { block = config.blocks[0]; setPartStyle(part, updates); },
    visible: (part, value) => { block = config.blocks[0]; togglePart(part, value); },
    reset: (part, property) => { block = config.blocks[0]; resetPartStyle(part, property); },
    resetState: () => { block = config.blocks[0]; resetStateParts(); }
  };
`)(validDisplayLayout, layoutHelpers.updateBlock);
editStatus.style('title', { textColor: '#112233', fontScale: 100 });
assert.deepEqual(editStatus.get().stateParts.busy.partStyles.title, { textColor: '#112233', fontScale: 100 });
assert.equal(editStatus.get().partStyles.title.fontScale, 140);
editStatus.visible('organizer', false);
assert.equal(editStatus.get().stateParts.busy.visibility.organizer, false);
editStatus.scenario('available');
editStatus.style('title', { fontScale: 100 });
assert.equal(editStatus.get().stateParts.available.partStyles.title.fontScale, 100);
assert.equal(editStatus.get().partStyles.title.fontScale, 140, 'state edits preserve legacy common styles');
assert.equal(editStatus.get().stateParts.busy.partStyles.title.fontScale, 100);
editStatus.scenario('busy');
editStatus.reset('title', 'textColor');
assert.deepEqual(editStatus.get().stateParts.busy.partStyles.title, { fontScale: 100 });
editStatus.reset('title', 'fontScale');
assert.equal(editStatus.get().stateParts.busy.partStyles, undefined);
editStatus.visible('title', undefined);
assert.equal(editStatus.get().stateParts.busy.visibility.title, undefined);
editStatus.resetState();
assert.equal(editStatus.get().stateParts.busy, undefined);
assert.equal(editStatus.get().stateParts.available.partStyles.title.fontScale, 100);
const untouchedScope = JSON.stringify(editStatus.get());
editStatus.scenario('unknown');
assert.equal(JSON.stringify(editStatus.get()), untouchedScope, 'switching preview state is not an edit');

const saveScript = editor.slice(editor.indexOf('  async function save()'), editor.indexOf('  async function close()'));
const oversizedDraft = { blocks: [], padding: 'x'.repeat(32768) };
const savedBeforeError = JSON.stringify({ blocks: [] });
const saveDraft = new Function('apiFetch', 'hasInvalidRoomAssignment', 'validDisplayConfig', 'validPresenceBlocks', 'flattenBlocks', 'findBlock', 'updateBlock', 'key', `
  let config = ${JSON.stringify(oversizedDraft)}, saved = ${JSON.stringify(savedBeforeError)};
  let canEdit = true, roomsStatus = 'ready';
  let busy = false, message = '', resolutionPending = false, rooms = [], device = { id: 1 }, csrf = '';
  const setMessage = (vi, en) => { message = en; };
  ${saveScript}
  return async () => { await save(); return { config, saved, busy, message }; };
`)(() => { throw new Error('oversize must not submit'); }, () => false, layoutHelpers.validDisplayConfig, layoutHelpers.validPresenceBlocks, layoutHelpers.flattenBlocks, layoutHelpers.findBlock, layoutHelpers.updateBlock, layoutHelpers.blockKey);
const rejectedDraft = await saveDraft();
assert.deepEqual(rejectedDraft.config, oversizedDraft);
assert.equal(rejectedDraft.saved, savedBeforeError);
assert.equal(rejectedDraft.busy, false);
assert.match(rejectedDraft.message, /32 KiB/);

// ponytail: exercises save state directly; add browser coverage when test-stack recreation is authorized.
const bearerSave = new Function('apiFetch', 'flattenBlocks', 'findBlock', 'updateBlock', 'key', 'displaySaveError', `
  let config = { blocks: [{ type: 'presence', presence: { url: 'https://source', hasBearerToken: true } }] };
  let canEdit = true, roomsStatus = 'ready';
  let saved = JSON.stringify(config), busy = false, message = '', resolutionPending = false, rooms = [], device = { id: 1 }, csrf = '';
  const setMessage = (vi, en) => { message = en; };
  const validDisplayConfig = () => true, validPresenceBlocks = () => true, hasInvalidRoomAssignment = () => false;
  ${saveScript}
  return { save, get: () => ({ config, saved, message }), edit: presence => { config = { ...config, blocks: [{ ...config.blocks[0], presence: { ...config.blocks[0].presence, ...presence } }] }; } };
`);
let finishSave, requestBody;
const bearerDraft = bearerSave((url, options) => { requestBody = JSON.parse(options.body); return new Promise(resolve => { finishSave = resolve; }); }, layoutHelpers.flattenBlocks, layoutHelpers.findBlock, layoutHelpers.updateBlock, layoutHelpers.blockKey, displaySaveError);
bearerDraft.edit({ url: 'http://new-source' });
await bearerDraft.save();
assert.match(bearerDraft.get().message, /Replace or clear/);
bearerDraft.edit({ bearerToken: 'invalid token' });
await bearerDraft.save();
assert.match(bearerDraft.get().message, /Invalid Bearer/);
bearerDraft.edit({ bearerToken: 'test-token==' });
const pendingBearerSave = bearerDraft.save();
assert.equal(requestBody.blocks[0].presence.bearerToken, 'test-token==');
bearerDraft.edit({ bearerToken: 'newer-token', url: 'http://later-source' });
finishSave({ ok: true });
await pendingBearerSave;
assert.equal(bearerDraft.get().config.blocks[0].presence.bearerToken, 'newer-token');
assert.equal(bearerDraft.get().config.blocks[0].presence.url, 'http://later-source');
assert.equal(JSON.parse(bearerDraft.get().saved).blocks[0].presence.bearerToken, undefined);
assert.equal(JSON.parse(bearerDraft.get().saved).blocks[0].presence.hasBearerToken, true);
assert.match(bearerDraft.get().message, /unsaved changes remain/);
bearerDraft.edit({ bearerToken: '' });
const clearingBearer = bearerDraft.save();
assert.equal(requestBody.blocks[0].presence.bearerToken, '');
finishSave({ ok: true });
await clearingBearer;
assert.equal(bearerDraft.get().config.blocks[0].presence.bearerToken, undefined);
assert.equal(bearerDraft.get().config.blocks[0].presence.hasBearerToken, false);
assert.equal(JSON.parse(bearerDraft.get().saved).blocks[0].presence.hasBearerToken, false);
const beforeFailedSave = JSON.stringify(bearerDraft.get());
const keepingBearer = bearerDraft.save();
assert.equal(Object.hasOwn(requestBody.blocks[0].presence, 'bearerToken'), false);
finishSave(new Response('source credential storage unavailable\n', { status: 503 }));
await keepingBearer;
assert.match(bearerDraft.get().message, /Bearer token.*PRESENCE_TOKEN_KEY/);
assert.match(bearerDraft.get().message, /draft is preserved/);
const beforeFailure = JSON.parse(beforeFailedSave);
assert.deepEqual(bearerDraft.get().config, beforeFailure.config);
assert.equal(bearerDraft.get().saved, beforeFailure.saved);
const unreadableError = bearerDraft.save();
finishSave({ ok: false, status: 502, text: () => Promise.reject(new Error('unreadable response')) });
await unreadableError;
assert.match(bearerDraft.get().message, /HTTP 502/);
bearerDraft.edit({ bearerToken: 'a'.repeat(4097) });
await bearerDraft.save();
assert.match(bearerDraft.get().message, /Invalid Bearer/);
assert.match(editor, /type="password" autocomplete="off" maxlength="4096"/);
assert.match(editor, /Bearer token is transmitted unencrypted over HTTP and may be intercepted/);

// ponytail: exercises request state directly; add browser coverage when authorized.
const presenceTestScript = editor.slice(editor.indexOf('  async function testPresence()'), editor.indexOf('  function presenceTestError('));
const presenceTestHarness = new Function('apiFetch', 'validPresenceBlocks', `
  let canEdit = true, isAdmin = true, testBusy = false, testResult = null, testId = 0, selected = 'presence';
  let device = { id: 7 }, csrf = 'csrf', block = { type: 'presence', presence: { employees: [{ id: '001' }], bearerToken: 'secret' } };
  let testDraft = JSON.stringify(block.presence);
  ${presenceTestScript}
  return { testPresence, get: () => ({ testBusy, testResult }), edit: () => { block.presence.employees[0].id = '002'; testDraft = JSON.stringify(block.presence); testId++; testBusy = false; testResult = null; } };
`);
let finishPresence, presenceRequest;
const presenceDraft = presenceTestHarness((url, options) => { presenceRequest = { url, ...options }; return new Promise(resolve => { finishPresence = resolve; }); }, () => true);
const pendingPresence = presenceDraft.testPresence();
assert.equal(presenceDraft.get().testBusy, true);
assert.equal(presenceRequest.url, '/api/devices/7/presence/test');
assert.equal(JSON.parse(presenceRequest.body).bearerToken, 'secret');
assert.equal(presenceRequest.headers['X-CSRF-Token'], 'csrf');
presenceDraft.edit();
finishPresence({ ok: true, json: async () => ({ ok: true, employeeId: '001', date: '2026-01-01', present: true }) });
await pendingPresence;
assert.equal(presenceDraft.get().testResult, null);
const failedPresence = presenceDraft.testPresence();
finishPresence({ ok: true, json: async () => ({ ok: false, error: 'source_timeout' }) });
await failedPresence;
assert.equal(presenceDraft.get().testResult.error, 'source_timeout');
const successfulPresence = presenceDraft.testPresence();
finishPresence({ ok: true, json: async () => ({ ok: true, employeeId: '002', date: '2026-01-01', present: false }) });
await successfulPresence;
assert.deepEqual(presenceDraft.get().testResult, { employeeId: '002', date: '2026-01-01', present: false });

const roomSelect = editor.match(/<select\b[^>]*?onchange=\{\(e\) => replace\(selected, \{ roomId:[^]*?<\/select>/)?.[0];
assert.ok(roomSelect, 'widget room select exists');
const source = `<script>let { block, rooms, roomsStatus = 'ready' } = $props(); const t = (vi, en) => en; const replace = () => {}; let selected = '';</script>${roomSelect}`;
const compiled = compile(source, { generate: 'server' }).js.code;
// eslint-disable-next-line svelte/no-svelte-internal -- test renders extracted template snippet compiled with generate:'server'
const server = await import('svelte/internal/server');
const RoomSelect = new Function('$', compiled.replace("import * as $ from 'svelte/internal/server';", '').replace('export default function', 'return function'))(server);
const roomOptions = [{ id: 1, name: 'Alpha', active: true }, { id: 2, name: 'Beta', active: false }];
for (const [roomId, expected] of [[1, 'Alpha'], [2, 'Beta — Unavailable'], [3, '#3 — Unavailable'], [undefined, 'Select room']]) {
  const { body } = render(RoomSelect, { props: { block: { roomId }, rooms: roomOptions } });
  assert.match(body, new RegExp(`<option[^>]*selected=""[^>]*>${expected}</option>`));
}

// ponytail: checks explicit widget typography rules across widget components; use browser tests for computed layout and clipping.
const widgetFiles = {
  clock: readFileSync(new URL('./widgets/ClockWidget.svelte', import.meta.url), 'utf8'),
  branding: readFileSync(new URL('./widgets/BrandingWidget.svelte', import.meta.url), 'utf8'),
  room: readFileSync(new URL('./widgets/RoomWidget.svelte', import.meta.url), 'utf8'),
  roomName: readFileSync(new URL('./widgets/RoomWidget.svelte', import.meta.url), 'utf8'),
  status: readFileSync(new URL('./widgets/StatusWidget.svelte', import.meta.url), 'utf8'),
  upcoming: readFileSync(new URL('./widgets/UpcomingWidget.svelte', import.meta.url), 'utf8'),
  footer: readFileSync(new URL('./widgets/FooterWidget.svelte', import.meta.url), 'utf8'),
  presence: readFileSync(new URL('./widgets/PresenceWidget.svelte', import.meta.url), 'utf8'),
};
const widgetCss = Object.values(widgetFiles).join('\n');
for (const selector of ['clock', 'clock-zone', 'clock-date', 'widget-eyebrow', 'branding-name', 'room-eyebrow', 'room-name', 'status-pill', 'state', 'status-booking-kicker', 'status-booking-title', 'status-booking-organizer', 'status-until', 'status-remaining', 'status-note', 'kicker', 'upcoming-count', 'upcoming-range', 'upcoming-title', 'upcoming-sep', 'upcoming-organizer', 'upcoming-relative', 'upcoming-duration', 'upcoming-empty', 'footer-row', 'footer-badge', 'footer-zone', 'presence-kicker', 'presence-count', 'presence-name', 'presence-id', 'presence-badge', 'presence-empty', 'presence-more']) {
  assert.match(widgetCss, new RegExp(`\\.${selector}\\s*\\{[^}]*font-size:\\s*calc\\([^;]*var\\(--w-font-scale, 1\\)`), `${selector} must scale`);
}

import * as cameraHelpers from './editor-camera.js';
function compileComponent(relPath, extraArgs = {}) {
  const raw = readFileSync(new URL(relPath, import.meta.url), 'utf8');
  let code = compile(raw, { generate: 'server' }).js.code
    .replace("import * as $ from 'svelte/internal/server';", '')
    .replace('export default function', 'return function');
  const names = ['$'];
  const values = [server];
  for (const [pattern, name, value] of [
    [/import \{([^}]+)\} from ['"]svelte['"];/, 'svelteLifecycle', { onMount() {}, untrack: fn => fn() }],
    [/import \{([^}]+)\} from ['"][^'"]*editor-camera\.js['"];/, 'cameraHelpers', cameraHelpers],
    [/import Icon from ['"][^'"]*Icon\.svelte['"];/, 'Icon', extraArgs.Icon],
    [/import WidgetNode from ['"][^'"]*WidgetNode\.svelte['"];/, 'WidgetNode', extraArgs.WidgetNode],
    [/import PresenceWidget from ['"]\.\/PresenceWidget\.svelte['"];/, 'PresenceWidget', extraArgs.PresenceWidget],
    [/import ClockWidget from ['"]\.\/(?:widgets\/)?ClockWidget\.svelte['"];/, 'ClockWidget', extraArgs.ClockWidget],
    [/import BrandingWidget from ['"]\.\/(?:widgets\/)?BrandingWidget\.svelte['"];/, 'BrandingWidget', extraArgs.BrandingWidget],
    [/import RoomWidget from ['"]\.\/(?:widgets\/)?RoomWidget\.svelte['"];/, 'RoomWidget', extraArgs.RoomWidget],
    [/import StatusWidget from ['"]\.\/(?:widgets\/)?StatusWidget\.svelte['"];/, 'StatusWidget', extraArgs.StatusWidget],
    [/import UpcomingWidget from ['"]\.\/(?:widgets\/)?UpcomingWidget\.svelte['"];/, 'UpcomingWidget', extraArgs.UpcomingWidget],
    [/import FooterWidget from ['"]\.\/(?:widgets\/)?FooterWidget\.svelte['"];/, 'FooterWidget', extraArgs.FooterWidget],
    [/import \{([^}]+)\} from ['"][^'"]*display-schedule\.js['"];/, 'scheduleHelpers', scheduleHelpers],
    [/import \{([^}]+)\} from ['"][^'"]*display-layout\.js['"];/, 'layoutHelpers', layoutHelpers],
    [/import \{([^}]+)\} from ['"][^'"]*registry\.js['"];/, 'widgetRegistry', widgetRegistry],
    [/import \{([^}]+)\} from ['"][^'"]*i18n\.js['"];/, 'i18nHelpers', i18nHelpers],
  ]) {
    if (pattern.test(code)) {
      code = code.replace(pattern, typeof value === 'function' ? '' : `const {$1} = ${name};`);
      names.push(name);
      values.push(value);
    }
  }
  return new Function(...names, code)(...values);
}
const SpacingControlComp = compileComponent('./SpacingControl.svelte');
const controlHTML = render(SpacingControlComp, { props: { target: spaced, language: 'en', onchange() {} } }).body;
assert.match(controlHTML, /Padding \(px\)/);
assert.match(controlHTML, /All sides/);
assert.match(controlHTML, /Bottom/);
assert.match(controlHTML, /aria-pressed="false"/);
assert.match(controlHTML, /Individual sides/);
assert.match(controlHTML, /Linked/);
const spacingControlSource = readFileSync(new URL('./SpacingControl.svelte', import.meta.url), 'utf8');
const spacingControl = new Function('spacingEdges', 'spacingValue', 'setSpacing', `
  let target = ${JSON.stringify(spaced)};
  let linked = { padding: false, margin: true };
  const onchange = next => target = next;
  ${spacingControlSource.slice(spacingControlSource.indexOf('  function toggle'), spacingControlSource.indexOf('</script>'))}
  return { toggle, update, get: () => target };
`)(spacingEdges, spacingValue, setSpacing);
spacingControl.toggle('padding');
assert.equal(spacingControl.get().spacing.padding, 0, 'link uses top edge');
spacingControl.toggle('padding');
spacingControl.update('padding', 'left', { value: '7', valueAsNumber: 7, validity: {} });
assert.deepEqual(spacingControl.get().spacing.padding, { top: 0, right: 0, bottom: 0, left: 7 });
spacingControl.update('padding', 'top', { value: '129', valueAsNumber: 129, validity: {} });
assert.equal(spacingControl.get().spacing.padding.top, 0, 'invalid input cannot change config');
spacingControl.update('padding', 'top', { value: '', valueAsNumber: NaN, validity: { badInput: false } });
assert.equal(spacingControl.get().spacing.padding.left, 7, 'blank edge cannot erase sibling values');
spacingControl.toggle('padding');
spacingControl.update('padding', 'top', { value: '', valueAsNumber: NaN, validity: { badInput: false } });
assert.equal(spacingControl.get().spacing.padding, undefined, 'blank linked value restores default');
const IconComp = compileComponent('./Icon.svelte');
const BannerComp = compileComponent('./Banner.svelte', { Icon: IconComp });
for (const [kind, expectedRole] of [['error', 'alert'], ['success', 'status'], ['warning', 'status'], ['info', 'status']]) {
  const bannerHTML = render(BannerComp, { props: { kind, text: '<fixture & text>', class: 'header-alert' } }).body;
  assert.match(bannerHTML, new RegExp(`role="${expectedRole}"`), `${kind} banner keeps its live-region role`);
  assert.match(bannerHTML, /&lt;fixture &amp; text>/, 'banner text remains escaped');
  assert.match(bannerHTML, /header-alert/, 'caller styling hook remains available');
  assert.match(bannerHTML, /<svg[^>]*aria-hidden="true"/, 'banner keeps its decorative icon');
}
assert.match(render(BannerComp, { props: { kind: 'error', role: 'status', text: 'fixture' } }).body, /role="status"/, 'explicit role takes precedence');
for (const kind of ['unknown', 'constructor', 'toString', '__proto__']) {
  const html = render(BannerComp, { props: { kind, text: 'Unknown kind fixture' } }).body;
  assert.match(html, /Unknown kind fixture/);
  assert.match(html, /role="status"/);
  assert.doesNotMatch(html, /function|\[native code\]|\[object Object\]/, 'unknown kinds must not leak inherited object members into rendered markup');
}
const widgetComps = {
  Icon: IconComp,
  PresenceWidget: compileComponent('./widgets/PresenceWidget.svelte', { Icon: IconComp }),
  ClockWidget: compileComponent('./widgets/ClockWidget.svelte', { Icon: IconComp }),
  BrandingWidget: compileComponent('./widgets/BrandingWidget.svelte', { Icon: IconComp }),
  RoomWidget: compileComponent('./widgets/RoomWidget.svelte', { Icon: IconComp }),
  StatusWidget: compileComponent('./widgets/StatusWidget.svelte', { Icon: IconComp }),
  UpcomingWidget: compileComponent('./widgets/UpcomingWidget.svelte', { Icon: IconComp }),
  FooterWidget: compileComponent('./widgets/FooterWidget.svelte', { Icon: IconComp }),
};
let WidgetNodeComp;
WidgetNodeComp = compileComponent('./widgets/WidgetNode.svelte', { ...widgetComps, WidgetNode: (...args) => WidgetNodeComp(...args) });
const DisplayCanvasComp = compileComponent('./DisplayCanvas.svelte', { WidgetNode: WidgetNodeComp });
const nestedRendered = render(DisplayCanvasComp, { props: { config: { version: 2, blocks: nestedLayout }, language: 'en' } });
assert.match(nestedRendered.body, /Nested/);
assert.match(nestedRendered.body, /child-grid/);
const zeroPadding = render(DisplayCanvasComp, { props: { config: { version: 2, blocks: [{ ...nestedLayout[0], padding: 0 }] }, language: 'en' } });
assert.match(zeroPadding.body, /padding:0px/);
const spacingConfig = { version: 2, width: 1920, height: 1080, spacing: { padding: 0, margin: { left: 4, bottom: 3, right: 2, top: 1 } }, blocks: [
  { ...nestedLayout[0], spacing: { padding: 0, margin: 4 }, children: [{ ...nestedText, spacing: { padding: { top: 1, right: 2, bottom: 3, left: 4 }, margin: 0 } }] },
  { type: 'rectangle', id: 'layer_spacing_rect', x: 3, y: 0, w: 2, h: 2, color: '#ffffff', spacing: { padding: 0, margin: 8 } },
  { type: 'clock', x: 5, y: 0, w: 2, h: 2, spacing: { padding: 0, margin: 2 } }
] };
// Geometry actions use browser-shaped nodes; Playwright verifies actual CSS clipping.
function clippingAction(path, start, end, scope) {
  const source = readFileSync(new URL(path, import.meta.url), 'utf8');
  const observers = [];
  class Observer {
    constructor(measure) { this.measure = measure; observers.push(this); }
    observe() {}
    disconnect() {}
  }
  const frames = new Map();
  let frame = 0;
  const action = new Function(...Object.keys(scope), 'ResizeObserver', 'MutationObserver', 'requestAnimationFrame', 'cancelAnimationFrame', 'getComputedStyle', 'document', `${source.slice(source.indexOf(start), source.indexOf(end))}; return ${start.trim().split(' ')[1].split('(')[0]};`)(...Object.values(scope), Observer, Observer, fn => { frames.set(++frame, fn); return frame; }, id => frames.delete(id), node => node.style || {}, { fonts: { addEventListener() {}, removeEventListener() {} } });
  return { action, flush() { const pending = [...frames.values()]; frames.clear(); pending.forEach(fn => fn()); }, resize() { observers.forEach(o => o.measure()); this.flush(); } };
}
let screenClipped = false;
const screenProbe = clippingAction('./DisplayCanvas.svelte', '  function warnScreenClipping(', '  const key =', { editing: true, setScreenClipped: value => screenClipped = value });
const screenFrame = { clientWidth: 200, clientHeight: 160, scrollWidth: 356, scrollHeight: 336 };
const screenNode = { parentElement: screenFrame, clientWidth: 256, clientHeight: 256, style: { paddingLeft: '128', paddingRight: '128', paddingTop: '128', paddingBottom: '128', columnGap: '0', rowGap: '0', gridTemplateColumns: '0 0', gridTemplateRows: '0 0' } };
const screenAction = screenProbe.action(screenNode);
screenProbe.flush();
assert.equal(screenClipped, true, 'oversized screen spacing warns outside clipped canvas');
screenFrame.scrollWidth = 200; screenFrame.scrollHeight = 160;
screenNode.clientWidth = 200; screenNode.clientHeight = 160;
screenNode.style.paddingLeft = screenNode.style.paddingRight = screenNode.style.paddingTop = screenNode.style.paddingBottom = '0';
screenProbe.resize();
assert.equal(screenClipped, false, 'screen warning clears after spacing fits');
screenAction.destroy();
const reports = [];
const widgetProbe = clippingAction('./widgets/WidgetNode.svelte', '  function warnClipping(', '  const hasPart =', { editing: true, clipped: {}, block: { type: 'rectangle' }, onclipping: (...args) => reports.push(args) });
const allocation = { classList: { contains: () => true }, clientWidth: 100, clientHeight: 80 };
const widgetNode = { parentElement: allocation, offsetWidth: 80, offsetHeight: 60, scrollHeight: 60, clientHeight: 60, scrollWidth: 80, clientWidth: 80, style: { marginLeft: '128', marginRight: '128', marginTop: '128', marginBottom: '128' }, querySelectorAll: () => [] };
const widgetAction = widgetProbe.action(widgetNode, 'rect');
widgetProbe.flush();
assert.deepEqual(reports.at(-1), ['rect', true, 'rectangle'], 'margin clipping is reported outside widget');
widgetNode.style.marginLeft = widgetNode.style.marginRight = widgetNode.style.marginTop = widgetNode.style.marginBottom = '0';
widgetProbe.resize();
assert.deepEqual(reports.at(-1), ['rect', false, 'rectangle'], 'warning clears when margins fit');
widgetAction.destroy();
assert.equal(reports.at(-1)[1], false, 'removed widgets clear their warning');
const spacingSnapshot = JSON.stringify(spacingConfig);
const spacingHTML = render(DisplayCanvasComp, { props: { config: spacingConfig, language: 'en' } }).body;
assert.match(spacingHTML, /screen-frame[^>]*grid-template-columns:minmax\(0,4px\) minmax\(0,1fr\) minmax\(0,2px\)/);
assert.match(spacingHTML, /class="allocation [^"]*\bspaced\b/);
assert.equal(gridCell(10, 0, 5, 10, 10, 0, 4), 0, 'collapsed grid has finite coordinates');
assert.equal(gridCell(14, 0, 5, 10, 10, 2, 4), 2, 'zero-sized tracks retain CSS gap pitch');
assert.match(spacingHTML, /padding:0px 0px 0px 0px/);
assert.match(spacingHTML, /padding:1px 2px 3px 4px;margin:0px 0px 0px 0px/);
assert.match(spacingHTML, /background:#ffffff;padding:0px 0px 0px 0px;margin:8px 8px 8px 8px/);
assert.equal(JSON.stringify(spacingConfig), spacingSnapshot);
assert.equal(validDisplayLayout(spacingConfig.blocks, 24, 14), true, 'all widget kinds accept spacing');
// ponytail: renders editor sample data through the real canvas; browser checks cover switching controls.
const previewScript = editor.slice(editor.indexOf('  let previewLanguage ='), editor.indexOf('  const setMessage ='));
const previewSource = `<script>
  let { rooms, previewScenario, config, language = 'en', device = {} } = $props();
  let selected = config.blocks[0].id || config.blocks[0].type;
  let block = config.blocks[0];
  let zone = 'UTC';
  let tree = config.blocks.map(block => ({ block }));
  ${previewScript}
</script>
<DisplayCanvas {config} data={previewData} statuses={previewStatuses} {statusPreview} {selected} editing scheduleNow={previewNow} language={previewLanguage} zone="UTC" />`;
const previewCode = compile(previewSource, { generate: 'server' }).js.code
  .replace("import * as $ from 'svelte/internal/server';", '')
  .replace('export default function', 'return function');
const Preview = new Function('$', 'DisplayCanvas', previewCode)(server, DisplayCanvasComp);
const previewConfig = { blocks: [
  { type: 'status', roomId: 1, x: 0, y: 0, w: 6, h: 4 },
  { type: 'upcoming', roomId: 1, x: 6, y: 0, w: 6, h: 4 },
] };
for (const [previewScenario, expected, absent] of [
  ['busy', /In meeting/, /Free until/],
  ['available', /Available[^]*Design Review Q4[^]*Free until/, /Weekly Product Sync|status-progress/],
  ['empty', /Available[^]*No upcoming meetings/, /Weekly Product Sync|Design Review Q4|status-progress/],
  ['unknown', /Unknown[^]*Awaiting server verification/, /Weekly Product Sync|Design Review Q4|Free until|status-progress/],
]) {
  const html = render(Preview, { props: { config: previewConfig, rooms: roomOptions, previewScenario } }).body;
  const statusHTML = html.split('data-block-key="status"')[1].split('</section>')[0];
  assert.match(statusHTML, expected, previewScenario);
  assert.doesNotMatch(statusHTML, absent, previewScenario);
  const upcomingHTML = html.split('data-block-key="upcoming"')[1].split('</section>')[0];
  assert.match(upcomingHTML, /Design Review Q4/, 'upcoming sample stays unchanged');
  const inactive = render(Preview, { props: { config: previewConfig, rooms: [{ ...roomOptions[0], active: false }], previewScenario } }).body;
  assert.match(inactive, /Unknown/);
  assert.doesNotMatch(inactive, /Weekly Product Sync|Design Review Q4/);
}
const noteConfig = { blocks: [{ ...inheritedStatus, roomId: 1 }] };
const emptyNote = render(Preview, { props: { config: noteConfig, rooms: roomOptions, previewScenario: 'empty' } }).body;
assert.match(emptyNote, /No upcoming meetings/);
assert.match(emptyNote, /--p-emptyMessage-fg:#334455;--p-emptyMessage-scale:1/);
assert.doesNotMatch(render(Preview, { props: { config: noteConfig, rooms: roomOptions, previewScenario: 'unknown' } }).body, /Awaiting server verification/);
const busyOverride = render(Preview, { props: { config: noteConfig, rooms: roomOptions, previewScenario: 'busy' } }).body;
assert.match(busyOverride, /Weekly Product Sync/);
assert.match(busyOverride, /--p-title-fg:#112233;--p-title-scale:1/);
const nowSec = 1_700_000_000;
const scopedConfig = { version: 2, blocks: [
  { type: 'container', id: 'layer_preview', x: 0, y: 0, w: 12, h: 7, cols: 12, rows: 7, children: [
    { type: 'status', id: 'selected_status', roomId: 1, x: 0, y: 0, w: 4, h: 4 },
    { type: 'status', id: 'other_status', roomId: 1, x: 4, y: 0, w: 4, h: 4 },
    { type: 'upcoming', id: 'upcoming', roomId: 1, x: 8, y: 0, w: 4, h: 4 },
    { type: 'room', id: 'room', roomId: 1, x: 0, y: 4, w: 12, h: 1 }
  ] }
] };
const scopedProps = {
  config: scopedConfig, editing: true, selected: 'selected_status', language: 'en', scheduleNow: nowSec,
  data: { rooms: { 1: { room: 'Alpha', entries: [
    { starts: nowSec - 60, ends: nowSec + 600, title: 'Current meeting' },
    { starts: nowSec + 1200, ends: nowSec + 1800, title: 'Next meeting' }
  ] } } }, statuses: { 1: 'Đang họp' }
};
const widgetHTML = (html, id) => html.split(`data-block-key="${id}"`)[1].split('</section>')[0];
const originalScopedHTML = render(DisplayCanvasComp, { props: scopedProps }).body;
const scopedBefore = JSON.stringify(scopedProps);
for (const [status, entries, expected] of [
  ['Trống', [], /Available[^]*No upcoming meetings/],
  ['Không xác định', [], /Unknown[^]*Awaiting server verification/],
  ['Trống', scopedProps.data.rooms[1].entries.slice(1), /Available[^]*Next meeting[^]*Free until/]
]) {
  const html = render(DisplayCanvasComp, { props: { ...scopedProps, statusPreview: { key: 'selected_status', status, entries } } }).body;
  assert.match(widgetHTML(html, 'selected_status'), expected, 'selected nested status uses its preview');
  for (const id of ['other_status', 'upcoming', 'room']) {
    assert.equal(widgetHTML(html, id), widgetHTML(originalScopedHTML, id), `${id} sharing room stays unchanged`);
  }
}
const rememberedPreview = layoutHelpers.loadPreviewScenarios(1, storage);
const rememberedHTML = render(DisplayCanvasComp, { props: { ...scopedProps, previewScenario: rememberedPreview.other_status } }).body;
assert.match(widgetHTML(rememberedHTML, 'selected_status'), /Preview:[^]*Available — upcoming meetings/, 'quick trigger shows remembered choice');
assert.doesNotMatch(widgetHTML(rememberedHTML, 'other_status'), /Preview:/, 'unselected status has no quick preview control');
assert.doesNotMatch(render(DisplayCanvasComp, { props: { ...scopedProps, editing: false } }).body, /Preview:/, 'public display has no quick preview control');
assert.equal(JSON.stringify(scopedProps), scopedBefore, 'preview does not mutate config or room data');
const movedSelection = { ...scopedProps, selected: 'other_status' };
assert.equal(render(DisplayCanvasComp, { props: { ...movedSelection, statusPreview: { key: 'selected_status', status: 'Trống', entries: [] } } }).body,
  render(DisplayCanvasComp, { props: movedSelection }).body, 'preview cannot affect a widget after selection changes');
assert.equal(render(DisplayCanvasComp, { props: { ...scopedProps, editing: false, statusPreview: { key: 'selected_status', status: 'Trống', entries: [] } } }).body,
  render(DisplayCanvasComp, { props: { ...scopedProps, editing: false } }).body, 'public display ignores editor preview');
const multiRoom = render(DisplayCanvasComp, { props: {
  config: { blocks: [
    { ...inheritedStatus, id: 'busy_room', roomId: 1 },
    { ...inheritedStatus, id: 'empty_room', roomId: 2 },
    { ...statusBase, id: 'missing_room', roomId: 3, stateParts: { unknown: { visibility: { unknownMessage: false } } } }
  ] },
  data: { rooms: {
    1: { entries: [{ starts: nowSec - 60, ends: nowSec + 600, private: true, title: 'Secret title', organizer: 'Secret organizer' }] },
    2: { entries: [] }
  } },
  statuses: { 1: 'Đang họp', 2: 'Trống' }, scheduleNow: nowSec, language: 'en'
} }).body;
assert.match(multiRoom, /Private meeting/);
assert.match(multiRoom, /No upcoming meetings/);
assert.match(multiRoom, /Unknown/);
assert.doesNotMatch(multiRoom, /Secret title|Secret organizer|Awaiting server verification/);
assert.equal((multiRoom.match(/class="status-progress\s/g) || []).length, 1);
for (const [scenario, parts] of Object.entries(widgetRegistry.statusScenarios)) {
  assert.deepEqual(widgetRegistry.WIDGET_DEFS.status.parts.filter(p => parts.includes(p.id)).map(p => p.id).sort(), [...parts].sort(), scenario);
}
assert.equal(widgetRegistry.widgetStyleParts.status.includes('emptyMessage'), false);
assert.equal(widgetRegistry.widgetHideParts.status.includes('unknownMessage'), false);
assert.deepEqual(widgetRegistry.widgetStyleParts.roomName, widgetRegistry.widgetStyleParts.room);
assert.deepEqual(widgetRegistry.widgetHideParts.roomName, widgetRegistry.widgetHideParts.room);
assert.equal(validDisplayLayout([{ id: 'room_name', type: 'roomName', roomName: 'Conférence', x: 0, y: 0, w: 6, h: 1, roomId: 1 }]), false);
assert.equal(validDisplayLayout([{ id: 'room_name', type: 'roomName', roomName: 'Conférence', x: 0, y: 0, w: 6, h: 1, partStyles: { name: { textColor: '#0369a1', fontScale: 115 } }, hideParts: ['accentBar'] }]), true);
const standaloneRoomName = render(DisplayCanvasComp, { props: {
  config: { blocks: [{ id: 'room_name', type: 'roomName', roomName: 'Building C', x: 0, y: 0, w: 12, h: 1 }] },
  data: { rooms: {} }, statuses: {}, language: 'en'
} }).body;
assert.equal(validDisplayLayout([{ id: 'room_name', type: 'roomName', roomName: 'Building C\\nNorth Wing', x: 0, y: 0, w: 12, h: 1 }]), true, 'static room names may contain line breaks');
const multilineRoomName = render(widgetComps.RoomWidget, { props: { block: { type: 'roomName', roomName: 'Building C\\nNorth Wing' }, roomData: null, language: 'en' } }).body;
assert.match(multilineRoomName, /Building C[\s\S]*North Wing/);
assert.doesNotMatch(multilineRoomName, /Building C[\s\S]*·/);
const longStaticRoomName = render(widgetComps.RoomWidget, { props: { block: { type: 'roomName', roomName: 'First line\nSecond line\nA very long third line that should wrap within the available width' }, language: 'en' } }).body;
assert.match(longStaticRoomName, /First line[\s\S]*Second line[\s\S]*A very long third line/);
assert.doesNotMatch(longStaticRoomName, /tw:line-clamp-2/, 'static room names must not be limited to two lines');
const dynamicRoomName = render(widgetComps.RoomWidget, { props: { block: { type: 'room', roomId: 1 }, roomData: { room: 'Meeting room' }, language: 'en' } }).body;
assert.doesNotMatch(dynamicRoomName, /tw:line-clamp-2/, 'dynamic room names must not be limited to two lines');
assert.match(editor, /<textarea rows="2" maxlength="128"[^>]*value=\\{block\\.roomName \\|\\| ''\\}[^>]*oninput=/, 'static room name editor accepts multiline text');
assert.match(editor, /Displayed room name/);
assert.match(standaloneRoomName, /widget-roomName\b/, 'static room widget exposes its type class');
assert.match(widgetFiles.roomName, /\.block\.widget-roomName::before\)\s*\{[^}]*content:\s*''/, 'static room accent bar targets the rendered class');
assert.match(standaloneRoomName, /Building C/);
const customEyebrow = render(widgetComps.RoomWidget, { props: { block: { type: 'roomName', roomName: 'Room', eyebrowLabel: 'FLOOR TWO' }, language: 'en' } }).body;
assert.match(customEyebrow, /FLOOR TWO/);
assert.doesNotMatch(customEyebrow, /MEETING ROOM/);
assert.equal(validDisplayLayout([{ id: 'room_name', type: 'roomName', roomName: 'Room', eyebrowLabel: 'FLOOR TWO', x: 0, y: 0, w: 6, h: 1 }]), true);
assert.equal(validDisplayLayout([{ id: 'room_name', type: 'roomName', roomName: 'Room', eyebrowLabel: 'é'.repeat(65), x: 0, y: 0, w: 6, h: 1 }]), false);
assert.match(standaloneRoomName, /MEETING ROOM/);
assert.doesNotMatch(standaloneRoomName, /No room selected|Room unavailable/);

const staleCanvas = render(DisplayCanvasComp, { props: {
  config: { blocks: [
    { type: 'status', roomId: 1, x: 0, y: 0, w: 6, h: 2 },
    { type: 'upcoming', roomId: 1, x: 6, y: 0, w: 6, h: 2 },
    { type: 'footer', x: 0, y: 2, w: 12, h: 1 },
  ] },
  data: { now: nowSec, rooms: { 1: { entries: [{ starts: nowSec + 600, ends: nowSec + 1200, title: 'Saved meeting' }] } } },
  statuses: {}, stale: true, language: 'en',
} }).body;
assert.match(staleCanvas, /Unknown/);
assert.match(staleCanvas, /SAVED SCHEDULE/);
assert.match(staleCanvas, /Saved meeting/);
assert.match(staleCanvas, /Offline/);
assert.doesNotMatch(staleCanvas, /Next ·|In 10 min|Available|System online/);

const rendered = render(DisplayCanvasComp, {
  props: {
    config: {
      blocks: [
        { type: 'clock', x: 0, y: 0, w: 3, h: 1, partStyles: { time: { textColor: '#1d4ed8', fontScale: 130 } } },
        { type: 'branding', x: 3, y: 0, w: 9, h: 1, organization: 'Acme Corp', logo: '/acme.png', partStyles: { name: { textColor: '#0f172a', fontScale: 125 } } },
        { id: 'roomName', type: 'roomName', roomName: 'Building C', x: 0, y: 1, w: 12, h: 1, partStyles: { name: { textColor: '#0369a1', fontScale: 115 } } },
        { id: 'room', type: 'room', roomId: 1, x: 0, y: 1, w: 12, h: 1, partStyles: { name: { textColor: '#0369a1', fontScale: 115 } } },
        {
          id: 'status', type: 'status', roomId: 1, x: 0, y: 2, w: 7, h: 4,
          textColor: '#0f172a', fontScale: 120,
          partStyles: { state: { textColor: '#b91c1c', fontScale: 110 }, title: { textColor: '#dc2626', fontScale: 140 }, organizer: { textColor: '#2563eb', fontScale: 85 } }
        },
        {
          id: 'upcoming', type: 'upcoming', roomId: 1, x: 7, y: 2, w: 5, h: 4,
          partStyles: { heading: { textColor: '#475569', fontScale: 105 }, time: { textColor: '#0f172a', fontScale: 110 }, title: { textColor: '#059669', fontScale: 115 } }
        },
        { type: 'footer', x: 0, y: 6, w: 12, h: 1, partStyles: { status: { textColor: '#e2e8f0', fontScale: 110 } } }
      ]
    },
    data: {
      rooms: {
        1: {
          room: 'Room A',
          entries: [
            { starts: nowSec - 600, ends: nowSec + 600, title: 'Active Sync', organizer: 'Alice' },
            { starts: nowSec + 1200, ends: nowSec + 2400, title: 'Next 1', organizer: 'Bob' },
            { starts: nowSec + 3600, ends: nowSec + 4800, title: 'Next 2', organizer: 'Carol' }
          ]
        }
      }
    },
    statuses: { 1: 'Đang họp' },
    scheduleNow: nowSec,
    language: 'en'
  }
});
assert.match(rendered.body, /--p-time-fg:#1d4ed8;--p-time-scale:1\.3/);
assert.match(rendered.body, /--p-name-fg:#0f172a;--p-name-scale:1\.25/);
assert.match(rendered.body, /--p-name-fg:#0369a1;--p-name-scale:1\.15/);
assert.match(rendered.body, /--w-fg:#0f172a;--w-font-scale:1\.2;--p-state-fg:#b91c1c;--p-state-scale:1\.1;--p-title-fg:#dc2626;--p-title-scale:1\.4;--p-organizer-fg:#2563eb;--p-organizer-scale:0\.85/);
assert.match(rendered.body, /--p-heading-fg:#475569;--p-heading-scale:1\.05;--p-time-fg:#0f172a;--p-time-scale:1\.1;--p-title-fg:#059669;--p-title-scale:1\.15/);
assert.match(rendered.body, /--p-status-fg:#e2e8f0;--p-status-scale:1\.1/);
assert.equal((rendered.body.match(/class="upcoming-title\b/g) || []).length, 2);
assert.match(rendered.body, /data-block-key="status"/);
assert.match(rendered.body, /Room A/);
assert.match(rendered.body, /Acme Corp/);
assert.match(rendered.body, /src="\/acme\.png"/);
assert.match(rendered.body, /System online/);

const nextMeeting = { starts: nowSec + 600, ends: nowSec + 1200, title: 'Secret title', organizer: 'Secret organizer', private: true };
const statusProps = { block: { hideParts: ['title', 'organizer'] }, status: 'Trống', statusText: 'Available', schedule: { upcoming: [nextMeeting] }, scheduleNow: nowSec, language: 'en' };
const nextOnly = render(widgetComps.StatusWidget, { props: statusProps }).body;
assert.match(nextOnly, /Up next/);
assert.doesNotMatch(nextOnly, /Secret title|Secret organizer/);
const privateNext = render(widgetComps.StatusWidget, { props: { ...statusProps, block: {} } }).body;
assert.match(privateNext, /Private meeting/);
assert.doesNotMatch(privateNext, /Secret title|Secret organizer/);
assert.doesNotMatch(render(widgetComps.StatusWidget, { props: { ...statusProps, block: { hideParts: ['kicker', 'title', 'organizer'] } } }).body, /Up next/);
assert.doesNotMatch(render(widgetComps.StatusWidget, { props: { ...statusProps, schedule: { upcoming: [] } } }).body, /Up next/);
assert.doesNotMatch(render(widgetComps.StatusWidget, { props: { ...statusProps, status: 'Không xác định' } }).body, /Up next/);
assert.match(render(widgetComps.ClockWidget, { props: { block: {}, clock: new Date('2024-01-01T18:00:00Z'), zone: 'Asia/Ho_Chi_Minh', locale: 'en-GB' } }).body, /Asia\/Ho_Chi_Minh/);
assert.doesNotMatch(render(widgetComps.ClockWidget, { props: { block: { hideParts: ['zone'] }, clock: new Date(), zone: 'Asia/Ho_Chi_Minh' } }).body, /Asia\/Ho_Chi_Minh/);
assert.match(editor, /<DisplayCanvas \{config\} \{zone\}/);
assert.match(editor, /Could not load timezone; preview is unavailable/);
assert.doesNotMatch(editor, /Grid rows|Số hàng lưới/);
const fixedRendered = render(DisplayCanvasComp, {
  props: {
    config: {
      organization: 'Acme Corp',
      width: 1920,
      height: 1080,
      blocks: defaultLayoutForGrid(24, 14)
    },
    data: { rooms: {} },
    statuses: {},
    scheduleNow: nowSec,
    language: 'en'
  }
});
assert.match(fixedRendered.body, /--cols:24;--rows:14;/);
const canvasSource = readFileSync(new URL('./DisplayCanvas.svelte', import.meta.url), 'utf8');
assert.match(canvasSource, /\.viewport\.fixed\s+\.canvas-size\s*\{[^}]*overflow:\s*hidden/);
assert.match(canvasSource, /\.canvas\.editing\.fixed\s*\{[^}]*min-height:\s*0/);
// ponytail: SSR checks markup and controls; browser checks computed layout and clipping.
const visibleParts = {
  clock: { component: widgetComps.ClockWidget, props: { clock: new Date('2024-01-01T00:00:00Z'), zone: 'UTC' }, parts: { zone: 'clock-zone', date: 'clock-date' } },
  branding: { component: widgetComps.BrandingWidget, props: { block: { organization: 'Acme' } }, parts: { eyebrow: 'widget-eyebrow', logo: 'branding-mark' } },
  room: { component: widgetComps.RoomWidget, props: { roomData: { room: 'Room A' } }, parts: { eyebrow: 'room-eyebrow' } },
  status: { component: widgetComps.StatusWidget, props: { status: 'Đang họp', statusText: 'Busy', schedule: { current: { starts: nowSec - 300, ends: nowSec + 600, title: 'Meeting', organizer: 'Alex' } }, scheduleNow: nowSec, language: 'en' }, parts: { pill: 'status-pill', title: 'status-booking-title', organizer: 'status-booking-organizer', until: 'status-until', remaining: 'status-remaining', progress: 'status-progress' } },
  upcoming: { component: widgetComps.UpcomingWidget, props: { status: 'Trống', schedule: { upcoming: [{ starts: nowSec + 600, ends: nowSec + 1200, title: 'Meeting', organizer: 'Alex' }] }, scheduleNow: nowSec, language: 'en' }, parts: { count: 'upcoming-count', title: 'upcoming-title', organizer: 'upcoming-organizer', relative: 'upcoming-relative', duration: 'upcoming-duration' } },
  footer: { component: widgetComps.FooterWidget, props: { data: {}, zone: 'UTC' }, parts: { badge: 'footer-badge', zone: 'footer-zone' } },
  presence: { component: widgetComps.PresenceWidget, props: { block: { presence: { employees: [{ id: '001', name: 'Name', contact: '0901234567' }] } } }, parts: { heading: 'presence-kicker', count: 'presence-count', id: 'presence-id', contact: 'presence-contact' } },
};
for (const [type, { component, props, parts }] of Object.entries(visibleParts)) {
  for (const [part, selector] of Object.entries(parts)) {
    assert.match(render(component, { props: { ...props, block: props.block || {} } }).body, new RegExp(`class="${selector}\\b`), `${type}.${part} is shown`);
    assert.doesNotMatch(render(component, { props: { ...props, block: { ...(props.block || {}), hideParts: [part] } } }).body, new RegExp(`class="${selector}\\b`), `${type}.${part} is hidden`);
  }
}
for (const [type, selector] of [['clock', 'clock-zone'], ['footer', 'footer-meta'], ['upcoming', 'upcoming-organizer'], ['upcoming', 'upcoming-duration']]) {
  assert.doesNotMatch(widgetFiles[type], new RegExp(`\\.${selector}\\s*\\{[^}]*display:\\s*none`), `${type}.${selector} must not be hidden by CSS`);
}

const presenceConfig = { employees: [{ id: '001', name: 'Name' }], url: 'https://example.com/?id={id}&date={date}', intervalSeconds: 60 };
assert.equal(layoutHelpers.validPresence(presenceConfig), true);
for (const name of ['Nguyễn Văn\nAn', 'Nguyễn Văn\r\nAn']) {
  const multiline = { ...presenceConfig, employees: [{ id: '001', name }] };
  assert.equal(layoutHelpers.validPresence(multiline), true, 'multiline employee names are valid');
  assert.equal(JSON.parse(JSON.stringify(multiline)).employees[0].name, name);
  assert.ok(render(widgetComps.PresenceWidget, { props: { block: { presence: multiline } } }).body.includes(name));
}
for (const [id, name] of [['001\n002', 'Name'], ['001\r002', 'Name'], ['001', 'Name\0Other'], ['001', ' Name'], ['001', 'Name\n'], ['001', 'é'.repeat(65)]]) {
  assert.equal(layoutHelpers.validPresence({ ...presenceConfig, employees: [{ id, name }] }), false);
}
assert.match(editor, /<textarea\b[^>]*value=\{employee\.name\}[^>]*oninput=/);
const presenceWidgetSource = readFileSync(new URL('./widgets/PresenceWidget.svelte', import.meta.url), 'utf8');
assert.match(presenceWidgetSource, /\.presence-name\s*\{[^}]*white-space:\s*pre-wrap/);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, url: 'http://example.com/{id}?date={date}' }), true);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, url: 'http://example.com?id={id}&date={date}' }), true);
for (const url of ['ftp://example.com/{id}/{date}', 'http://{id}.example.com/?date={date}', 'http://user@example.com/{id}/{date}']) {
  assert.equal(layoutHelpers.validPresence({ ...presenceConfig, url }), false);
}
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, employees: [{ id: '001', name: 'Name' }, { id: ' 001 ', name: 'Other' }] }), false);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, employees: [{ id: 'é'.repeat(33), name: 'Name' }] }), false);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, url: 'https://user@example.com/{id}/{date}' }), false);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, url: 'https://example.com/{id}/{date}#x' }), false);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, intervalSeconds: 10 }), true);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, intervalSeconds: 9 }), false);
assert.equal(layoutHelpers.validPresenceBlocks([{ type: 'group', children: [{ type: 'presence', presence: { ...presenceConfig, url: '' } }] }]), false);
assert.equal(validDisplayLayout([{ type: 'presence', x: 0, y: 0, w: 1, h: 1 }]), true);
assert.equal(validDisplayLayout([{ type: 'presence', id: 'bad', x: 0, y: 0, w: 1, h: 1 }]), false);
assert.equal(layoutHelpers.validPresence({ ...presenceConfig, employees: [{ id: '001', name: 'Name', contact: '+84 901 234 567' }] }), true);
for (const contact of [' 0901', '0901\n0902', '0901\r0902', '0901\0', 'é'.repeat(65)]) {
  assert.equal(layoutHelpers.validPresence({ ...presenceConfig, employees: [{ id: '001', name: 'Name', contact }] }), false);
}
const contactBlock = { presence: { ...presenceConfig, employees: [{ id: '001', name: 'Name', contact: '0901234567' }] } };
const contactHTML = render(widgetComps.PresenceWidget, { props: { block: contactBlock } }).body;
const statusGroupHTML = contactHTML.slice(contactHTML.indexOf('class="presence-status-wrap'), contactHTML.indexOf('</li>'));
assert.match(statusGroupHTML, /class="presence-badge\b[\s\S]*class="presence-contact\b[\s\S]*0901234567/, 'contact follows badge inside status group');
assert.doesNotMatch(render(widgetComps.PresenceWidget, { props: { block: { ...contactBlock, hideParts: ['contact'] } } }).body, /class="presence-contact\b/);
assert.doesNotMatch(render(widgetComps.PresenceWidget, { props: { block: { presence: presenceConfig } } }).body, /class="presence-contact\b/);
assert.match(presenceWidgetSource, /\.presence-item\s*\{[^}]*grid-template-columns:\s*minmax\(0, 3fr\) minmax\(0, 2fr\)/, 'all rows reserve the same right-hand status column');
assert.match(presenceWidgetSource, /:global\(\.block\.widget-presence\.sublayout-reverse\)\s*\.presence-item\s*\{[^}]*grid-template-columns:\s*minmax\(0, 2fr\) minmax\(0, 3fr\)/, 'reverse layout mirrors the same column proportions');
assert.doesNotMatch(presenceWidgetSource, /grid-template-columns:\s*subgrid/, 'alignment does not depend on subgrid support');
assert.match(presenceWidgetSource, /@container\s*\(max-width:\s*270px\)\s*\{[\s\S]*?\.presence-item\s*\{[^}]*grid-template-columns:\s*minmax\(0, 1fr\)/, 'narrow fallback rows use one column');
assert.match(presenceWidgetSource, /\.presence-status-wrap\s*\{[^}]*align-items:\s*flex-start/, 'status and contact align left');
assert.equal(validDisplayLayout([{ type: 'presence', x: 0, y: 0, w: 4, h: 3, hideParts: ['heading', 'count', 'id', 'contact'], partStyles: { heading: { textColor: '#112233', fontScale: 105 }, count: { textColor: '#223344', fontScale: 110 }, id: { textColor: '#334455', fontScale: 95 }, name: { textColor: '#0f172a', fontScale: 120 }, contact: { textColor: '#475569', fontScale: 90 }, status: { textColor: '#065f46', fontScale: 115 } } }]), true);
for (const badPresence of [
  { type: 'presence', x: 0, y: 0, w: 4, h: 3, hideParts: ['name'] },
  { type: 'presence', x: 0, y: 0, w: 4, h: 3, hideParts: ['status'] },
  { type: 'presence', x: 0, y: 0, w: 4, h: 3, hideParts: ['unknown'] },
  { type: 'presence', x: 0, y: 0, w: 4, h: 3, partStyles: { unknown: { fontScale: 110 } } },
]) assert.equal(validDisplayLayout([badPresence]), false, JSON.stringify(badPresence));

const today = new Intl.DateTimeFormat('en-CA', { timeZone: 'UTC', year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
const presenceProps = { block: { presence: presenceConfig }, zone: 'UTC', language: 'en' };
assert.match(render(widgetComps.PresenceWidget, { props: { ...presenceProps, presence: { date: today, employees: { '001': { present: false, stale: true } } } } }).body, /Not yet present/);
assert.match(render(widgetComps.PresenceWidget, { props: { ...presenceProps, presence: { date: '2000-01-01', employees: { '001': { present: false, stale: false } } } } }).body, /Unavailable/);
assert.match(render(widgetComps.PresenceWidget, { props: { ...presenceProps, presence: { date: today, employees: { '001': { present: null, stale: false } } } } }).body, /Unavailable/);

const mixedPresence = {
  ...presenceConfig,
  employees: [
    { id: '001', name: 'Alice' },
    { id: '002', name: 'Bob' },
    { id: '003', name: 'Carol' },
  ],
};
const mixedHTML = render(widgetComps.PresenceWidget, {
  props: {
    block: { presence: mixedPresence },
    zone: 'UTC',
    language: 'en',
    presence: {
      date: today,
      employees: {
        '001': { present: true, stale: false },
        '002': { present: false, stale: true },
      },
    },
  },
}).body;
assert.match(mixedHTML, /is-present/);
assert.match(mixedHTML, /is-absent/);
assert.match(mixedHTML, /is-unknown/);
assert.match(mixedHTML, />1\/3</);
assert.equal((mixedHTML.match(/class="presence-row-stale\b/g) || []).length, 1);
assert.doesNotMatch(mixedHTML, /class="presence-stale-banner\b/);

const allUnavailableHTML = render(widgetComps.PresenceWidget, {
  props: {
    ...presenceProps,
    presence: { date: today, employees: {} },
  },
}).body;
assert.match(allUnavailableHTML, />—\/1</);
assert.match(allUnavailableHTML, /Unavailable/);

for (const props of [
  { ...presenceProps, stale: true, presence: { date: today, employees: { '001': { present: true, stale: false } } } },
  { ...presenceProps, presence: { date: today, employees: { '001': { present: true, stale: true } } } },
]) {
  const staleHTML = render(widgetComps.PresenceWidget, { props }).body;
  assert.equal((staleHTML.match(/class="presence-stale-banner\b/g) || []).length, 1);
  assert.doesNotMatch(staleHTML, /class="presence-row-stale\b/);
}

const emptyPresenceHTML = render(widgetComps.PresenceWidget, {
  props: { block: { presence: { ...presenceConfig, employees: [] } }, zone: 'UTC', language: 'en' },
}).body;
assert.match(emptyPresenceHTML, /class="presence-empty-box\b/);
assert.match(emptyPresenceHTML, /No employees configured/);

const presenceCanvasHTML = render(DisplayCanvasComp, {
  props: {
    config: {
      blocks: [
        {
          type: 'presence',
          x: 0,
          y: 0,
          w: 6,
          h: 4,
          presence: presenceConfig,
          partStyles: { name: { textColor: '#123456' }, status: { fontScale: 125 } },
        },
      ],
    },
    data: { presence: { date: today, employees: { '001': { present: true, stale: false } } } },
    language: 'en',
    zone: 'UTC',
  },
}).body;
assert.match(presenceCanvasHTML, /--p-name-fg:#123456/);
assert.match(presenceCanvasHTML, /--p-status-scale:1\.25/);
