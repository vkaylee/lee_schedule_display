import { readFileSync } from 'node:fs';
import { test, expect } from 'bun:test';
import { designPoint, panCamera, zoomCamera } from './editor-camera.js';

const source = readFileSync(new URL('./DisplayCanvas.svelte', import.meta.url), 'utf8');
function harness() {
  const functions = source.slice(source.indexOf('  const editingTarget'), source.indexOf('  $effect(() => { void cameraActive;'));
  const handlers = new Map(), windowHandlers = new Map();
  const win = { addEventListener: (name, fn) => windowHandlers.set(name, fn), removeEventListener() {}, getComputedStyle: element => element.style || {} };
  let captured = false;
  const node = { ownerDocument: { defaultView: win }, addEventListener: (name, fn) => handlers.set(name, fn), removeEventListener() {}, setPointerCapture() { captured = true; }, hasPointerCapture() { return captured; }, releasePointerCapture() { captured = false; }, getBoundingClientRect: () => ({ left: 320, top: 0 }) };
  const api = new Function('panCamera', 'zoomCamera', 'node', `
    let interactionsEnabled = true, cameraActive = true, cameraTool = 'hand', dragging = null, resizeStart = null;
    let camera = {x:20,y:30,scale:1}, cameraFit = true, panStart = null, panning = false, spaceHeld = false, viewportContentHeight = 800;
    const cancelResize = () => {}, cancelDrag = () => {};
    ${functions}
    const action = cameraEvents(node);
    return {view:()=>camera, fit:()=>cameraFit, pan:()=>panning, space:()=>spaceHeld, resetPan, destroy:action.destroy,
      set:values=>{ if ('camera' in values) camera=values.camera; if ('interactionsEnabled' in values) interactionsEnabled=values.interactionsEnabled; if ('cameraActive' in values) cameraActive=values.cameraActive; if ('dragging' in values) dragging=values.dragging; if ('resizeStart' in values) resizeStart=values.resizeStart; }};
  `)(panCamera, zoomCamera, node);
  const event = (values = {}) => ({ button: 0, isPrimary: true, pointerId: 1, clientX: 500, clientY: 200, target: { closest: () => null }, preventDefault() { this.prevented = true; }, stopImmediatePropagation() { this.stopped = true; }, ...values });
  return { api, node, event, handlers, windowHandlers, captured: () => captured };
}

test('hand drag owns pointer before widgets, Escape restores view even with button focus', () => {
  const h = harness(), down = h.event();
  h.handlers.get('pointerdown')(down);
  expect(down.prevented && down.stopped && h.captured()).toBe(true);
  h.handlers.get('pointermove')(h.event({clientX:700,clientY:300}));
  expect(h.api.view()).toEqual({x:220,y:130,scale:1});
  const escape = h.event({key:'Escape',target:{closest:()=>({})}});
  h.windowHandlers.get('keydown')(escape);
  expect(h.api.view()).toEqual({x:20,y:30,scale:1});
  expect(escape.stopped && !h.captured() && !h.api.pan()).toBe(true);
});
test('wheel zooms around pointer after pan and preserves browser zoom modifiers', () => {
  const h = harness();
  for (const modifier of ['ctrlKey','metaKey']) {
    const e = h.event({[modifier]:true,deltaY:100});
    h.handlers.get('wheel')(e);
    expect(e.prevented).toBeUndefined();
    expect(h.api.view()).toEqual({x:20,y:30,scale:1});
  }
  h.api.set({camera:{x:-731,y:121,scale:0.5}});
  const anchor = {x:180,y:200}, before = designPoint(h.api.view(),anchor);
  const up = h.event({deltaX:30,deltaY:-70,deltaMode:0});
  h.handlers.get('wheel')(up);
  expect(up.prevented).toBe(true);
  expect(h.api.view().scale).toBeCloseTo(0.5*Math.exp(0.14));
  expect(designPoint(h.api.view(),anchor).x).toBeCloseTo(before.x);
  expect(designPoint(h.api.view(),anchor).y).toBeCloseTo(before.y);
  expect(h.api.fit()).toBe(false);
  h.handlers.get('wheel')(h.event({deltaY:70,deltaMode:0,altKey:true}));
  expect(h.api.view().scale).toBeCloseTo(0.5);
  expect(h.api.view().x).toBeCloseTo(-731);
  expect(h.api.view().y).toBeCloseTo(121);
});
test('wheel normalizes pixel, line and page deltas and clamps manual zoom', () => {
  for (const [deltaMode,deltaY] of [[0,80],[1,5],[2,0.1]]) {
    const h=harness();
    h.handlers.get('wheel')(h.event({deltaMode,deltaY}));
    expect(h.api.view().scale).toBeCloseTo(Math.exp(-0.16));
  }
  for (const [deltaY,scale] of [[1000,0.1],[-1000,4]]) {
    const h=harness();
    h.handlers.get('wheel')(h.event({deltaMode:1,deltaY}));
    expect(h.api.view().scale).toBe(scale);
  }
});
test('zero or horizontal wheel and interactive targets keep camera and native behavior', () => {
  for (const values of [{deltaY:0,deltaX:70},{deltaY:0,deltaX:0},{deltaY:70,target:{closest:()=>({})}}]) {
    const h=harness(), e=h.event({deltaMode:0,...values});
    h.handlers.get('wheel')(e);
    expect(e.prevented).toBeUndefined();
    expect(h.api.view()).toEqual({x:20,y:30,scale:1});
    expect(h.api.fit()).toBe(true);
  }
});
test('scrollable content inside workspace keeps native wheel without zoom', () => {
  for (const style of [{overflowY:'auto'},{overflowX:'scroll'}]) {
    const h=harness(), target={nodeType:1,style,parentElement:h.node,scrollHeight:200,clientHeight:100,scrollWidth:200,clientWidth:100,closest:()=>null};
    const e=h.event({target,deltaY:70,deltaMode:0});
    h.handlers.get('wheel')(e);
    expect(e.prevented).toBeUndefined();
    expect(h.api.view()).toEqual({x:20,y:30,scale:1});
    expect(h.api.fit()).toBe(true);
  }
});
test('wheel never interferes with disabled camera or active pointer gestures', () => {
  for (const state of [{interactionsEnabled:false},{cameraActive:false},{dragging:{}},{resizeStart:{}}]) {
    const h=harness(), e=h.event({deltaY:-80,deltaMode:0});
    h.api.set(state); h.handlers.get('wheel')(e);
    expect(e.prevented).toBeUndefined();
    expect(h.api.view()).toEqual({x:20,y:30,scale:1});
    expect(h.api.fit()).toBe(true);
  }
  const h=harness();
  h.handlers.get('pointerdown')(h.event());
  const e=h.event({deltaY:-80,deltaMode:0});
  h.handlers.get('wheel')(e);
  expect(e.prevented).toBeUndefined();
  expect(h.api.view()).toEqual({x:20,y:30,scale:1});
});
test('camera-mode transition cancels widget gestures, restoring active resize', () => {
  const effect = source.match(/\$effect\(\(\) => \{ void cameraActive; untrack\(\(\) => \{ resetPan\(\); cancelResize\(\); cancelDrag\(\); \}\); \}\);/);
  expect(effect).not.toBeNull();
  const result = new Function('$effect', 'untrack', `
    let cameraActive = false, resizeStart = { block: {x:2,y:3,w:4,h:5,id:'text'} }, dragging = {}, restored;
    const resetPan = () => {}, key = block => block.id, oncancelresize = (_id, value) => { restored = value; };
    ${source.slice(source.indexOf('  function cancelResize('), source.indexOf('  function handleKeyNudge('))}
    const cancelDrag = () => { dragging = null; };
    ${effect[0]}
    return {resizeStart,dragging,restored};
  `)(fn => fn(), fn => fn());
  expect(result).toEqual({resizeStart:null,dragging:null,restored:{x:2,y:3,w:4,h:5}});
});

test('unlock never replays the last manual pan command', () => {
  const commandFunction = source.slice(source.indexOf('  let lastCameraCommand'), source.indexOf('  const editingTarget'));
  const h = new Function('untrack','panCamera','zoomCamera', `
    let interactionsEnabled=true,cameraActive=true,cameraCommand={type:'pan',dx:80,dy:20},camera={x:0,y:0,scale:1},cameraFit=true;
    let viewportContentWidth=1000,viewportContentHeight=800,run;
    const $effect=fn=>{run=fn;},resetPan=()=>{},fitView=()=>{};
    ${commandFunction}
    return {apply:()=>run(),access:value=>{interactionsEnabled=value;},view:()=>camera};
  `)(fn=>fn(),panCamera,zoomCamera);
  h.apply(); expect(h.view()).toEqual({x:80,y:20,scale:1});
  h.access(false);h.apply();h.access(true);h.apply();
  expect(h.view()).toEqual({x:80,y:20,scale:1});
});

test('Space never consumes form controls and blur clears temporary hand', () => {
  const h = harness();
  const form = h.event({code:'Space',target:{closest:()=>({})}});
  h.windowHandlers.get('keydown')(form);
  expect(form.prevented).toBeUndefined();
  const summary = h.event({code:'Space',target:{closest:selector=>selector.includes('summary') ? {} : null}});
  h.windowHandlers.get('keydown')(summary);
  expect(summary.prevented).toBeUndefined();
  const blank = h.event({code:'Space'});
  h.windowHandlers.get('keydown')(blank);
  expect(h.api.space()).toBe(true);
  h.windowHandlers.get('blur')();
  expect(h.api.space()).toBe(false);
  h.api.destroy();
});
