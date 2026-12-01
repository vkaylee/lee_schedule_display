const POOL_KEYS = ['max_open', 'open', 'in_use', 'idle', 'wait_count', 'wait_duration_ns'];

export function parseStats(raw) {
  if (!raw || typeof raw !== 'object') return null;
  const pools = {};
  for (const pool of ['read', 'write']) {
    const source = raw[pool];
    if (!source || typeof source !== 'object') return null;
    const values = {};
    for (const key of POOL_KEYS) {
      const value = Number(source[key]);
      if (!Number.isFinite(value) || value < 0) return null;
      values[key] = value;
    }
    pools[pool] = values;
  }
  return pools;
}

export function formatNanos(ns) {
  if (!Number.isFinite(ns) || ns < 0) return '0ms';
  if (ns === 0) return '0ms';
  if (ns < 1e6) return `${Math.round(ns / 1e3)}µs`;
  if (ns < 1e9) return `${Math.round(ns / 1e6)}ms`;
  return `${(ns / 1e9).toFixed(1)}s`;
}

export function formatTimestamp(epochMs, language = 'vi') {
  const date = new Date(epochMs);
  if (Number.isNaN(date.getTime())) return '';
  return new Intl.DateTimeFormat(language === 'en' ? 'en-GB' : 'vi-VN', {
    hour: '2-digit', minute: '2-digit', second: '2-digit',
  }).format(date);
}

// ponytail: coverage of EventSource states; server revocation yields non-200 which the browser surfaces as error/CLOSED, so a closed stream reconnects after retryMs.
export function createStatsStream({
  url,
  onStats,
  onState,
  retryMs = 5000,
  staleMs = 15000,
  EventSourceImpl = typeof EventSource !== 'undefined' ? EventSource : null,
  setIntervalImpl = setInterval,
  clearIntervalImpl = clearInterval,
  setTimeoutImpl = setTimeout,
  now = () => Date.now(),
}) {
  if (!EventSourceImpl) {
    onState?.('unsupported');
    return { close() {}, status: () => 'unsupported' };
  }
  let source = null;
  let retryTimer = null;
  let lastEventAt = 0;
  let state = 'connecting';
  let closed = false;

  const setState = (next) => {
    state = next;
    onState?.(next);
  };

  const connect = () => {
    if (closed) return;
    setState(lastEventAt ? 'reconnecting' : 'connecting');
    source = new EventSourceImpl(url);
    source.addEventListener('stats', (event) => {
      let parsed = null;
      try { parsed = JSON.parse(event.data); } catch { parsed = null; }
      const stats = parseStats(parsed);
      if (!stats) return;
      lastEventAt = now();
      setState('live');
      onStats?.(stats);
    });
    source.onopen = () => {
      if (lastEventAt) setState('live');
    };
    source.onerror = () => {
      if (source?.readyState === 2) {
        source.close();
        source = null;
        setState('disconnected');
        retryTimer = setTimeoutImpl(connect, retryMs);
      } else {
        setState('reconnecting');
      }
    };
  };

  connect();

  const staleCheck = setIntervalImpl(() => {
    if (!lastEventAt) return;
    if (now() - lastEventAt > staleMs && state !== 'stale' && state !== 'disconnected') setState('stale');
    else if (now() - lastEventAt <= staleMs && state === 'stale') setState('live');
  }, 1000);

  return {
    close() {
      closed = true;
      clearIntervalImpl(staleCheck);
      if (retryTimer) clearTimeout(retryTimer);
      source?.close();
      source = null;
    },
    status() { return state; },
  };
}
