import { readFileSync } from 'node:fs';
import * as layout from './display-layout.js';
import { test, expect } from 'bun:test';
import { createEditorLoader, publicDisplayUrl } from './editor-access.js';

const response = (value, status = 200) => ({ ok: status === 200, status, json: async () => value });
const settle = async () => { for (let i = 0; i < 8; i++) await Promise.resolve(); };

test('device is available while rooms are pending, errors and retry stay independent', async () => {
  let finishRooms, calls = 0, state;
  const loader = createEditorLoader('1', url => url === '/api/devices' ? Promise.resolve(response([{ id: 1 }])) : ++calls === 1 ? new Promise(resolve => { finishRooms = resolve; }) : Promise.resolve(response([{ id: 2, active: true }])), next => { state = next; });
  loader.setAccess(true, true);
  await settle();
  expect(state.device.id).toBe(1);
  expect(state.roomsStatus).toBe('loading');
  const device = state.device;
  finishRooms(response([], 503)); await settle();
  expect(state.device).toBe(device);
  expect(state.roomsStatus).toBe('error');
  await loader.retryRooms();
  expect(state.device).toBe(device);
  expect(state.roomsStatus).toBe('ready');
  loader.destroy();
});
test('403 rooms does not fail device, permission changes invalidate late responses', async () => {
  let finish, state, calls = 0;
  const loader = createEditorLoader('1', async url => url === '/api/devices' ? response([{ id:1 }]) : ++calls === 1 ? response([],403) : new Promise(resolve => { finish = resolve; }), next => { state = next; });
  loader.setAccess(true,true); await settle();
  expect(state.device.id).toBe(1);
  expect(state.roomsStatus).toBe('forbidden');
  const pending = loader.retryRooms(); await settle();
  loader.setAccess(true,false);
  finish(response([{id:99}])); await pending;
  expect(state.rooms).toEqual([]);
  expect(state.roomsStatus).toBe('unavailable');
  loader.destroy();
});
test('no access makes no request; revoke and restore preserves loaded device instance', async () => {
  let state, requests = [];
  const loader = createEditorLoader('1', async url => {requests.push(url);return response(url === '/api/devices' ? [{id:1}] : []);}, next => {state=next;});
  loader.setAccess(false,true); await settle(); expect(requests).toEqual([]);
  loader.setAccess(true,false); await settle(); const device=state.device;
  loader.setAccess(false,false);loader.setAccess(true,false);await settle();
  expect(state.device).toBe(device);
  expect(requests).toEqual(['/api/devices']);
  loader.destroy();
});
test('destroy ignores late device completion', async () => {
  let finish, state;
  const loader=createEditorLoader('1',()=>new Promise(resolve=>{finish=resolve;}),next=>{state=next;});
  loader.setAccess(true,false);loader.destroy();finish(response([{id:1}]));await settle();
  expect(state.device).toBeNull();
});
test('latest room retry wins over older completion', async () => {
  let state;
  const pending = [];
  const loader = createEditorLoader('1', url => url === '/api/devices' ? Promise.resolve(response([{id:1}])) : new Promise(resolve => pending.push(resolve)), next => {state=next;});
  loader.setAccess(true,true); await settle();
  const retry = loader.retryRooms();
  pending[1](response([{id:2}])); await retry;
  pending[0](response([{id:1}])); await settle();
  expect(state.rooms).toEqual([{id:2}]);
  loader.destroy();
});
test('public URL requires current permission and valid server public ID', () => {
  const device={public_id:'abcdef0123456789abcdef0123456789'};
  expect(publicDisplayUrl(device,false)).toBeNull();
  expect(publicDisplayUrl({},true)).toBeNull();
  expect(publicDisplayUrl({public_id:'undefined'},true)).toBeNull();
  expect(publicDisplayUrl(device,true)).toBe('/display/'+device.public_id);
});

const editor = readFileSync(new URL('./DisplayEditor.svelte', import.meta.url), 'utf8');
const saveFunction = editor.slice(editor.indexOf('  async function save()'), editor.indexOf('  async function close()'));
function saveHarness() {
  return new Function('hasInvalidRoomAssignment', `
    let canEdit = true, roomsStatus = 'ready', rooms = [{id:1,active:true},{id:2,active:true}];
    let config = {blocks:[{type:'room',id:'room',roomId:1}]}, saved = JSON.stringify(config);
    let busy = false, resolutionPending = false, device = {id:1}, csrf = '', requests = 0, status = 200, message;
    const validDisplayConfig = () => true, validPresenceBlocks = () => true, flattenBlocks = () => [], key = b => b.id;
    const setMessage = (...value) => { message = value; }, displaySaveError = () => ['error','error'];
    const apiFetch = async () => {requests++;return {ok:status===200,status,text:async()=>''};};
    ${saveFunction}
    return {save,access: value=>{canEdit=value;},roomStatus:value=>{roomsStatus=value;},edit:id=>{config={blocks:[{type:'room',id:'room',roomId:id}]};},response:value=>{status=value;},state:()=>({requests,config,saved,message})};
  `)(layout.hasInvalidRoomAssignment);
}
test('revoked save sends no POST; restored access retains draft and 403 is not retried', async () => {
  const h = saveHarness(); h.edit(2); h.access(false); await h.save();
  expect(h.state().requests).toBe(0); expect(h.state().config.blocks[0].roomId).toBe(2);
  h.access(true); h.response(403); await h.save();
  expect(h.state().requests).toBe(1); expect(JSON.parse(h.state().saved).blocks[0].roomId).toBe(1);
  h.response(200); await h.save(); expect(h.state().requests).toBe(2);
  expect(JSON.parse(h.state().saved).blocks[0].roomId).toBe(2);
});
test('room error allows unchanged links but blocks newly assigned IDs even with stale room array', async () => {
  const h = saveHarness(); h.roomStatus('error'); await h.save(); expect(h.state().requests).toBe(1);
  h.edit(2); await h.save(); expect(h.state().requests).toBe(1);
  h.roomStatus('ready'); await h.save(); expect(h.state().requests).toBe(2);
});
test('old layout response cannot overwrite draft loaded after revoke and restore', async () => {
  const fn = editor.slice(editor.indexOf('  async function loadLayout()'), editor.indexOf('  onMount('));
  const h = new Function(`
    let canEdit = true, layoutGeneration = 0, config = null, width, height, saved, device = {id:1}, pending = [];
    const setMessage = () => {}, validDisplayConfig = () => true;
    const apiFetch = () => new Promise(resolve => pending.push(resolve));
    ${fn}
    return {loadLayout, revoke:()=>{canEdit=false;layoutGeneration++;},restore:()=>{canEdit=true;},finish:(index,tag)=>pending[index]({ok:true,json:async()=>({blocks:[],tag})}),edit:()=>{config={...config,tag:'draft'};},get:()=>config};
  `)();
  const old=h.loadLayout();h.revoke();h.restore();const fresh=h.loadLayout();
  h.finish(1,'fresh');await fresh;h.edit();h.finish(0,'old');await old;
  expect(h.get().tag).toBe('draft');
});

test('pending delete confirmation cannot mutate draft after permission revocation', async () => {
  const fn = editor.slice(editor.indexOf('  async function removeSelectedLayer()'), editor.indexOf('  async function openPopover('));
  const h = new Function(`
    let canEdit=true, block={id:'text',type:'text'}, selected='text', selectedNode={}, config={blocks:[block]}, finish;
    const key=b=>b.id, removeBlock=()=>{throw Error('revoked deletion ran');};
    const t=(vi,en)=>en, confirmDialog={ask:()=>new Promise(resolve=>{finish=resolve;})};
    ${fn}
    return {removeSelectedLayer,revoke:()=>{canEdit=false;finish(true);},state:()=>config};
  `)();
  const pending=h.removeSelectedLayer();h.revoke();await pending;
  expect(h.state().blocks.length).toBe(1);
});
