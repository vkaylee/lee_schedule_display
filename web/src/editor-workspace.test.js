import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

const source = readFileSync(new URL('./DisplayEditor.svelte', import.meta.url), 'utf8');
const panelFunctions = source.slice(source.indexOf('  async function showPanel('), source.indexOf('  function panelKeys('));
const keyFunction = source.slice(source.indexOf('  function handleWindowKeyDown('), source.indexOf('  function move('));

function panelHarness() {
  const opener = { isConnected: true, focus() { assert.equal(flushed, true); focused = this; } };
  const internal = { isConnected: true };
  let flushed = false, focused = null;
  const panelEl = { contains: node => node === internal, querySelector: () => ({ focus() {} }) };
  const create = new Function('tick', 'document', 'panelEl', `
    let panelTab = 'layers', panelOpen = false, previewOnly = false, narrow = true, panelTrigger = null;
    ${panelFunctions}
    return { showPanel, hidePanel, trigger: () => panelTrigger };
  `);
  const panel = create(async () => { flushed = true; }, { activeElement: opener }, panelEl);
  return { panel, opener, internal, reset: () => { flushed = false; }, focused: () => focused };
}

test('desktop camera controls render inside stage, never panel footer or rail', () => {
  const stage = source.slice(source.indexOf('<div class="stage"'), source.indexOf('<aside bind:this={panelEl}'));
  assert.match(stage, /@render cameraControls\(\)/);
  const footer = source.match(/<footer class="panel-footer">([\s\S]*?)<\/footer>/)?.[1];
  assert.ok(footer);
  assert.doesNotMatch(footer, /cameraControls|camera-scroll/);
  assert.match(footer, /onclick=\{save\}/);
  const rail = source.slice(source.indexOf('<nav class="desktop-rail'), source.indexOf('</nav>', source.indexOf('<nav class="desktop-rail')));
  assert.doesNotMatch(rail, /commandCamera|togglePreview/);
});

test('camera disclosure Escape closes only disclosure and restores summary focus', () => {
  const handler = source.slice(source.indexOf('  function cameraMenuKeys('), source.indexOf('  function commandCamera('));
  assert.ok(handler.includes('function cameraMenuKeys'));
  let focused = false, prevented = false, stopped = false;
  const cameraMore = { open: true, querySelector: () => ({ focus() { focused = true; } }) };
  new Function('cameraMore', `${handler}; cameraMenuKeys({key:'Escape',preventDefault(){},stopPropagation(){}});`)(cameraMore);
  assert.equal(cameraMore.open, false);
  assert.equal(focused, true);
  cameraMore.open = true;
  new Function('cameraMore', 'event', `${handler}; cameraMenuKeys(event);`)(cameraMore, {key:'Tab',preventDefault(){prevented=true;},stopPropagation(){stopped=true;}});
  assert.equal(cameraMore.open, true);
  assert.equal(prevented || stopped, false);
});

test('camera disclosure outside pointer closes without taking focus', () => {
  const handler = source.slice(source.indexOf('  function handleWindowPointerDown('), source.indexOf('  function handleWindowKeyDown('));
  const internal = {}, external = {}, cameraMore = { open: true, contains: target => target === internal };
  const run = new Function('cameraMore', 'event', `const resolutionOpen=false; ${handler}; handleWindowPointerDown(event);`);
  run(cameraMore, {target:internal}); assert.equal(cameraMore.open, true);
  run(cameraMore, {target:external}); assert.equal(cameraMore.open, false);
});

test('toolbar preview closes popovers and disables widget chrome; selection tools offset for short canvas', () => {
  assert.match(source, /function togglePreview\(\)[\s\S]*?closePopover\(\)/);
  const canvas = readFileSync(new URL('./DisplayCanvas.svelte', import.meta.url), 'utf8');
  assert.match(canvas, /overlayControls=\{overlayControls && !previewOnly\}/);
  assert.match(canvas, /@media \(max-height: 600px\) \{ \.camera-mode > \.selection-tools \{ bottom: 76px; \} \}/);
});

test('sheet close restores external opener only after inert state flush', async () => {
  const harness = panelHarness();
  await harness.panel.showPanel('layers', harness.opener);
  harness.reset();
  await harness.panel.hidePanel();
  assert.equal(harness.focused(), harness.opener);
});

test('switching sheet to properties keeps original external opener', async () => {
  const { panel, opener, internal } = panelHarness();
  await panel.showPanel('layers', opener);
  await panel.showPanel('properties', internal);
  assert.equal(panel.trigger(), opener);
});

test('canvas opening sheet captures active canvas control', async () => {
  const { panel, opener } = panelHarness();
  await panel.showPanel('properties');
  assert.equal(panel.trigger(), opener);
});

test('handled Escape does not change editor state', () => {
  const run = new Function(`
    let canEdit = true, previewOnly = true;
    const panelKeys = () => { throw new Error('handled event reached panel'); };
    ${keyFunction}
    handleWindowKeyDown({ key: 'Escape', defaultPrevented: true });
    return previewOnly;
  `);
  assert.equal(run(), true);
});

test('canvas Escape owns active interaction before window bubble listeners', () => {
  const canvasSource = readFileSync(new URL('./DisplayCanvas.svelte', import.meta.url), 'utf8');
  const functions = canvasSource.slice(canvasSource.indexOf('  function handleInteractionKeyDown('), canvasSource.indexOf('</script>'));
  const result = new Function(`
    let resizeStart = {}, dragging = null, prevented = false, stopped = false;
    const cancelResize = () => { resizeStart = null; }, cancelDrag = () => { dragging = null; };
    ${functions}
    handleInteractionKeyDown({ key: 'Escape', preventDefault() { prevented = true; }, stopImmediatePropagation() { stopped = true; } });
    return { resizeStart, prevented, stopped };
  `)();
  assert.deepEqual(result, { resizeStart: null, prevented: true, stopped: true });
});

test('Escape closes resolution before leaving preview', () => {
  const run = new Function(`
    let canEdit = true, sheetOpen = false, previewOnly = true, previewOpen = false, resolutionOpen = true, panelTab = 'layers';
    const document = { querySelector: () => null };
    const panelKeys = () => {}, hidePanel = () => {}, closePreview = () => {}, closePopover = () => {};
    const closeResolution = () => { resolutionOpen = false; };
    ${keyFunction}
    handleWindowKeyDown({ key: 'Escape', preventDefault() {} });
    return { previewOnly, resolutionOpen };
  `);
  assert.deepEqual(run(), { previewOnly: true, resolutionOpen: false });
});
