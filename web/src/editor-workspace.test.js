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
