import { strict as assert } from 'node:assert';
import { parseStats, formatNanos, formatTimestamp, createStatsStream } from './database-stats.js';

// parseStats
const good = { read: { max_open: 3, open: 1, in_use: 0, idle: 1, wait_count: 0, wait_duration_ns: 0 }, write: { max_open: 1, open: 1, in_use: 0, idle: 1, wait_count: 2, wait_duration_ns: 5000000 } };
assert.deepEqual(parseStats(good), { read: { max_open: 3, open: 1, in_use: 0, idle: 1, wait_count: 0, wait_duration_ns: 0 }, write: { max_open: 1, open: 1, in_use: 0, idle: 1, wait_count: 2, wait_duration_ns: 5000000 } });
assert.equal(parseStats(null), null);
assert.equal(parseStats({}), null);
assert.equal(parseStats({ read: good.read }), null); // missing write
assert.equal(parseStats({ read: { ...good.read, max_open: -1 }, write: good.write }), null); // negative
assert.equal(parseStats({ read: { ...good.read, max_open: 'x' }, write: good.write }), null); // non-numeric

// formatNanos
assert.equal(formatNanos(0), '0ms');
assert.equal(formatNanos(500000), '500µs');
assert.equal(formatNanos(5000000), '5ms');
assert.equal(formatNanos(1500000000), '1.5s');
assert.equal(formatNanos(-1), '0ms');
assert.equal(formatNanos(NaN), '0ms');

// formatTimestamp
const ts = formatTimestamp(0, 'en');
assert.ok(typeof ts === 'string' && ts.length > 0, 'timestamp is non-empty');

// createStatsStream - unsupported when no EventSource
const unsupported = createStatsStream({ url: '/x', onStats: () => {}, EventSourceImpl: null });
assert.equal(unsupported.status(), 'unsupported');
unsupported.close();

// createStatsStream - connects, receives stats, stale logic
{
  let states = [];
  let receivedStats = null;
  let listeners = {};
  let errorCb = null;
  let openCb = null;
  let intervals = [];
  let timeouts = [];
  const fakeNow = { v: 0 };

  class FakeES {
    constructor() { this.readyState = 1; }
    addEventListener(type, fn) { listeners[type] = fn; }
    close() { this.readyState = 2; }
    set onerror(fn) { errorCb = fn; }
    set onopen(fn) { openCb = fn; }
  }

  const stream = createStatsStream({
    url: '/api/admin/database/events',
    onStats: (s) => { receivedStats = s; },
    onState: (s) => { states.push(s); },
    retryMs: 10,
    staleMs: 100,
    EventSourceImpl: FakeES,
    setIntervalImpl: (fn, ms) => { intervals.push({ fn, ms }); return 42; },
    clearIntervalImpl: () => {},
    setTimeoutImpl: (fn, ms) => { timeouts.push({ fn, ms }); return 99; },
    now: () => fakeNow.v,
  });

  assert.ok(states.includes('connecting'));

  // fire a good stats event
  fakeNow.v = 1000;
  listeners['stats']?.({ data: JSON.stringify(good) });
  assert.deepEqual(receivedStats, parseStats(good));
  assert.ok(states.includes('live'));

  // fire a bad stats event (no-op)
  const before = states.length;
  listeners['stats']?.({ data: 'not json' });
  assert.equal(states.length, before);

  // stale check: past staleMs
  fakeNow.v = 1000 + 200;
  intervals[0]?.fn();
  assert.ok(states.includes('stale'));
  // back to live
  fakeNow.v = 1000 + 50;
  intervals[0]?.fn();
  assert.ok(states.at(-1) === 'live');

  stream.close();
}

// createStatsStream - error triggers reconnect
{
  let states = [];
  let reconnectFn = null;
  let esInstances = [];
  class FakeES2 {
    constructor() { this.readyState = 1; esInstances.push(this); }
    addEventListener() {}
    close() { this.readyState = 2; }
    set onerror(fn) { this._errfn = fn; }
    set onopen(fn) {}
    triggerError() { this.readyState = 2; this._errfn?.(); }
  }
  const stream2 = createStatsStream({
    url: '/x',
    onState: (s) => states.push(s),
    retryMs: 10,
    EventSourceImpl: FakeES2,
    setIntervalImpl: () => 1,
    clearIntervalImpl: () => {},
    setTimeoutImpl: (fn) => { reconnectFn = fn; return 2; },
    now: () => 0,
  });
  esInstances[0].triggerError();
  assert.ok(states.includes('disconnected'));
  assert.ok(typeof reconnectFn === 'function');
  stream2.close();
}
