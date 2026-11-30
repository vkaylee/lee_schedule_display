<script>
  import { apiFetch } from './api.js';
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import Banner from './Banner.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import BookingComposer from './BookingComposer.svelte';
  let confirmDialog = $state();
  import { localTime, localTimeSeconds, formatDuration } from './timezone.js';
  import { normalizeBookings, filterAndPartitionBookings, groupByLocalDate, relativeDateAnchors, formatDateHeading, nextSeriesOccurrence, classifyBookingStatus } from './bookings-view.js';
  import { translate } from './i18n.js';
  let { csrf, language = 'vi', onComposerChange = null } = $props();
  const t = (vi, en) => translate(vi, en, language);
  let rooms = $state([]), bookings = $state([]), series = $state([]), loading = $state(true), error = $state(''), notice = $state(''), busy = $state(false), zone = $state('');
  let composerState = $state(null);
  let composerSeq = 0;
  let alerts = $state([]), scanStatus = $state(null);
  const seriesEnabled = true;
  const activeAlertKeys = $derived(new Set(alerts.flatMap(a => [`${a.series_a}:${a.original_a}`, `${a.series_b}:${a.original_b}`])));
  let activeTab = $state('schedule');
  let timeScope = $state('current');
  let filterRoomId = $state('');
  let searchQuery = $state('');
  let focusedSeriesId = $state(null);
  let nowSec = $state(Math.floor(Date.now() / 1000));
  let tabButtons = $state({});

  const roomNamesById = $derived(new Map(rooms.map(r => [r.id, r.name])));
  const allScheduleItems = $derived(normalizeBookings(bookings, series));
  const allPartitioned = $derived(filterAndPartitionBookings(allScheduleItems, { nowSec, activeAlertKeys }));
  const partitioned = $derived(filterAndPartitionBookings(allScheduleItems, { nowSec, roomId: filterRoomId, query: searchQuery, roomNamesById, activeAlertKeys }));
  const liveBlockItems = $derived([...partitioned.live, ...partitioned.canceledLive]);
  const anchors = $derived(relativeDateAnchors(nowSec, zone));
  const upcomingGroups = $derived(groupByLocalDate(partitioned.upcoming, zone));
  const pastGroups = $derived(groupByLocalDate(partitioned.past, zone));
  const inactiveGroups = $derived(groupByLocalDate(partitioned.inactive, zone));
  const sortedSeries = $derived([...series].sort((a, b) => Number(a.canceled) - Number(b.canceled) || a.id - b.id));
  const activeSeriesCount = $derived(series.filter(s => !s.canceled).length);
  const unresolvedAlerts = $derived(alerts.filter(a => !a.acknowledged));
  const scanHealthy = $derived(Boolean(scanStatus && !scanStatus.failed && !scanStatus.stale));
  const healthNeedsAttention = $derived(!scanHealthy || unresolvedAlerts.length > 0);
  const hasFilters = $derived(Boolean(filterRoomId || searchQuery.trim()));

  $effect(() => {
    onComposerChange?.(Boolean(composerState));
  });

  async function load() {
    try {
      const [r, b, z, s, a, status] = await Promise.all([apiFetch('/api/rooms'), apiFetch('/api/bookings'), apiFetch('/api/timezone'), seriesEnabled ? apiFetch('/api/series') : Promise.resolve(null), apiFetch('/api/alerts'), apiFetch('/api/alerts/status')]);
      if (!r.ok || !b.ok || !z.ok || !a.ok || !status.ok || (s && !s.ok)) throw new Error();
      rooms = await r.json(); bookings = await b.json(); zone = (await z.json()).timezone; series = s ? await s.json() : []; alerts = await a.json(); scanStatus = await status.json();
      nowSec = Math.floor(Date.now() / 1000);
    } catch { scanStatus = null; error = ['Không thể tải lịch hoặc trạng thái kiểm tra.', 'Could not load bookings or scan status.']; }
    finally { loading = false; }
  }
  async function acknowledge(a) {
    busy = true;
    try { const response = await apiFetch(`/api/alerts/${a.id}/acknowledge`, {method:'POST',headers:{'X-CSRF-Token':csrf}}); if (!response.ok) throw new Error(); await load(); }
    catch { error = ['Không thể xác nhận cảnh báo.', 'Could not acknowledge alert.']; }
    finally { busy = false; }
  }
  function openCreateBooking(updateHash = true) {
    notice = '';
    error = '';
    composerState = { key: ++composerSeq, kind: 'create' };
    if (updateHash && window.location.hash !== '#bookings/new') {
      window.location.hash = '#bookings/new';
    }
  }
  function closeComposer(updateHash = true) {
    composerState = null;
    if (updateHash && window.location.hash.startsWith('#bookings/')) {
      window.location.hash = '#bookings';
    }
  }
  async function handleComposerSaved(savedNotice) {
    composerState = null;
    if (window.location.hash.startsWith('#bookings/')) {
      window.location.hash = '#bookings';
    }
    await load();
    notice = savedNotice;
  }
  function edit(b) {
    notice = '';
    error = '';
    composerState = { key: ++composerSeq, kind: 'booking', booking: b };
    if (window.location.hash !== '#bookings/edit') {
      window.location.hash = '#bookings/edit';
    }
  }
  function editSeries(s, scope, occurrence = null) {
    notice = '';
    error = '';
    composerState = { key: ++composerSeq, kind: 'series', series: s, scope, occurrence };
    if (window.location.hash !== '#bookings/edit') {
      window.location.hash = '#bookings/edit';
    }
  }
  async function cancelSeries(s, scope, originalStarts = null) {
    const prompt = scope === 'all'
      ? t('Hủy toàn bộ chuỗi này?', 'Cancel this entire series?')
      : t('Hủy chuỗi từ buổi này trở đi?', 'Cancel this and all following occurrences?');
    if (!await confirmDialog.ask(prompt)) return;
    busy = true; error = ''; notice = '';
    try {
      const body = scope === 'all' ? { scope: 'all' } : { scope: 'from', original_starts: originalStarts };
      const response = await apiFetch(`/api/series/${s.id}/cancel`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf, 'If-Match': String(s.version) },
        body: JSON.stringify(body),
      });
      if (response.status === 409) { error = ['Chuỗi đã thay đổi hoặc đã bị hủy. Tải lại và thử lại.', 'Series changed or was already canceled. Reload and try again.']; return; }
      if (!response.ok) throw new Error();
      if (composerState?.kind === 'series' && composerState.series?.id === s.id) closeComposer();
      await load();
      notice = scope === 'all' ? ['Đã hủy toàn chuỗi.', 'Entire series canceled.'] : ['Đã hủy từ buổi đã chọn.', 'Series canceled from selected occurrence.'];
    } catch { error = ['Không thể hủy chuỗi; hãy tải lại.', 'Could not cancel series; reload and retry.']; }
    finally { busy = false; }
  }
  function editOccurrence(s, o) {
    notice = '';
    error = '';
    composerState = { key: ++composerSeq, kind: 'occurrence', series: s, occurrence: o };
    if (window.location.hash !== '#bookings/edit') {
      window.location.hash = '#bookings/edit';
    }
  }
  async function cancelOccurrence(s, o) {
    if (!await confirmDialog.ask(t('Hủy buổi này?', 'Cancel this occurrence?'))) return;
    busy = true; error = ''; notice = '';
    try {
      const response = await apiFetch(`/api/series/${s.id}/occurrences/${o.original_starts}/cancel`, {method:'POST', headers:{'X-CSRF-Token':csrf, 'If-Match':String(o.version)}});
      if (!response.ok) throw new Error();
      await load(); notice = ['Đã hủy buổi.', 'Occurrence canceled.'];
    } catch { error = ['Không thể hủy buổi; hãy tải lại.', 'Could not cancel occurrence; reload and retry.']; }
    finally { busy = false; }
  }
  function findAlertTarget(seriesId, originalStarts) {
    const s = series.find(item => item.id === seriesId);
    if (!s) return null;
    const o = s.occurrences.find(occ => occ.original_starts === originalStarts && !occ.canceled);
    if (!o) return null;
    return { s, o };
  }
  async function cancel(b) {
    if (!await confirmDialog.ask(t('Hủy lịch này?', 'Cancel this booking?'))) return;
    busy = true; error = ''; notice = '';
    try {
      const response = await apiFetch(`/api/bookings/${b.id}/cancel`, { method:'POST', headers:{'X-CSRF-Token':csrf, 'If-Match': String(b.version)} });
      if (!response.ok) throw new Error();
      await load(); notice = ['Đã hủy lịch.', 'Booking canceled.'];
    } catch { error = ['Không thể hủy lịch.', 'Could not cancel booking.']; }
    finally { busy = false; }
  }
  function formatItemTime(item) {
    if (!zone) return { sameDay: true, range: '' };
    const s = localTime(item.starts, zone);
    const e = localTime(item.ends, zone);
    const sameDay = s.slice(0, 10) === e.slice(0, 10);
    return {
      sameDay,
      range: sameDay ? `${s.slice(11, 16)} – ${e.slice(11, 16)}` : `${s.slice(0, 10)} ${s.slice(11, 16)} – ${e.slice(0, 10)} ${e.slice(11, 16)}`,
    };
  }
  function remainingLabel(item) {
    return formatDuration(Math.max(1, Math.ceil((item.ends - nowSec) / 60)), language);
  }
  function durationLabel(item) {
    return formatDuration(Math.max(1, Math.round((item.ends - item.starts) / 60)), language);
  }
  function selectTab(tab) {
    activeTab = tab;
    if (tab !== 'series') focusedSeriesId = null;
  }
  function openSeriesForItem(seriesId) {
    activeTab = 'series';
    focusedSeriesId = seriesId;
  }
  function onTabKeydown(event) {
    const order = ['schedule', 'series'];
    const idx = order.indexOf(activeTab);
    let next = null;
    if (event.key === 'ArrowRight') next = order[(idx + 1) % order.length];
    else if (event.key === 'ArrowLeft') next = order[(idx - 1 + order.length) % order.length];
    else if (event.key === 'Home') next = order[0];
    else if (event.key === 'End') next = order[order.length - 1];
    if (!next) return;
    event.preventDefault();
    selectTab(next);
    tabButtons[next]?.focus();
  }
  function clearFilters() {
    filterRoomId = '';
    searchQuery = '';
  }
  function syncFromHash() {
    const h = window.location.hash;
    if (h === '#bookings/new') {
      if (composerState?.kind !== 'create') openCreateBooking(false);
    } else if (h === '#bookings/edit') {
      if (!composerState) window.location.replace('#bookings');
    } else if (composerState) {
      composerState = null;
    }
  }
  onMount(() => {
    load();
    syncFromHash();
    window.addEventListener('rooms-changed', load);
    window.addEventListener('hashchange', syncFromHash);
    const loadTimer = setInterval(load, 60000);
    const clockTimer = setInterval(() => { nowSec = Math.floor(Date.now() / 1000); }, 15000);
    return () => {
      clearInterval(loadTimer);
      clearInterval(clockTimer);
      window.removeEventListener('rooms-changed', load);
      window.removeEventListener('hashchange', syncFromHash);
    };
  });
</script>

{#if composerState}
  {#key composerState.key}
    <BookingComposer
      {rooms}
      {zone}
      {csrf}
      {language}
      request={composerState}
      onClose={() => closeComposer(true)}
      onSaved={handleComposerSaved}
    />
  {/key}
{:else}
<section aria-labelledby="bookings-heading">
  <div class="section-head">
    <div>
      <p class="section-kicker">{t('ĐIỀU PHỐI LỊCH HỌP', 'SCHEDULING & CONFLICTS')}</p>
      <h2 id="bookings-heading">{t('Lịch phòng', 'Room bookings')}</h2>
    </div>
    <div class="section-actions">
      <span class="ui-pill ui-pill--neutral tz-pill">
        <Icon name="clock" />
        <span>{t('Múi giờ hệ thống:', 'System time zone:')} {zone || t('đang tải', 'loading')}</span>
      </span>
      <button type="button" disabled={busy} onclick={() => openCreateBooking(true)}>
        <Icon name="plus" />
        <span>{t('Tạo lịch', 'Create booking')}</span>
      </button>
    </div>
  </div>

  {#if error}<Banner kind="error" text={t(...error)} />{/if}
  {#if notice}<Banner kind="success" text={t(...notice)} />{/if}

  {#if seriesEnabled}
    {#if healthNeedsAttention}
      <div class="health-panel is-alert">
        <div class="health-header">
          <h3>{t('Cảnh báo xung đột', 'Conflict alerts')}</h3>
          {#if unresolvedAlerts.length > 0}
            <span class="ui-pill ui-pill--warning">{unresolvedAlerts.length} {t('cần xử lý', 'pending')}</span>
          {/if}
        </div>

        {#if !scanHealthy}
          <Banner kind="error" text={t('Kiểm tra xung đột đang lỗi hoặc quá hạn; không thể tin cảnh báo đã đầy đủ.', 'Conflict scan failed or is overdue; alerts may be incomplete.')} />
        {:else}
          <p class="ui-banner ui-banner--info">
            <Icon name="shield" />
            <span>
              <strong>{t('Lần quét gần nhất', 'Last scan')}:</strong> <span class="mono">{localTimeSeconds(scanStatus.last_success, zone)}</span> ·
              <strong>{t('Cửa sổ quét toàn hệ thống', 'System-wide scan window')}:</strong> <span class="mono">[{localTimeSeconds(scanStatus.checked_from, zone)}, {localTimeSeconds(scanStatus.checked_through, zone)})</span>.
              {t('Không chứng minh khoảng trước đó đã được quét; xung đột vẫn có thể tồn tại.', 'Earlier periods may not have been scanned; conflicts may still exist.')}
            </span>
          </p>
        {/if}

        {#if (scanStatus?.rooms ?? []).length > 0}
          <details class="scan-rooms-details">
            <summary>{t('Trạng thái quét theo phòng', 'Per-room scan status')} ({scanStatus.rooms.length})</summary>
            <ul class="scan-rooms-grid" aria-label={t('Trạng thái quét theo phòng', 'Per-room scan status')}>
              {#each scanStatus?.rooms ?? [] as room (room.room_id)}
                <li class="scan-room-chip">
                  <div class="scan-room-top">
                    <strong>{room.room}</strong>
                    {#if room.failed || room.stale}
                      <span class="ui-pill ui-pill--danger" role="alert">{room.failed ? t('Quét lỗi', 'Scan failed') : t('Quá hạn', 'Overdue')}</span>
                    {:else}
                      <span class="ui-pill ui-pill--success">{t('Quét xong', 'Scanned')}</span>
                    {/if}
                  </div>
                  {#if room.last_success}
                    <small class="mono">{localTimeSeconds(room.last_success, zone)} [{localTimeSeconds(room.checked_from, zone)}, {localTimeSeconds(room.checked_through, zone)})</small>
                  {/if}
                </li>
              {/each}
            </ul>
          </details>
        {/if}

        {#if alerts.length > 0}
          <p class="alert-note">{t('Xác nhận không giải quyết xung đột; hãy sửa hoặc hủy buổi liên quan.', 'Acknowledging does not resolve a conflict; edit or cancel an affected occurrence.')}</p>
          <ul class="alerts-list">
            {#each alerts as a (a.id)}
              {@const targetA = findAlertTarget(a.series_a, a.original_a)}
              {@const targetB = findAlertTarget(a.series_b, a.original_b)}
              <li class="alert-card" class:is-ack={a.acknowledged}>
                <div class="alert-info">
                  <div class="alert-head-pills">
                    <span class="ui-pill" class:ui-pill--warning={!a.acknowledged} class:ui-pill--neutral={a.acknowledged}>
                      <Icon name="warning" />
                      <span>{a.acknowledged ? t('Đã xác nhận', 'Acknowledged') : t('Chưa xử lý', 'Unresolved')}</span>
                    </span>
                    {#if a.room_name}
                      <span class="room-badge">{a.room_name}</span>
                    {/if}
                  </div>
                  <div class="alert-pair">
                    <div>
                      <strong>{a.private_a ? t('Lịch bận (Riêng tư)', 'Busy (Private)') : (a.title_a || `${t('Chuỗi', 'Series')} #${a.series_a}`)}</strong>
                      <span class="mono">({localTimeSeconds(a.starts_a || a.original_a, zone)} – {localTimeSeconds(a.ends_a || a.original_a, zone)})</span>
                    </div>
                    <span class="sep">vs</span>
                    <div>
                      <strong>{a.private_b ? t('Lịch bận (Riêng tư)', 'Busy (Private)') : (a.title_b || `${t('Chuỗi', 'Series')} #${a.series_b}`)}</strong>
                      <span class="mono">({localTimeSeconds(a.starts_b || a.original_b, zone)} – {localTimeSeconds(a.ends_b || a.original_b, zone)})</span>
                    </div>
                  </div>
                </div>
                <div class="card-actions">
                  {#if targetA}
                    <button class="secondary" type="button" disabled={busy} onclick={() => editOccurrence(targetA.s, targetA.o)}>{t('Sửa buổi 1', 'Edit first')}</button>
                    <button class="danger" type="button" disabled={busy} onclick={() => cancelOccurrence(targetA.s, targetA.o)}>{t('Hủy buổi 1', 'Cancel first')}</button>
                  {/if}
                  {#if targetB}
                    <button class="secondary" type="button" disabled={busy} onclick={() => editOccurrence(targetB.s, targetB.o)}>{t('Sửa buổi 2', 'Edit second')}</button>
                    <button class="danger" type="button" disabled={busy} onclick={() => cancelOccurrence(targetB.s, targetB.o)}>{t('Hủy buổi 2', 'Cancel second')}</button>
                  {/if}
                  {#if !a.acknowledged}
                    <button class="secondary" type="button" disabled={busy} onclick={() => acknowledge(a)}>{t('Xác nhận', 'Acknowledge')}</button>
                  {/if}
                </div>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {:else}
      <details class="health-compact">
        <summary class="health-compact-summary">
          <span class="health-compact-left">
            <Icon name="check-circle" />
            <strong>{t('Kiểm tra xung đột ổn định', 'Conflict scan healthy')}</strong>
            <span class="health-compact-meta mono">
              {localTimeSeconds(scanStatus.checked_from, zone).slice(0, 10)} → {localTimeSeconds(scanStatus.checked_through, zone).slice(0, 10)}
            </span>
            {#if alerts.length > 0}
              <span class="ui-pill ui-pill--neutral">{alerts.length} {t('đã xác nhận', 'acknowledged')}</span>
            {/if}
          </span>
          <span class="health-compact-toggle">{t('Chi tiết quét', 'Scan details')}</span>
        </summary>
        <div class="health-compact-body">
          <p class="ui-banner ui-banner--info">
            <Icon name="shield" />
            <span>
              <strong>{t('Lần quét gần nhất', 'Last scan')}:</strong> <span class="mono">{localTimeSeconds(scanStatus.last_success, zone)}</span> ·
              <strong>{t('Cửa sổ quét toàn hệ thống', 'System-wide scan window')}:</strong> <span class="mono">[{localTimeSeconds(scanStatus.checked_from, zone)}, {localTimeSeconds(scanStatus.checked_through, zone)})</span>.
              {t('Không chứng minh khoảng trước đó đã được quét; xung đột vẫn có thể tồn tại.', 'Earlier periods may not have been scanned; conflicts may still exist.')}
            </span>
          </p>
          {#if (scanStatus?.rooms ?? []).length > 0}
            <ul class="scan-rooms-grid" aria-label={t('Trạng thái quét theo phòng', 'Per-room scan status')}>
              {#each scanStatus?.rooms ?? [] as room (room.room_id)}
                <li class="scan-room-chip">
                  <div class="scan-room-top">
                    <strong>{room.room}</strong>
                    <span class="ui-pill ui-pill--success">{t('Quét xong', 'Scanned')}</span>
                  </div>
                  {#if room.last_success}
                    <small class="mono">{localTimeSeconds(room.last_success, zone)} [{localTimeSeconds(room.checked_from, zone)}, {localTimeSeconds(room.checked_through, zone)})</small>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
          {#if alerts.length > 0}
            <p class="alert-note">{t('Xác nhận không giải quyết xung đột; hãy sửa hoặc hủy buổi liên quan.', 'Acknowledging does not resolve a conflict; edit or cancel an affected occurrence.')}</p>
            <ul class="alerts-list">
              {#each alerts as a (a.id)}
                {@const targetA = findAlertTarget(a.series_a, a.original_a)}
                {@const targetB = findAlertTarget(a.series_b, a.original_b)}
                <li class="alert-card is-ack">
                  <div class="alert-info">
                    <div class="alert-head-pills">
                      <span class="ui-pill ui-pill--neutral">
                        <Icon name="warning" />
                        <span>{t('Đã xác nhận', 'Acknowledged')}</span>
                      </span>
                      {#if a.room_name}
                        <span class="room-badge">{a.room_name}</span>
                      {/if}
                    </div>
                    <div class="alert-pair">
                      <div>
                        <strong>{a.private_a ? t('Lịch bận (Riêng tư)', 'Busy (Private)') : (a.title_a || `${t('Chuỗi', 'Series')} #${a.series_a}`)}</strong>
                        <span class="mono">({localTimeSeconds(a.starts_a || a.original_a, zone)} – {localTimeSeconds(a.ends_a || a.original_a, zone)})</span>
                      </div>
                      <span class="sep">vs</span>
                      <div>
                        <strong>{a.private_b ? t('Lịch bận (Riêng tư)', 'Busy (Private)') : (a.title_b || `${t('Chuỗi', 'Series')} #${a.series_b}`)}</strong>
                        <span class="mono">({localTimeSeconds(a.starts_b || a.original_b, zone)} – {localTimeSeconds(a.ends_b || a.original_b, zone)})</span>
                      </div>
                    </div>
                  </div>
                  <div class="card-actions">
                    {#if targetA}
                      <button class="secondary" type="button" disabled={busy} onclick={() => editOccurrence(targetA.s, targetA.o)}>{t('Sửa buổi 1', 'Edit first')}</button>
                      <button class="danger" type="button" disabled={busy} onclick={() => cancelOccurrence(targetA.s, targetA.o)}>{t('Hủy buổi 1', 'Cancel first')}</button>
                    {/if}
                    {#if targetB}
                      <button class="secondary" type="button" disabled={busy} onclick={() => editOccurrence(targetB.s, targetB.o)}>{t('Sửa buổi 2', 'Edit second')}</button>
                      <button class="danger" type="button" disabled={busy} onclick={() => cancelOccurrence(targetB.s, targetB.o)}>{t('Hủy buổi 2', 'Cancel second')}</button>
                    {/if}
                  </div>
                </li>
              {/each}
            </ul>
          {/if}
        </div>
      </details>
    {/if}
  {/if}

  {#snippet scheduleCard(item)}
    {@const timeInfo = formatItemTime(item)}
    {@const isItemEditing = item.kind === 'single'
      ? (composerState?.kind === 'booking' && composerState.booking?.id === item.id)
      : (composerState?.kind === 'occurrence' && composerState.series?.id === item.seriesId && composerState.occurrence?.original_starts === item.originalStarts)}
    <li
      class="ui-card booking-card"
      class:is-live={item.status === 'live'}
      class:is-past={item.status === 'past'}
      class:is-canceled={item.canceled || item.skipped}
      class:is-editing={isItemEditing}
    >
      <div class="card-time-col">
        <div class="card-time-range mono">{timeInfo.range}</div>
        <div class="card-time-meta">
          <span>{durationLabel(item)}</span>
          {#if item.status === 'live'}
            <span class="live-remaining">· {t('Còn', 'Remaining')} {remainingLabel(item)}</span>
          {/if}
        </div>
      </div>

      <div class="card-body">
        <div class="card-badges">
          {#if item.status === 'live'}
            <span class="ui-pill ui-pill--live">
              <span class="live-dot" aria-hidden="true"></span>
              <span>{t('Đang diễn ra', 'Happening now')}</span>
            </span>
          {/if}
          <span class="room-badge">{roomNamesById.get(item.room_id) ?? t('Phòng không tồn tại', 'Room not found')}</span>
          {#if item.kind === 'occurrence'}
            <button type="button" class="series-tag-btn" onclick={() => openSeriesForItem(item.seriesId)} title={t('Mở trong tab Chuỗi lịch', 'Open in Recurring series tab')}>
              <Icon name="refresh" />
              <span>{t('Chuỗi lặp', 'Recurring')}</span>
            </button>
          {:else}
            <span class="ui-pill ui-pill--neutral">{t('Lịch đơn', 'Single')}</span>
          {/if}
          {#if item.private}
            <span class="ui-pill ui-pill--neutral">
              <Icon name="lock" />
              <span>{t('Riêng tư', 'Private')}</span>
            </span>
          {/if}
          {#if item.rescheduled}
            <span class="ui-pill ui-pill--neutral">{t('Đã đổi phòng/giờ', 'Rescheduled')}</span>
          {/if}
          {#if item.conflicting}
            <span class="ui-pill ui-pill--warning" role="status">
              <Icon name="warning" />
              <span>{t('Đang trùng lịch', 'Conflicting')}</span>
            </span>
          {/if}
          {#if item.skipped}
            <span class="ui-pill ui-pill--neutral">
              <Icon name="close" />
              <span>{t('Đã bỏ qua khi tạo', 'Skipped on creation')}</span>
            </span>
          {:else if item.canceled}
            <span class="ui-pill ui-pill--danger">{t('Đã hủy', 'Canceled')}</span>
          {/if}
        </div>

        <strong class="card-title">{item.title}</strong>

        <div class="card-meta">
          <span>{t('Người tổ chức', 'Organizer')}: <strong>{item.organizer}</strong></span>
        </div>
      </div>

      {#if !item.canceled && !item.skipped}
        <div class="card-actions">
          {#if item.kind === 'single'}
            <button class="secondary" type="button" disabled={busy} aria-label={`${t('Sửa lịch', 'Edit booking')} ${item.title}`} onclick={() => edit(item.booking)}>{t('Sửa', 'Edit')}</button>
            <button class="danger" type="button" disabled={busy} aria-label={`${t('Hủy lịch', 'Cancel booking')} ${item.title}`} onclick={() => cancel(item.booking)}>{t('Hủy lịch', 'Cancel booking')}</button>
          {:else}
            <button class="secondary" type="button" disabled={busy} onclick={() => editOccurrence(item.series, item.occurrence)}>{t('Sửa buổi', 'Edit occurrence')}</button>
            <button class="danger" type="button" disabled={busy} onclick={() => cancelOccurrence(item.series, item.occurrence)}>{t('Hủy buổi', 'Cancel occurrence')}</button>
            <button class="secondary" type="button" disabled={busy} onclick={() => editSeries(item.series, 'from', item.occurrence)}>{t('Sửa từ buổi này', 'Edit from here')}</button>
            <button class="danger" type="button" disabled={busy} onclick={() => cancelSeries(item.series, 'from', item.originalStarts)}>{t('Hủy từ buổi này', 'Cancel from here')}</button>
          {/if}
        </div>
      {/if}
    </li>
  {/snippet}

  <div class="subtabs-bar" role="tablist" aria-label={t('Chế độ xem lịch phòng', 'Room schedule views')}>
    <button
      bind:this={tabButtons.schedule}
      id="tab-schedule"
      type="button"
      role="tab"
      class="subtab-btn"
      aria-selected={activeTab === 'schedule'}
      aria-controls="panel-schedule"
      tabindex={activeTab === 'schedule' ? 0 : -1}
      onclick={() => selectTab('schedule')}
      onkeydown={onTabKeydown}
    >
      <Icon name="calendar" />
      <span>{t('Lịch họp', 'Schedule')}</span>
      <span class="ui-pill" class:ui-pill--accent={activeTab === 'schedule'} class:ui-pill--neutral={activeTab !== 'schedule'}>
        {allPartitioned.live.length + allPartitioned.upcoming.length}
      </span>
    </button>
    {#if seriesEnabled}
      <button
        bind:this={tabButtons.series}
        id="tab-series"
        type="button"
        role="tab"
        class="subtab-btn"
        aria-selected={activeTab === 'series'}
        aria-controls="panel-series"
        tabindex={activeTab === 'series' ? 0 : -1}
        onclick={() => selectTab('series')}
        onkeydown={onTabKeydown}
      >
        <Icon name="refresh" />
        <span>{t('Chuỗi lịch', 'Recurring series')}</span>
        <span class="ui-pill" class:ui-pill--accent={activeTab === 'series'} class:ui-pill--neutral={activeTab !== 'series'}>
          {activeSeriesCount}
        </span>
      </button>
    {/if}
  </div>

  <div class="ui-view-body bookings-main">
    <div id="panel-schedule" role="tabpanel" aria-labelledby="tab-schedule" hidden={activeTab !== 'schedule'}>
      <div class="schedule-toolbar">
        <div class="scope-pills" role="group" aria-label={t('Lọc theo trạng thái thời gian', 'Filter by time status')}>
          <button
            type="button"
            class="scope-pill"
            class:is-active={timeScope === 'current'}
            aria-pressed={timeScope === 'current'}
            onclick={() => timeScope = 'current'}
          >
            <span>{t('Đang & sắp tới', 'Live & upcoming')}</span>
            <span class="scope-count">{partitioned.live.length + partitioned.upcoming.length}</span>
          </button>
          <button
            type="button"
            class="scope-pill"
            class:is-active={timeScope === 'past'}
            aria-pressed={timeScope === 'past'}
            onclick={() => timeScope = 'past'}
          >
            <span>{t('Đã trôi qua', 'Past')}</span>
            <span class="scope-count">{partitioned.past.length}</span>
          </button>
          <button
            type="button"
            class="scope-pill"
            class:is-active={timeScope === 'inactive'}
            aria-pressed={timeScope === 'inactive'}
            onclick={() => timeScope = 'inactive'}
          >
            <span>{t('Đã hủy / Bỏ qua', 'Canceled / Skipped')}</span>
            <span class="scope-count">{partitioned.inactive.length}</span>
          </button>
        </div>

        <div class="schedule-filters">
          <label class="sr-only" for="schedule-room-filter">{t('Lọc theo phòng', 'Filter by room')}</label>
          <select id="schedule-room-filter" bind:value={filterRoomId} aria-label={t('Lọc theo phòng', 'Filter by room')}>
            <option value="">{t('Tất cả phòng', 'All rooms')}</option>
            {#each rooms as room (room.id)}
              <option value={String(room.id)}>{room.name}{room.active ? '' : ` (${t('Ngừng dùng', 'Inactive')})`}</option>
            {/each}
          </select>

          <div class="search-wrap">
            <label class="sr-only" for="schedule-search">{t('Tìm kiếm lịch họp', 'Search schedule')}</label>
            <input
              id="schedule-search"
              type="search"
              bind:value={searchQuery}
              placeholder={t('Tìm tiêu đề, người tổ chức…', 'Search title, organizer…')}
            />
          </div>

          {#if hasFilters}
            <button type="button" class="secondary clear-filter-btn" onclick={clearFilters}>{t('Xóa lọc', 'Clear')}</button>
          {/if}
        </div>
      </div>

      {#if loading}
        <p class="ui-loading" role="status">
          <span class="ui-spinner" aria-hidden="true"></span>
          <span>{t('Đang tải lịch phòng…', 'Loading bookings…')}</span>
        </p>
      {:else if timeScope === 'current'}
        {#if liveBlockItems.length === 0 && partitioned.upcoming.length === 0}
          <div class="ui-empty">
            {#if hasFilters}
              <strong>{t('Không có lịch phù hợp.', 'No matching bookings.')}</strong>
              <p>{t('Không có lịch đang diễn ra hoặc sắp tới khớp bộ lọc hiện tại.', 'No live or upcoming bookings match the current filter.')}</p>
              <div class="empty-actions">
                <button type="button" class="secondary" onclick={clearFilters}>{t('Xóa bộ lọc', 'Clear filters')}</button>
              </div>
            {:else if allScheduleItems.length === 0}
              <strong>{t('Chưa có lịch.', 'No bookings yet.')}</strong>
              <p>{t('Bấm "Tạo lịch" để tạo cuộc họp mới.', 'Click "Create booking" to add a new meeting.')}</p>
            {:else}
              <strong>{t('Hiện không có lịch nào đang diễn ra hoặc sắp tới.', 'No live or upcoming bookings right now.')}</strong>
              <p>{t('Bạn có thể xem lại các cuộc họp cũ ở mục "Đã trôi qua" hoặc tạo lịch mới.', 'Check "Past" for previous meetings or create a new booking.')}</p>
            {/if}
          </div>
        {:else}
          <div class="schedule-sections">
            {#if liveBlockItems.length > 0}
              <div class="timeline-block timeline-block--live" class:is-only-canceled={partitioned.live.length === 0} role="region" aria-labelledby="live-heading">
                <div class="block-header">
                  {#if partitioned.live.length > 0}
                    <span class="live-dot" aria-hidden="true"></span>
                  {/if}
                  <h3 id="live-heading">{t('Đang diễn ra', 'Happening now')}</h3>
                  {#if partitioned.live.length > 0}
                    <span class="ui-pill ui-pill--live">{partitioned.live.length}</span>
                  {/if}
                  {#if partitioned.canceledLive.length > 0}
                    <span class="ui-pill ui-pill--danger">{partitioned.canceledLive.length} {t('đã hủy', 'canceled')}</span>
                  {/if}
                </div>
                <ul class="ui-card-list">
                  {#each liveBlockItems as item (item.key)}
                    {@render scheduleCard(item)}
                  {/each}
                </ul>
              </div>
            {/if}

            {#if partitioned.upcoming.length > 0}
              <div class="timeline-block" role="region" aria-labelledby="upcoming-heading">
                <div class="block-header">
                  <h3 id="upcoming-heading">{t('Sắp diễn ra', 'Upcoming')}</h3>
                  <span class="ui-pill ui-pill--neutral">{partitioned.upcoming.length}</span>
                </div>
                <div class="date-groups">
                  {#each upcomingGroups as group (group.date)}
                    {@const heading = formatDateHeading(group.date, anchors, language)}
                    <div class="date-group">
                      <div class="date-group-header">
                        <strong>{heading.label}</strong>
                        {#if heading.date}
                          <span class="date-group-sub">{heading.date}</span>
                        {/if}
                        <span class="ui-pill ui-pill--neutral">{group.items.length}</span>
                      </div>
                      <ul class="ui-card-list">
                        {#each group.items as item (item.key)}
                          {@render scheduleCard(item)}
                        {/each}
                      </ul>
                    </div>
                  {/each}
                </div>
              </div>
            {/if}
          </div>
        {/if}
      {:else if timeScope === 'past'}
        {#if partitioned.past.length === 0}
          <div class="ui-empty">
            <strong>{hasFilters ? t('Không có lịch quá khứ phù hợp.', 'No matching past bookings.') : t('Chưa có lịch nào đã trôi qua.', 'No past bookings yet.')}</strong>
            {#if hasFilters}
              <div class="empty-actions">
                <button type="button" class="secondary" onclick={clearFilters}>{t('Xóa bộ lọc', 'Clear filters')}</button>
              </div>
            {/if}
          </div>
        {:else}
          <div class="date-groups">
            {#each pastGroups as group (group.date)}
              {@const heading = formatDateHeading(group.date, anchors, language)}
              <div class="date-group">
                <div class="date-group-header">
                  <strong>{heading.label}</strong>
                  {#if heading.date}
                    <span class="date-group-sub">{heading.date}</span>
                  {/if}
                  <span class="ui-pill ui-pill--neutral">{group.items.length}</span>
                </div>
                <ul class="ui-card-list">
                  {#each group.items as item (item.key)}
                    {@render scheduleCard(item)}
                  {/each}
                </ul>
              </div>
            {/each}
          </div>
        {/if}
      {:else}
        {#if partitioned.inactive.length === 0}
          <div class="ui-empty">
            <strong>{hasFilters ? t('Không có lịch đã hủy hoặc bỏ qua phù hợp.', 'No matching canceled or skipped bookings.') : t('Không có lịch đã hủy hoặc bỏ qua.', 'No canceled or skipped bookings.')}</strong>
            {#if hasFilters}
              <div class="empty-actions">
                <button type="button" class="secondary" onclick={clearFilters}>{t('Xóa bộ lọc', 'Clear filters')}</button>
              </div>
            {/if}
          </div>
        {:else}
          <div class="date-groups">
            {#each inactiveGroups as group (group.date)}
              {@const heading = formatDateHeading(group.date, anchors, language)}
              <div class="date-group">
                <div class="date-group-header">
                  <strong>{heading.label}</strong>
                  {#if heading.date}
                    <span class="date-group-sub">{heading.date}</span>
                  {/if}
                  <span class="ui-pill ui-pill--neutral">{group.items.length}</span>
                </div>
                <ul class="ui-card-list">
                  {#each group.items as item (item.key)}
                    {@render scheduleCard(item)}
                  {/each}
                </ul>
              </div>
            {/each}
          </div>
        {/if}
      {/if}
    </div>

    {#if seriesEnabled}
      <div id="panel-series" role="tabpanel" aria-labelledby="tab-series" hidden={activeTab !== 'series'}>
        <div class="block-header">
          <h3>{t('Quản lý chuỗi lịch lặp', 'Manage recurring series')}</h3>
          <span class="ui-pill ui-pill--neutral">{series.length}</span>
        </div>
        <p class="policy-note">
          {t('Lịch đơn được kiểm tra toàn bộ; xung đột giữa các chuỗi chỉ được kiểm tra trong 12 tháng. Xung đột ngoài cửa sổ có thể được lưu và chưa được cảnh báo cho đến khi vào cửa sổ quét. Cảnh báo không được bảo đảm nếu worker lỗi hoặc quá hạn; hãy kiểm tra thủ công lịch xa. Có thể sửa hoặc hủy từng buổi, từ buổi này trở đi hoặc toàn chuỗi; thay đổi làm mất giờ gốc của ngoại lệ sẽ bị từ chối.', 'Single bookings are checked throughout; conflicts between series are checked only within 12 months. Conflicts outside this window can be saved and are not alerted until they enter the scan window. Alerts are not guaranteed if the worker fails or is overdue; manually check distant schedules. Individual occurrences, this-and-following, or entire series can be edited or canceled; changes that would drop an exception’s original start are rejected.')}
        </p>
        {#if loading}
          <p class="ui-loading" role="status">
            <span class="ui-spinner" aria-hidden="true"></span>
            <span>{t('Đang tải chuỗi lịch…', 'Loading series…')}</span>
          </p>
        {:else if sortedSeries.length === 0}
          <div class="ui-empty">
            <strong>{t('Chưa có chuỗi lịch lặp nào.', 'No recurring series yet.')}</strong>
            <p>{t('Bấm "Tạo lịch" và bật tùy chọn lặp lại để thiết lập lịch họp định kỳ.', 'Click "Create booking" and choose a repeat pattern to set up a recurring meeting.')}</p>
          </div>
        {:else}
          <ul class="ui-card-list">
            {#each sortedSeries as s (s.id)}
              {@const nextOcc = nextSeriesOccurrence(s, nowSec)}
              <li
                class="ui-card"
                class:is-canceled={s.canceled}
                class:is-editing={(composerState?.kind === 'series' && composerState.series?.id === s.id) || focusedSeriesId === s.id}
              >
                <div class="series-card-head">
                  <div>
                    <div class="card-badges">
                      <span class="room-badge">{rooms.find(r => r.id === s.room_id)?.name ?? s.room_id}</span>
                      {#if s.private}<span class="ui-pill ui-pill--neutral">{t('(Riêng tư)', '(Private)')}</span>{/if}
                      {#if s.canceled}<span class="ui-pill ui-pill--danger">{t('(Đã hủy)', '(Canceled)')}</span>{/if}
                      <span class="ui-pill ui-pill--accent">
                        {t('Lặp mỗi', 'Repeat every')} {s.rule.rule.Interval} {s.rule.rule.Frequency === 1 ? t('ngày', 'days') : s.rule.rule.Frequency === 2 ? t('tuần', 'weeks') : t('tháng', 'months')}
                      </span>
                    </div>
                    <strong class="card-title">{s.title}</strong>
                    <p class="series-organizer">
                      {t('Người tổ chức', 'Organizer')}: {s.organizer}
                      {#if nextOcc}
                        · <span class="series-next-occ">{t('Buổi tiếp theo:', 'Next occurrence:')} <span class="mono">{localTime(nextOcc.starts, zone)}</span></span>
                      {/if}
                    </p>
                  </div>
                  {#if !s.canceled}
                    <div class="card-actions">
                      <button class="secondary" type="button" disabled={busy} onclick={() => editSeries(s, 'all')}>{t('Sửa chuỗi', 'Edit series')}</button>
                      <button class="danger" type="button" disabled={busy} onclick={() => cancelSeries(s, 'all')}>{t('Hủy chuỗi', 'Cancel series')}</button>
                    </div>
                  {/if}
                </div>

                <div class="series-meta-grid">
                  <div><span>{t('Múi giờ chuỗi', 'Series time zone')}</span><strong class="mono">{s.rule.location}</strong></div>
                  <div><span>{t('Bắt đầu', 'Start')}</span><strong class="mono">{localTimeSeconds(Date.parse(s.rule.rule.Start) / 1000, s.rule.location)}</strong></div>
                  <div>
                    <span>{t('Quy tắc', 'Pattern')}</span>
                    <strong>
                      {#if s.rule.rule.Frequency === 2}{t('thứ', 'weekdays')}: {(s.rule.rule.Weekdays ?? []).join(', ')}{/if}
                      {#if s.rule.rule.Frequency === 3}{s.rule.rule.MonthDay ? `${t('ngày', 'day')} ${s.rule.rule.MonthDay}` : `${t('thứ tự', 'position')} ${s.rule.rule.Nth}, ${t('thứ', 'weekday')} ${s.rule.rule.NthWeekday}`}{/if}
                      {#if s.rule.rule.Frequency === 1}{t('Hàng ngày', 'Daily')}{/if}
                      ·
                      {#if s.rule.rule.Count}{s.rule.rule.Count} {t('buổi', 'occurrences')}{:else if s.rule.rule.Until.startsWith('0001-01-01')}{t('không có ngày kết thúc', 'no end date')}{:else}{t('đến hết ngày', 'through date')} {s.rule.rule.Until.slice(0, 10)}{/if}
                    </strong>
                  </div>
                  <div><span>{t('Mốc bảo vệ khi tạo chuỗi (không biểu thị cửa sổ quét hiện tại)', 'Creation-time conflict protection horizon (not the current scan window)')}</span><strong class="mono">{localTimeSeconds(s.checked_through, s.rule.location)} ({s.rule.location})</strong></div>
                </div>

                <details class="occurrences-details" open={focusedSeriesId === s.id}>
                  <summary>{t('Xem các buổi', 'View occurrences')} ({s.occurrences.length})</summary>
                  <ul class="occurrences-list">
                    {#each s.occurrences as occurrence (occurrence.original_starts)}
                      {@const occStatus = classifyBookingStatus({ ...occurrence, canceled: s.canceled || occurrence.canceled }, nowSec)}
                      {@const isOverridden = !occurrence.canceled && (occurrence.room_id !== s.room_id || occurrence.starts !== occurrence.original_starts)}
                      {@const isConflicting = !occurrence.canceled && activeAlertKeys.has(`${s.id}:${occurrence.original_starts}`)}
                      <li class="occurrence-row" class:is-canceled={occurrence.canceled} class:is-past={occStatus === 'past'}>
                        <div class="occ-info">
                          <span class="mono">{localTimeSeconds(occurrence.starts, zone)} — {localTimeSeconds(occurrence.ends, zone)}</span>
                          <span>{occurrence.title} · {rooms.find(r => r.id === occurrence.room_id)?.name ?? occurrence.room_id}</span>
                          <div class="card-badges">
                            {#if occStatus === 'live'}
                              <span class="ui-pill ui-pill--live">{t('Đang diễn ra', 'Happening now')}</span>
                            {:else if occStatus === 'past'}
                              <span class="ui-pill ui-pill--neutral">{t('Đã trôi qua', 'Past')}</span>
                            {/if}
                            {#if occurrence.skipped}
                              <span class="ui-pill ui-pill--neutral">
                                <Icon name="close" />
                                <span>{t('Đã bỏ qua khi tạo', 'Skipped on creation')}</span>
                              </span>
                            {:else if occurrence.canceled}
                              <span class="ui-pill ui-pill--danger">{t('(Đã hủy)', '(Canceled)')}</span>
                            {/if}
                            {#if isOverridden}
                              <span class="ui-pill ui-pill--neutral">{t('Đã đổi phòng/giờ', 'Rescheduled')}</span>
                            {/if}
                            {#if isConflicting}
                              <span class="ui-pill ui-pill--warning" role="status">
                                <Icon name="warning" />
                                <span>{t('Đang trùng lịch', 'Conflicting')}</span>
                              </span>
                            {/if}
                          </div>
                        </div>
                        {#if !s.canceled && !occurrence.canceled}
                          <div class="card-actions">
                            <button class="secondary" type="button" disabled={busy} onclick={() => editOccurrence(s, occurrence)}>{t('Sửa buổi', 'Edit occurrence')}</button>
                            <button class="danger" type="button" disabled={busy} onclick={() => cancelOccurrence(s, occurrence)}>{t('Hủy buổi', 'Cancel occurrence')}</button>
                            <button class="secondary" type="button" disabled={busy} onclick={() => editSeries(s, 'from', occurrence)}>{t('Sửa từ buổi này', 'Edit from here')}</button>
                            <button class="danger" type="button" disabled={busy} onclick={() => cancelSeries(s, 'from', occurrence.original_starts)}>{t('Hủy từ buổi này', 'Cancel from here')}</button>
                          </div>
                        {/if}
                      </li>
                    {/each}
                  </ul>
                </details>
              </li>
            {/each}
          </ul>
        {/if}
      </div>
    {/if}
  </div>
</section>
{/if}

<ConfirmDialog bind:this={confirmDialog} {language} />

<style>
  .tz-pill {
    font-size: 0.84rem;
    padding: 0.35rem 0.8rem;
  }

  .health-panel {
    margin-top: 1.15rem;
    padding: 1.05rem 1.15rem;
    border: 1px solid var(--warning-border);
    border-radius: var(--radius-md);
    background: var(--warning-soft);
  }

  .health-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
  }

  .health-header h3 {
    margin: 0;
  }

  .health-compact {
    margin-top: 1.1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-subtle);
  }

  .health-compact-summary {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.65rem;
    padding: 0.65rem 0.95rem;
    cursor: pointer;
    list-style: none;
    font-size: 0.88rem;
    color: var(--ink-secondary);
  }

  .health-compact-summary::-webkit-details-marker {
    display: none;
  }

  .health-compact-left {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
  }

  .health-compact-left :global(.icon) {
    color: var(--accent);
  }

  .health-compact-meta {
    color: var(--ink-muted);
    font-size: 0.8rem;
  }

  .health-compact-toggle {
    font-size: 0.82rem;
    font-weight: 650;
    color: var(--accent);
  }

  .health-compact-body {
    padding: 0 0.95rem 0.95rem;
    border-top: 1px solid var(--border-subtle);
  }

  .subtabs-bar {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin-top: 1.25rem;
    padding-bottom: 0.75rem;
    border-bottom: 1px solid var(--border-subtle);
  }

  .subtab-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 2.5rem;
    padding: 0.45rem 0.95rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    color: var(--ink-secondary);
    font-weight: 650;
    font-size: 0.92rem;
    cursor: pointer;
    transition: background var(--duration-fast) var(--ease-out), border-color var(--duration-fast) var(--ease-out), color var(--duration-fast) var(--ease-out);
  }

  .subtab-btn:hover:not(:disabled) {
    background: var(--bg-surface) !important;
    border-color: var(--border-strong) !important;
    color: var(--ink-primary) !important;
  }

  .subtab-btn[aria-selected='true'],
  .subtab-btn[aria-selected='true']:hover:not(:disabled) {
    background: var(--bg-surface) !important;
    border-color: var(--accent) !important;
    color: var(--accent-ink) !important;
    box-shadow: var(--shadow-xs);
  }

  .subtab-btn[aria-selected='true']:hover:not(:disabled) {
    background: var(--accent-soft) !important;
  }

  .schedule-toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.85rem;
    margin-bottom: 1.15rem;
  }

  .scope-pills {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
    padding: 0.25rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-subtle);
  }

  .scope-pill {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    min-height: 2.15rem !important;
    padding: 0.3rem 0.75rem !important;
    border: 1px solid transparent !important;
    border-radius: var(--radius-sm) !important;
    background: transparent !important;
    color: var(--ink-secondary) !important;
    font-size: 0.86rem !important;
    font-weight: 600 !important;
    cursor: pointer;
  }

  .scope-pill:hover:not(:disabled) {
    color: var(--ink-primary) !important;
    background: var(--bg-surface) !important;
  }

  .scope-pill.is-active {
    background: var(--bg-surface) !important;
    border-color: var(--border-strong) !important;
    color: var(--ink-primary) !important;
    box-shadow: var(--shadow-xs);
  }

  .scope-count {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 1.4rem;
    padding: 0.05rem 0.4rem;
    border-radius: var(--radius-pill);
    background: var(--bg-muted);
    color: var(--ink-secondary);
    font-size: 0.75rem;
    font-weight: 700;
    font-variant-numeric: tabular-nums;
  }

  .scope-pill.is-active .scope-count {
    background: var(--accent-soft);
    color: var(--accent-ink);
  }

  .schedule-filters {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    flex: 1 1 20rem;
    justify-content: flex-end;
  }

  .schedule-filters select {
    width: auto !important;
    min-width: 10.5rem;
    max-width: 16rem;
    min-height: 2.35rem !important;
  }

  .search-wrap {
    flex: 1 1 12rem;
    max-width: 17rem;
  }

  .search-wrap input {
    min-height: 2.35rem !important;
  }

  .clear-filter-btn {
    min-height: 2.35rem !important;
    padding-inline: 0.75rem !important;
  }

  .empty-actions {
    margin-top: 0.85rem;
  }

  .schedule-sections {
    display: grid;
    gap: 1.5rem;
  }

  .timeline-block--live {
    padding: 1rem 1.1rem;
    border: 1px solid var(--success-border);
    border-radius: var(--radius-md);
    background: var(--success-soft);
  }

  .timeline-block--live.is-only-canceled {
    border-color: var(--border-strong);
    background: var(--bg-surface);
  }

  .timeline-block--live .booking-card.is-canceled {
    border-style: dashed;
  }

  .date-groups {
    display: grid;
    gap: 1.2rem;
  }

  .date-group {
    display: grid;
    gap: 0.55rem;
  }

  .date-group-header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    padding-bottom: 0.35rem;
    border-bottom: 1px solid var(--border-subtle);
    color: var(--ink-primary);
    font-size: 0.94rem;
  }

  .date-group-sub {
    color: var(--ink-muted);
    font-size: 0.84rem;
    font-weight: 500;
  }

  .live-dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--success);
    flex-shrink: 0;
    animation: live-pulse 2s ease-in-out infinite;
  }

  @keyframes live-pulse {
    0%, 100% { opacity: 1; transform: scale(1); }
    50% { opacity: 0.45; transform: scale(0.85); }
  }

  @media (prefers-reduced-motion: reduce) {
    .live-dot {
      animation: none;
    }
  }

  .ui-pill--live {
    background: var(--success-soft);
    border-color: var(--success-border);
    color: var(--success-ink);
  }

  .series-tag-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.3rem;
    min-height: auto !important;
    padding: 0.18rem 0.6rem !important;
    border: 1px solid var(--accent-border) !important;
    border-radius: var(--radius-pill) !important;
    background: var(--accent-soft) !important;
    color: var(--accent-ink) !important;
    font-size: 0.76rem !important;
    font-weight: 650 !important;
    cursor: pointer;
  }

  .series-tag-btn:hover:not(:disabled) {
    background: var(--accent-soft-hover) !important;
    border-color: var(--accent) !important;
    color: var(--accent-ink) !important;
  }

  .card-time-col {
    flex: 0 0 9.5rem;
    display: grid;
    gap: 0.2rem;
    align-content: start;
    padding-right: 0.75rem;
    border-right: 1px solid var(--border-subtle);
  }

  .card-time-range {
    font-size: 0.92rem;
    font-weight: 700;
    color: var(--ink-primary);
  }

  .card-time-meta {
    font-size: 0.78rem;
    color: var(--ink-muted);
  }

  .live-remaining {
    color: var(--success-ink);
    font-weight: 650;
  }

  .card-meta {
    font-size: 0.85rem;
    color: var(--ink-muted);
  }

  .card-meta strong {
    color: var(--ink-secondary);
    font-weight: 600;
  }

  .booking-card.is-live {
    border-color: var(--success-border);
    background: var(--bg-surface);
    box-shadow: var(--shadow-xs);
  }

  .booking-card.is-past {
    opacity: 0.84;
  }

  .occurrence-row.is-past {
    opacity: 0.82;
  }

  .series-card-head {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 0.75rem;
    margin-bottom: 0.65rem;
  }

  .series-next-occ {
    color: var(--accent);
    font-weight: 600;
  }

  .scan-rooms-details summary,
  .occurrences-details summary {
    cursor: pointer;
    font-weight: 650;
    font-size: 0.9rem;
    color: var(--accent);
    padding: 0.35rem 0;
  }

  .scan-rooms-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr));
    gap: 0.65rem;
    margin-top: 0.65rem !important;
  }

  .scan-room-chip {
    padding: 0.7rem 0.85rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-subtle);
    background: var(--bg-surface);
  }

  .scan-room-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
    margin-bottom: 0.25rem;
  }

  .scan-room-chip small {
    display: block;
    color: var(--ink-muted);
    font-size: 0.76rem;
    line-height: 1.35;
  }

  .alert-note {
    margin: 0.75rem 0 0.5rem;
    font-size: 0.86rem;
    color: var(--ink-muted);
  }

  .alerts-list {
    display: grid;
    gap: 0.6rem;
  }

  .alert-card {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.75rem;
    padding: 0.85rem 1rem;
    border: 1px solid var(--warning-border);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }

  .alert-card.is-ack {
    border-color: var(--border-subtle);
    opacity: 0.85;
  }

  .alert-info {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
  }

  .sep {
    margin-inline: 0.35rem;
    color: var(--ink-muted);
  }

  .bookings-main {
    display: grid;
    gap: 1.25rem;
    min-width: 0;
    margin-top: 1rem;
  }

  .block-header {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    margin-bottom: 0.75rem;
  }

  .block-header h3 {
    margin: 0;
  }

  .booking-card {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.85rem;
  }

  .booking-card.is-canceled {
    opacity: 0.72;
    background: var(--bg-subtle);
  }

  .card-body {
    min-width: 0;
    flex: 1 1 16rem;
    display: grid;
    gap: 0.3rem;
  }

  .card-badges {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.4rem;
  }

  .card-title {
    font-size: 1.04rem;
    color: var(--ink-primary);
  }

  .card-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.45rem;
  }

  @media (max-width: 720px) {
    .card-time-col {
      flex: 1 1 100%;
      border-right: 0;
      border-bottom: 1px solid var(--border-subtle);
      padding-right: 0;
      padding-bottom: 0.5rem;
    }
    .schedule-filters {
      justify-content: flex-start;
    }
    .schedule-filters select,
    .search-wrap {
      max-width: none;
      flex: 1 1 10rem;
    }
  }

  .policy-note {
    margin: 0 0 0.85rem;
    padding: 0.75rem 0.95rem;
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    border: 1px solid var(--border-subtle);
    font-size: 0.84rem;
    line-height: 1.45;
    color: var(--ink-muted);
  }

  .series-organizer {
    margin: 0.25rem 0 0.65rem;
    font-size: 0.88rem;
    color: var(--ink-muted);
  }

  .series-meta-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(12rem, 1fr));
    gap: 0.6rem;
    padding: 0.75rem;
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    margin-bottom: 0.65rem;
  }

  .series-meta-grid > div {
    display: grid;
    gap: 0.15rem;
  }

  .series-meta-grid span {
    font-size: 0.75rem;
    color: var(--ink-muted);
  }

  .series-meta-grid strong {
    font-size: 0.84rem;
    color: var(--ink-primary);
  }

  .occurrences-list {
    display: grid;
    gap: 0.5rem;
    margin-top: 0.5rem !important;
  }

  .occurrence-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.65rem;
    padding: 0.65rem 0.8rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
  }

  .occurrence-row.is-canceled {
    opacity: 0.7;
  }

  .occ-info {
    display: grid;
    gap: 0.2rem;
    font-size: 0.86rem;
  }

  .alert-head-pills,
  .alert-pair {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.45rem;
  }
</style>
