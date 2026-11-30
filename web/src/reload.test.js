import assert from 'node:assert/strict';
import { coalescedReload } from './reload.js';

let calls = 0, resolve;
const reload = coalescedReload(() => {
  calls++;
  return calls === 1 ? new Promise(r => { resolve = r; }) : Promise.resolve();
});
const first = reload();
reload();
reload();
assert.equal(calls, 1);
resolve();
await first;
assert.equal(calls, 2);

let attempts = 0;
const retry = coalescedReload(async () => {
  if (++attempts === 1) throw new Error('failed');
});
await assert.rejects(retry(), /failed/);
await retry();
assert.equal(attempts, 2);
