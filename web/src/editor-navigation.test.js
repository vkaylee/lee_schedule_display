import { strict as assert } from 'node:assert';
import { guardBeforeUnload } from './editor-navigation.js';

for (const [dirty, saving, expected] of [[false, false, false], [true, false, true], [false, true, true], [true, true, true]]) {
  const event = { prevented: false, returnValue: true, preventDefault() { this.prevented = true; } };
  guardBeforeUnload(event, dirty, saving);
  assert.equal(event.prevented, expected);
  assert.equal(event.returnValue, expected ? '' : true);
}
