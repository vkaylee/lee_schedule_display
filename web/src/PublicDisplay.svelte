<script>
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import { roomStatuses } from './kiosk-time.js';
  import { coalescedReload } from './reload.js';
  import DisplayCanvas from './DisplayCanvas.svelte';
  import { defaultDisplayLayout, validDisplayConfig, flattenBlocks } from './display-layout.js';
  import { translate } from './i18n.js';
  import { displayDiagnostics } from './display-diagnostics.js';
  let debug = $state(false), diagnostics = $state('');
  function refreshDiagnostics() { diagnostics = JSON.stringify(displayDiagnostics(document, window), null, 2); }
  onMount(() => {
    debug = new URLSearchParams(window.location.search).get('debug') === '1';
    if (!debug) return;
    refreshDiagnostics();
    const timer = setInterval(() => { if (debug) refreshDiagnostics(); }, 3000);
    return () => clearInterval(timer);
  });
  let { id } = $props();
  let data = $state(null), config = $state({ blocks:defaultDisplayLayout }), zone = $state('UTC'), statuses = $state({}), clock = $state(new Date()), scheduleNow = $state(null), language = $state('vi'), error = $state(''), stale = $state(false), lastUpdated = $state(null);
  const t = (vi, en) => translate(vi, en, language);
  let syncClock = 0, syncWall = 0, serverNow = 0, uncertainty = 0, generation = 0;
  function tick() { const elapsed = performance.now() - syncClock; const wall = Date.now() - syncWall; statuses = stale ? {} : roomStatuses(data?.rooms, elapsed, wall, serverNow, uncertainty, 30000); scheduleNow = data && !stale && elapsed >= 0 && wall >= 0 && Math.abs(elapsed - wall) <= 1000 && Math.max(elapsed, wall) + uncertainty + 30000 < 900000 ? serverNow + elapsed / 1000 : null; if (scheduleNow !== null) clock = new Date(scheduleNow * 1000); }
  const sync = coalescedReload(async () => {
    if (document.hidden) return;
    const current = generation, start = performance.now(), wall = Date.now();
    try {
      const response = await fetch(`/api/display/${encodeURIComponent(id)}`, { cache:'no-store', signal:AbortSignal.timeout(10000) });
      if (!response.ok) {
        if (current === generation && response.status >= 400 && response.status < 500) { data = null; lastUpdated = null; }
        throw new Error();
      }
      const result = await response.json();
      if (!validDisplayConfig(result.config)) throw new Error();
      const elapsed = performance.now() - start, wallElapsed = Date.now() - wall;
      if (current !== generation || document.hidden || elapsed < 0 || wallElapsed < 0 || Math.abs(elapsed - wallElapsed) > 1000) throw new Error();
      data = result; config = result.config; document.title = result.name || document.title; language = ['en', 'zh-CN'].includes(result.language) ? result.language : 'vi'; document.documentElement.lang = language; syncClock = performance.now(); syncWall = Date.now(); serverNow = result.now; uncertainty = Math.max(elapsed, wallElapsed); lastUpdated = new Date(result.now * 1000); stale = false; error = ''; tick();
    } catch { if (current === generation) { stale = !!data; statuses = {}; scheduleNow = null; error = data ? ['Mất kết nối. Lịch và đồng hồ có thể đã cũ.', 'Connection lost. Schedule and clock may be outdated.'] : ['Không thể kết nối hoặc thiết bị không còn hoạt động.', 'Connection lost or device is no longer active.']; } }
  });
  onMount(() => {
    fetch('/api/timezone').then(r => r.ok ? r.json() : Promise.reject()).then(v => zone = v.timezone).catch(() => {});
    let events;
    const connect = () => {
      if (events || document.hidden || !navigator.onLine) return;
      events = new EventSource(`/api/display/${encodeURIComponent(id)}/events`);
      events.addEventListener('open', sync);
      events.addEventListener('schedule', sync);
    };
    const invalidate = () => { events?.close(); events = null; generation++; stale = !!data; statuses = {}; scheduleNow = null; if (data) error = ['Mất kết nối. Lịch và đồng hồ có thể đã cũ.', 'Connection lost. Schedule and clock may be outdated.']; };
    const offline = () => { invalidate(); if (!data) error = ['Không thể kết nối hoặc thiết bị không còn hoạt động.', 'Connection lost or device is no longer active.']; };
    const visibility = () => { invalidate(); if (!document.hidden && navigator.onLine) { connect(); sync(); } };
    let lastPoll = performance.now();
    connect(); sync(); const timer = setInterval(() => {
      tick();
      const interval = flattenBlocks(config.blocks).some(({ block }) => block.type === 'presence') ? 10000 : 30000;
      if (performance.now() - lastPoll >= interval) { lastPoll = performance.now(); sync(); }
    }, 1000); const clockTimer = setInterval(tick, 1000);
    window.addEventListener('offline', offline); window.addEventListener('online', visibility); window.addEventListener('pagehide', invalidate); window.addEventListener('pageshow', visibility); document.addEventListener('visibilitychange', visibility);
    return () => { invalidate(); clearInterval(timer); clearInterval(clockTimer); window.removeEventListener('offline', offline); window.removeEventListener('online', visibility); window.removeEventListener('pagehide', invalidate); window.removeEventListener('pageshow', visibility); document.removeEventListener('visibilitychange', visibility); };
  });
</script>
<main class="public-display">
  <DisplayCanvas {config} {data} {statuses} {zone} {clock} {scheduleNow} {language} {stale} />
  {#if error}
    <p class="display-alert" role="alert">
      <Icon name="alert" />
      <span>{t(...error)} {#if stale && lastUpdated}<br />{t('Cập nhật lần cuối:', 'Last updated:')} {lastUpdated.toLocaleString(language === 'en' ? 'en-US' : language === 'zh-CN' ? 'zh-CN' : 'vi-VN', { timeZone: zone, dateStyle: 'short', timeStyle: 'short' })}{/if}</span>
    </p>
  {/if}
</main>
{#if debug}
  <aside class="display-diagnostics" aria-label={t('Chẩn đoán WebView', 'WebView diagnostics')}>
    <strong>{t('Chẩn đoán WebView — chỉ hiển thị tại thiết bị', 'WebView diagnostics — local only')}</strong>
    <button type="button" onclick={refreshDiagnostics}>{t('Đo lại', 'Refresh')}</button>
    <button type="button" onclick={() => debug = false}>{t('Đóng', 'Close')}</button>
    <pre>{diagnostics}</pre>
  </aside>
{/if}
<style>
  .display-diagnostics {
    position: fixed;
    top: 0.5rem;
    right: 0.5rem;
    left: 0.5rem;
    z-index: 1000;
    max-height: 85vh;
    overflow: auto;
    padding: 1rem;
    border: 2px solid #fff;
    background: #111827;
    color: #fff;
    font: 16px/1.4 monospace;
    text-align: left;
  }
  .display-diagnostics button {
    min-width: 44px;
    min-height: 44px;
    margin: 0.5rem;
    padding: 0.5rem;
  }
  .display-diagnostics pre {
    margin: 0.5rem 0 0;
    white-space: pre-wrap;
    overflow-wrap: break-word;
    font: inherit;
  }
  .public-display {
    position: relative;
    margin: 0;
    min-height: 100dvh;
    background: var(--display-canvas-bg, #f1f5f9);
  }
  .display-alert {
    position: fixed;
    right: 1.25rem;
    bottom: 1.25rem;
    z-index: 20;
    margin: 0;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    max-width: min(28rem, calc(100vw - 2.5rem));
    padding: 0.85rem 1.1rem;
    border: 1px solid var(--danger-border, #fecdd3);
    border-left: 4px solid var(--danger, #e11d48);
    border-radius: var(--radius-md, 0.7rem);
    background: var(--danger-soft, #fff1f2);
    color: var(--danger-ink, #9f1239);
    font-weight: 600;
    box-shadow: var(--shadow-md, 0 14px 36px rgba(15, 23, 42, 0.11));
  }
</style>
