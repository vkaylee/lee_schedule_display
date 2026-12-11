<script>
  import { apiFetch } from './api.js';
  import { coalescedReload } from './reload.js';
  import { onMount, tick } from 'svelte';
  import Icon from './Icon.svelte';
  import Banner from './Banner.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import Modal from './Modal.svelte';
  import BookingComposer from './BookingComposer.svelte';
  let confirmDialog = $state();
  import { localTime, localTimeSeconds, addMinutesLocal, formatDuration } from './timezone.js';
  import {
    normalizeBookings,
    canModifyBooking,
    organizerSuggestions,
    filterAndPartitionBookings,
    groupByLocalDate,
    relativeDateAnchors,
    formatDateHeading,
    nextSeriesOccurrence,
    classifyBookingStatus,
    computeRoomAvailability,
    buildTimelineModel,
  } from './bookings-view.js';
  import { translate } from './i18n.js';

  let {
    csrf,
    language = 'vi',
    defaultOrganizer = '',
    canReadRooms = false,
    canManage = false,
    canReadAlerts = false,
    canAckAlerts = false,
  } = $props();
  const t = (vi, en) => translate(vi, en, language);

  let rooms = $state([]), bookings = $state([]), series = $state([]), loading = $state(true), loadFailed = $state(false), error = $state(''), notice = $state(''), busy = $state(false), zone = $state('');
  let composerState = $state(null);
  let composerSeq = 0;
  let alerts = $state([]), scanStatus = $state(null);
  const seriesEnabled = true;
  const activeAlertKeys = $derived(new Set(alerts.flatMap(a => [`${a.series_a}:${a.original_a}`, `${a.series_b}:${a.original_b}`])));

  let activeTab = $state('schedule');
  let scheduleMode = $state('timeline');
  $effect(() => {
    if (!canReadRooms && scheduleMode === 'timeline') scheduleMode = 'list';
  });
  let selectedDate = $state('');
  let showScanDetails = $state(false);
  let timeScope = $state('current');
  let filterRoomId = $state('');
  let searchQuery = $state('');
  let focusedSeriesId = $state(null);
  let nowSec = $state(Math.floor(Date.now() / 1000));
  let tabButtons = $state({});
  let auditEntries = $state([]);
  let auditLoading = $state(false);
  let auditError = $state('');
  let auditLoaded = $state(false);
  let historyModal = $state(null);

  const roomNamesById = $derived(new Map(rooms.map(r => [r.id, r.name])));
  const allScheduleItems = $derived(normalizeBookings(bookings, series));
  const organizerOptions = $derived(organizerSuggestions(allScheduleItems, nowSec));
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

  const roomAvailability = $derived(computeRoomAvailability(rooms, allScheduleItems, nowSec, zone));
  const effectiveDate = $derived(selectedDate || anchors.today);
  const timeline = $derived(buildTimelineModel(rooms, allScheduleItems, effectiveDate, zone, { roomId: filterRoomId }));
  const timelineHeading = $derived(effectiveDate ? formatDateHeading(effectiveDate, anchors, language) : { label: '', date: '' });
  const timelineNowPct = $derived.by(() => {
    if (!effectiveDate || effectiveDate !== anchors.today || timeline.dayStartSec === null || timeline.totalMinutes <= 0) return null;
    const nowMin = (nowSec - timeline.dayStartSec) / 60;
    if (nowMin < timeline.displayStartMin || nowMin > timeline.displayEndMin) return null;
    return ((nowMin - timeline.displayStartMin) / timeline.totalMinutes) * 100;
  });

  $effect(() => {
    if (!selectedDate && anchors.today) {
      selectedDate = anchors.today;
    }
  });

  const load = coalescedReload(async () => {
    try {
      const [r, b, z, s, a, status] = await Promise.all([
        canReadRooms ? apiFetch('/api/rooms', { cache: 'no-store' }) : Promise.resolve(null),
        apiFetch('/api/bookings', { cache: 'no-store' }),
        apiFetch('/api/timezone', { cache: 'no-store' }),
        seriesEnabled ? apiFetch('/api/series', { cache: 'no-store' }) : Promise.resolve(null),
        canReadAlerts ? apiFetch('/api/alerts', { cache: 'no-store' }) : Promise.resolve(null),
        canReadAlerts ? apiFetch('/api/alerts/status', { cache: 'no-store' }) : Promise.resolve(null),
      ]);
      if (b.status === 403 || (s && s.status === 403)) {
        rooms = []; bookings = []; series = []; alerts = []; scanStatus = null; composerState = null;
        loadFailed = true;
        error = ['Bạn không có quyền xem lịch phòng.', 'You do not have permission to view bookings.'];
        return;
      }
      if ((r && !r.ok) || !b.ok || !z.ok || (a && !a.ok) || (status && !status.ok) || (s && !s.ok)) throw new Error();
      rooms = r ? await r.json() : [];
      bookings = await b.json();
      zone = (await z.json()).timezone;
      series = s ? await s.json() : [];
      alerts = a ? await a.json() : [];
      scanStatus = status ? await status.json() : null;
      loadFailed = false;
      error = '';
      nowSec = Math.floor(Date.now() / 1000);
      if (activeTab === 'audit') {
        void loadAuditFeed();
      } else {
        auditLoaded = false;
      }
    } catch { loadFailed = true; scanStatus = null; error = ['Không thể tải lịch hoặc trạng thái kiểm tra.', 'Could not load bookings or scan status.']; }
    finally { loading = false; }
  });
  async function acknowledge(a) {
    if (!canAckAlerts) return;
    busy = true;
    try { const response = await apiFetch(`/api/alerts/${a.id}/acknowledge`, {method:'POST',headers:{'X-CSRF-Token':csrf}}); if (!response.ok) throw new Error(); await load(); }
    catch { error = ['Không thể xác nhận cảnh báo.', 'Could not acknowledge alert.']; }
    finally { busy = false; }
  }
  function openCreateBooking(updateHash = true, prefill = null) {
    if (!canManage) return;
    notice = '';
    error = '';
    composerState = { key: ++composerSeq, kind: 'create', ...(prefill ? { prefill } : {}) };
    if (updateHash && window.location.hash !== '#bookings/new') {
      window.location.hash = '#bookings/new';
    }
  }
  function openQuickCreate(roomId, quickRange) {
    if (!canManage) return;
    if (!quickRange) {
      openCreateBooking(true, { roomId: String(roomId) });
      return;
    }
    openCreateBooking(true, {
      roomId: String(roomId),
      startDate: quickRange.startDate,
      startTime: quickRange.startTime,
      endDate: quickRange.endDate,
      endTime: quickRange.endTime,
    });
  }
  function openSlotBooking(roomId, slot) {
    if (!canManage) return;
    openCreateBooking(true, {
      roomId: String(roomId),
      startDate: slot.startDate,
      startTime: slot.startTime,
      endDate: slot.endDate,
      endTime: slot.endTime,
    });
  }
  function openTimelineItem(entry) {
    if (!canManage) return;
    if (entry.item.kind === 'single') {
      edit(entry.item.booking);
    } else {
      editOccurrence(entry.item.series, entry.item.occurrence);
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
    if (!canManage || !canModifyBooking(b, Math.floor(Date.now() / 1000))) return;
    notice = '';
    error = '';
    composerState = { key: ++composerSeq, kind: 'booking', booking: b };
    if (window.location.hash !== '#bookings/edit') {
      window.location.hash = '#bookings/edit';
    }
  }
  function editSeries(s, scope, occurrence = null) {
    if (!canManage) return;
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
      if (response.status === 409) {
        const reason = (await response.text()).trim();
        error = reason === 'booking_ended'
          ? ['Phạm vi đã chọn có buổi đã kết thúc; không thể hủy chuỗi.', 'The selected scope includes an ended occurrence; the series cannot be canceled.']
          : ['Chuỗi đã thay đổi hoặc đã bị hủy. Tải lại và thử lại.', 'Series changed or was already canceled. Reload and try again.'];
        return;
      }
      if (!response.ok) throw new Error();
      if (composerState?.kind === 'series' && composerState.series?.id === s.id) closeComposer();
      await load();
      notice = scope === 'all' ? ['Đã hủy toàn chuỗi.', 'Entire series canceled.'] : ['Đã hủy từ buổi đã chọn.', 'Series canceled from selected occurrence.'];
    } catch { error = ['Không thể hủy chuỗi; hãy tải lại.', 'Could not cancel series; reload and retry.']; }
    finally { busy = false; }
  }
  function editOccurrence(s, o) {
    if (!canManage || !canModifyBooking(o, Math.floor(Date.now() / 1000))) return;
    notice = '';
    error = '';
    composerState = { key: ++composerSeq, kind: 'occurrence', series: s, occurrence: o };
    if (window.location.hash !== '#bookings/edit') {
      window.location.hash = '#bookings/edit';
    }
  }
  async function cancelOccurrence(s, o) {
    if (!canManage) return;
    if (!await confirmDialog.ask(t('Hủy buổi này?', 'Cancel this occurrence?'))) return;
    if (!canModifyBooking(o, Math.floor(Date.now() / 1000))) {
      error = ['Buổi này đã kết thúc và không thể hủy.', 'This occurrence has ended and cannot be canceled.'];
      return;
    }
    busy = true; error = ''; notice = '';
    try {
      const response = await apiFetch(`/api/series/${s.id}/occurrences/${o.original_starts}/cancel`, {method:'POST', headers:{'X-CSRF-Token':csrf, 'If-Match':String(o.version)}});
      if (response.status === 409 && (await response.text()).trim() === 'booking_ended') {
        error = ['Buổi này đã kết thúc và không thể hủy.', 'This occurrence has ended and cannot be canceled.'];
        return;
      }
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
    if (!canManage) return;
    if (!await confirmDialog.ask(t('Hủy lịch này?', 'Cancel this booking?'))) return;
    if (!canModifyBooking(b, Math.floor(Date.now() / 1000))) {
      error = ['Lịch đã kết thúc và không thể hủy.', 'This booking has ended and cannot be canceled.'];
      return;
    }
    busy = true; error = ''; notice = '';
    try {
      const response = await apiFetch(`/api/bookings/${b.id}/cancel`, { method:'POST', headers:{'X-CSRF-Token':csrf, 'If-Match': String(b.version)} });
      if (response.status === 409 && (await response.text()).trim() === 'booking_ended') {
        error = ['Lịch đã kết thúc và không thể hủy.', 'This booking has ended and cannot be canceled.'];
        return;
      }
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
  function freeStatusLabel(avail) {
    if (!avail.freeUntil || !zone) return t('Trống cả ngày', 'Free all day');
    const localNext = localTime(avail.freeUntil, zone);
    if (localNext.slice(0, 10) === anchors.today) {
      return `${t('Trống đến', 'Free until')} ${localNext.slice(11, 16)}`;
    }
    return t('Trống hôm nay', 'Free today');
  }
  function formatUserLabel(display, username) {
    if (display && username) return `${display} (${username})`;
    return display || username;
  }
  function formatActor(entry) {
    return formatUserLabel(entry?.actor_display_name || '', entry?.actor_username || '');
  }
  function auditActionLabel(action) {
    switch (action) {
      case 'create': return t('Tạo mới', 'Created');
      case 'update': return t('Cập nhật', 'Updated');
      case 'cancel': return t('Hủy lịch', 'Canceled');
      case 'update_all': return t('Sửa toàn chuỗi', 'Updated series');
      case 'update_from': return t('Sửa từ buổi', 'Updated from occurrence');
      case 'split_old': return t('Tách chuỗi (phần cũ)', 'Split series (prior)');
      case 'split_new': return t('Tách chuỗi (phần mới)', 'Split series (new)');
      case 'cancel_all': return t('Hủy toàn chuỗi', 'Canceled series');
      case 'cancel_from': return t('Hủy từ buổi', 'Canceled from occurrence');
      case 'archive': return t('Lưu trữ buổi', 'Archived occurrence');
      case 'skip': return t('Bỏ qua buổi', 'Skipped occurrence');
      case 'override': return t('Đổi buổi', 'Overrode occurrence');
      default: return action;
    }
  }
  function auditFieldLabel(field) {
    switch (field) {
      case 'room': return t('Phòng', 'Room');
      case 'title': return t('Tiêu đề', 'Title');
      case 'organizer': return t('Người tổ chức', 'Organizer');
      case 'private': return t('Riêng tư', 'Private');
      case 'starts': return t('Bắt đầu', 'Start');
      case 'ends': return t('Kết thúc', 'End');
      case 'duration_seconds': return t('Thời lượng', 'Duration');
      case 'frequency': return t('Tần suất', 'Frequency');
      case 'interval': return t('Khoảng lặp', 'Interval');
      case 'weekdays': return t('Ngày trong tuần', 'Weekdays');
      case 'month_day': return t('Ngày trong tháng', 'Day of month');
      case 'nth': return t('Thứ tự', 'Position');
      case 'nth_weekday': return t('Thứ', 'Weekday');
      case 'until': return t('Đến ngày', 'Until');
      case 'count': return t('Số buổi', 'Occurrence count');
      default: return field;
    }
  }
  function weekdayName(day) {
    const names = [
      t('Chủ nhật', 'Sunday'),
      t('Thứ hai', 'Monday'),
      t('Thứ ba', 'Tuesday'),
      t('Thứ tư', 'Wednesday'),
      t('Thứ năm', 'Thursday'),
      t('Thứ sáu', 'Friday'),
      t('Thứ bảy', 'Saturday'),
    ];
    return names[day] ?? String(day);
  }
  function formatAuditValue(field, value) {
    if (field === 'private') return value ? t('Có', 'Yes') : t('Không', 'No');
    if (field === 'starts' || field === 'ends') {
      return typeof value === 'number' && zone ? localTime(value, zone) : String(value ?? '—');
    }
    if (field === 'duration_seconds') {
      return typeof value === 'number' ? formatDuration(Math.max(1, Math.round(value / 60)), language) : String(value ?? '—');
    }
    if (field === 'frequency') {
      if (value === 1) return t('Hàng ngày', 'Daily');
      if (value === 2) return t('Hàng tuần', 'Weekly');
      if (value === 3) return t('Hàng tháng', 'Monthly');
      return String(value ?? '—');
    }
    if (field === 'weekdays') {
      return Array.isArray(value) && value.length > 0 ? value.map(weekdayName).join(', ') : '—';
    }
    if (field === 'nth_weekday') return typeof value === 'number' ? weekdayName(value) : '—';
    if (field === 'until' || field === 'count') {
      return value === '' || value === 0 || value == null ? '—' : String(value);
    }
    return value === '' || value == null ? '—' : String(value);
  }
  function auditActionTone(action) {
    if (action === 'create') return 'ui-pill--accent';
    if (action.startsWith('cancel') || action === 'skip') return 'ui-pill--danger';
    return 'ui-pill--neutral';
  }
  async function loadAuditFeed() {
    auditLoading = true;
    auditError = '';
    try {
      const response = await apiFetch('/api/bookings/audit', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      auditEntries = await response.json();
      auditLoaded = true;
    } catch {
      auditError = ['Không thể tải nhật ký thao tác lịch.', 'Could not load booking audit log.'];
    } finally {
      auditLoading = false;
    }
  }
  async function openHistoryModal(kind, id, titleText) {
    const param = kind === 'single' ? `booking_id=${id}` : `series_id=${id}`;
    historyModal = {
      title: titleText || t('(Riêng tư)', '(Private)'),
      entries: [],
      loading: true,
      error: '',
    };
    try {
      const response = await apiFetch(`/api/bookings/audit?${param}`, { cache: 'no-store' });
      if (!response.ok) throw new Error();
      const entries = await response.json();
      if (historyModal) {
        historyModal = { ...historyModal, entries, loading: false };
      }
    } catch {
      if (historyModal) {
        historyModal = {
          ...historyModal,
          loading: false,
          error: ['Không thể tải lịch sử thao tác của lịch này.', 'Could not load history for this booking.'],
        };
      }
    }
  }
  function formatCreatedBy(record) {
    return formatUserLabel(record?.created_by_display_name || '', record?.created_by_username || '');
  }
  function formatLastActivity(record) {
    const action = record?.last_action || '';
    if (!action || action === 'create') return null;
    const actor = formatUserLabel(record?.last_actor_display_name || '', record?.last_actor_username || '');
    const timeText = record?.last_action_at && zone ? localTime(record.last_action_at, zone) : '';
    if (!actor && !timeText) return null;
    let label;
    if (action === 'cancel' || action === 'cancel_all' || action === 'cancel_from') {
      label = t('Hủy bởi', 'Canceled by');
    } else if (action === 'skip') {
      label = t('Bỏ qua bởi', 'Skipped by');
    } else {
      label = t('Sửa cuối', 'Last updated');
    }
    return {
      label,
      actor,
      timeText,
      isCancel: action.startsWith('cancel') || action === 'skip',
    };
  }
  function itemMatchesSearch(item, roomName) {
    const needle = searchQuery.trim().toLowerCase();
    if (!needle) return true;
    return `${item.title ?? ''}\n${item.organizer ?? ''}\n${item.created_by_display_name ?? ''}\n${item.created_by_username ?? ''}\n${item.last_actor_display_name ?? ''}\n${item.last_actor_username ?? ''}\n${roomName}`.toLowerCase().includes(needle);
  }
  function shiftDate(days) {
    if (!effectiveDate) return;
    const shifted = addMinutesLocal(effectiveDate, '00:00', days * 1440);
    if (shifted) selectedDate = shifted.date;
  }
  function goToday() {
    if (anchors.today) selectedDate = anchors.today;
  }
  function selectTab(tab) {
    activeTab = tab;
    if (tab !== 'series') focusedSeriesId = null;
    if (tab === 'audit' && !auditLoaded) void loadAuditFeed();
  }
  async function openSeriesForItem(seriesId) {
    activeTab = 'series';
    focusedSeriesId = seriesId;
    await tick();
    const target = document.getElementById(`series-card-${seriesId}`) || tabButtons.series;
    target?.focus();
  }
  function onTabKeydown(event) {
    const order = ['schedule', 'series', 'audit'];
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
      if (!canManage) {
        window.location.replace('#bookings');
      } else if (composerState?.kind !== 'create') {
        openCreateBooking(false);
      }
    } else if (h === '#bookings/edit') {
      if (!composerState || !canManage) window.location.replace('#bookings');
    } else if (composerState) {
      composerState = null;
    }
  }
  onMount(() => {
    load();
    syncFromHash();
    window.addEventListener('rooms-changed', load);
    window.addEventListener('hashchange', syncFromHash);
    let events, lastStreamError = 0;
    function connectEvents() {
      events?.close();
      events = new EventSource('/api/session/events');
      events.addEventListener('open', load);
      events.addEventListener('schedule', load);
      events.addEventListener('error', () => {
        if (Date.now() - lastStreamError < 60000) return;
        lastStreamError = Date.now();
        load();
      });
    }
    document.addEventListener('session-csrf', connectEvents);
    connectEvents();
    const loadTimer = setInterval(load, 60000);
    const updateClock = () => { nowSec = Math.floor(Date.now() / 1000); };
    const clockTimer = setInterval(updateClock, 15000);
    document.addEventListener('visibilitychange', updateClock);
    return () => {
      events.close();
      document.removeEventListener('session-csrf', connectEvents);
      clearInterval(loadTimer);
      clearInterval(clockTimer);
      document.removeEventListener('visibilitychange', updateClock);
      window.removeEventListener('rooms-changed', load);
      window.removeEventListener('hashchange', syncFromHash);
    };
  });
</script>

<section aria-labelledby="bookings-heading">
  <div class="section-head">
    <div>
      <p class="section-kicker">{t('ĐIỀU PHỐI LỊCH HỌP', 'SCHEDULING & CONFLICTS')}</p>
      <h2 id="bookings-heading">{t('Lịch phòng', 'Room bookings')}</h2>
    </div>
    <div class="section-actions">
      <span class="ui-pill ui-pill--neutral tz-pill">
        <Icon name="clock" />
        <span>{zone || t('đang tải', 'loading')}</span>
      </span>
      {#if seriesEnabled && canReadAlerts && !healthNeedsAttention && scanStatus}
        <button
          type="button"
          class="scan-pill-btn"
          aria-expanded={showScanDetails}
          onclick={() => showScanDetails = !showScanDetails}
        >
          <Icon name="check-circle" />
          <span>{t('Quét xung đột ổn định', 'Scan healthy')}</span>
          {#if alerts.length > 0}
            <span class="scan-pill-ack tw:inline-grid tw:place-items-center tw:min-w-[1.25rem] tw:px-[0.35rem] tw:rounded-[var(--radius-pill)] tw:bg-[var(--bg-surface)] tw:text-[var(--ink-secondary)] tw:text-[0.72rem]">{alerts.length}</span>
          {/if}
        </button>
      {/if}
      {#if canManage}
        <button type="button" disabled={busy} onclick={() => openCreateBooking(true)}>
          <Icon name="plus" />
          <span>{t('Tạo lịch', 'Create booking')}</span>
        </button>
      {/if}
    </div>
  </div>

  {#if error}<Banner kind="error" text={t(...error)} />{/if}
  {#if notice}<Banner kind="success" text={t(...notice)} />{/if}

  {#snippet alertsSection()}
    {#if alerts.length > 0}
      <p class="alert-note tw:mt-[0.75rem] tw:mb-[0.5rem] tw:text-[0.86rem]">{t('Xác nhận không giải quyết xung đột; hãy sửa hoặc hủy buổi liên quan.', 'Acknowledging does not resolve a conflict; edit or cancel an affected occurrence.')}</p>
      <ul class="alerts-list tw:grid tw:gap-[0.6rem]">
        {#each alerts as a (a.id)}
          {@const targetA = findAlertTarget(a.series_a, a.original_a)}
          {@const targetB = findAlertTarget(a.series_b, a.original_b)}
          <li class={`alert-card tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[0.75rem] tw:py-[0.85rem] tw:px-[1rem] tw:border tw:border-solid tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)] ${a.acknowledged ? 'is-ack tw:border-[var(--border-subtle)] tw:opacity-[0.85]' : 'tw:border-[var(--warning-border)]'}`}>
            <div class="alert-info tw:flex tw:flex-wrap tw:items-center tw:gap-[0.6rem]">
              <div class="alert-head-pills tw:flex tw:flex-wrap tw:items-center tw:gap-[0.45rem]">
                <span class="ui-pill" class:ui-pill--warning={!a.acknowledged} class:ui-pill--neutral={a.acknowledged}>
                  <Icon name="warning" />
                  <span>{a.acknowledged ? t('Đã xác nhận', 'Acknowledged') : t('Chưa xử lý', 'Unresolved')}</span>
                </span>
                {#if a.room_name}
                  <span class="room-badge">{a.room_name}</span>
                {/if}
              </div>
              <div class="alert-pair tw:flex tw:flex-wrap tw:items-center tw:gap-[0.45rem]">
                <div>
                  <strong>{a.private_a ? t('Lịch bận (Riêng tư)', 'Busy (Private)') : (a.title_a || `${t('Chuỗi', 'Series')} #${a.series_a}`)}</strong>
                  <span class="mono">({localTimeSeconds(a.starts_a || a.original_a, zone)} – {localTimeSeconds(a.ends_a || a.original_a, zone)})</span>
                </div>
                <span class="sep tw:mx-[0.35rem] tw:text-[var(--ink-muted)]">vs</span>
                <div>
                  <strong>{a.private_b ? t('Lịch bận (Riêng tư)', 'Busy (Private)') : (a.title_b || `${t('Chuỗi', 'Series')} #${a.series_b}`)}</strong>
                  <span class="mono">({localTimeSeconds(a.starts_b || a.original_b, zone)} – {localTimeSeconds(a.ends_b || a.original_b, zone)})</span>
                </div>
              </div>
            </div>
            {#if canManage || (!a.acknowledged && canAckAlerts)}
              <div class="card-actions tw:flex tw:flex-wrap tw:gap-[0.45rem]">
                {#if canManage && targetA}
                  <button class="secondary" type="button" disabled={busy || !canModifyBooking(targetA.o, nowSec)} onclick={() => editOccurrence(targetA.s, targetA.o)}>{t('Sửa buổi 1', 'Edit first')}</button>
                  <button class="danger" type="button" disabled={busy || !canModifyBooking(targetA.o, nowSec)} onclick={() => cancelOccurrence(targetA.s, targetA.o)}>{t('Hủy buổi 1', 'Cancel first')}</button>
                {/if}
                {#if canManage && targetB}
                  <button class="secondary" type="button" disabled={busy || !canModifyBooking(targetB.o, nowSec)} onclick={() => editOccurrence(targetB.s, targetB.o)}>{t('Sửa buổi 2', 'Edit second')}</button>
                  <button class="danger" type="button" disabled={busy || !canModifyBooking(targetB.o, nowSec)} onclick={() => cancelOccurrence(targetB.s, targetB.o)}>{t('Hủy buổi 2', 'Cancel second')}</button>
                {/if}
                {#if !a.acknowledged && canAckAlerts}
                  <button class="secondary" type="button" disabled={busy} onclick={() => acknowledge(a)}>{t('Xác nhận', 'Acknowledge')}</button>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  {/snippet}

  {#if seriesEnabled && canReadAlerts}
    {#if healthNeedsAttention}
      <div class="health-panel is-alert tw:mt-[1rem] tw:py-[1rem] tw:px-[1.15rem] tw:border tw:border-solid tw:border-[var(--warning-border)] tw:rounded-[var(--radius-md)] tw:bg-[var(--warning-soft)]">
        <div class="health-header tw:flex tw:items-center tw:justify-between tw:gap-[0.75rem]">
          <h3>{t('Cảnh báo xung đột', 'Conflict alerts')}</h3>
          {#if unresolvedAlerts.length > 0}
            <span class="ui-pill ui-pill--warning">{unresolvedAlerts.length} {t('cần xử lý', 'pending')}</span>
          {/if}
        </div>

        {#if !scanHealthy}
          <Banner kind="error" text={t('Kiểm tra xung đột đang lỗi hoặc quá hạn; không thể tin cảnh báo đã đầy đủ.', 'Conflict scan failed or is overdue; alerts may be incomplete.')} />
        {:else}
          <p class="ui-banner ui-banner--info tw:flex tw:items-start tw:gap-[0.65rem] tw:my-[0.75rem] tw:mx-0 tw:py-[0.85rem] tw:px-[1rem] tw:rounded-banner tw:border tw:border-solid tw:border-l-4 tw:text-[0.92rem] tw:leading-[1.45] tw:bg-banner-info-bg tw:border-banner-info-border tw:border-l-banner-info-accent tw:text-banner-info-ink">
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
            <summary class="tw:cursor-pointer tw:font-[650] tw:text-[0.9rem] tw:text-[var(--accent)] tw:py-[0.35rem] tw:px-0">{t('Trạng thái quét theo phòng', 'Per-room scan status')} ({scanStatus.rooms.length})</summary>
            <ul class="scan-rooms-grid tw:grid tw:grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] tw:gap-[0.65rem] tw:mt-[0.65rem]!" aria-label={t('Trạng thái quét theo phòng', 'Per-room scan status')}>
              {#each scanStatus?.rooms ?? [] as room (room.room_id)}
                <li class="scan-room-chip tw:py-[0.7rem] tw:px-[0.85rem] tw:rounded-[var(--radius-sm)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:bg-[var(--bg-surface)]">
                  <div class="scan-room-top tw:flex tw:items-center tw:justify-between tw:gap-[0.5rem] tw:mb-[0.25rem]">
                    <strong>{room.room}</strong>
                    {#if room.failed || room.stale}
                      <span class="ui-pill ui-pill--danger" role="alert">{room.failed ? t('Quét lỗi', 'Scan failed') : t('Quét quá hạn', 'Overdue')}</span>
                    {:else}
                      <span class="ui-pill ui-pill--success">{t('Quét xong', 'Scanned')}</span>
                    {/if}
                  </div>
                  {#if room.last_success}
                    <small class="tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:block tw:text-[var(--ink-muted)] tw:text-[0.76rem] tw:leading-[1.35]">{localTimeSeconds(room.last_success, zone)} [{localTimeSeconds(room.checked_from, zone)}, {localTimeSeconds(room.checked_through, zone)})</small>
                  {/if}
                </li>
              {/each}
            </ul>
          </details>
        {/if}

        {@render alertsSection()}
      </div>
    {:else if showScanDetails && scanStatus}
      <div class="health-compact tw:mt-[0.9rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:bg-[var(--bg-subtle)]">
        <div class="health-compact-head tw:flex tw:items-center tw:justify-between tw:gap-[0.75rem] tw:py-[0.65rem] tw:px-[0.95rem]">
          <strong>{t('Chi tiết quét', 'Scan details')}</strong>
          <button type="button" class="secondary scan-close-btn" onclick={() => showScanDetails = false}>{t('Đóng', 'Close')}</button>
        </div>
        <div class="health-compact-body tw:pt-0 tw:px-[0.95rem] tw:pb-[0.95rem] tw:border-0 tw:border-t tw:border-solid tw:border-[var(--border-subtle)]">
          <p class="ui-banner ui-banner--info tw:flex tw:items-start tw:gap-[0.65rem] tw:my-[0.75rem] tw:mx-0 tw:py-[0.85rem] tw:px-[1rem] tw:rounded-banner tw:border tw:border-solid tw:border-l-4 tw:text-[0.92rem] tw:leading-[1.45] tw:bg-banner-info-bg tw:border-banner-info-border tw:border-l-banner-info-accent tw:text-banner-info-ink">
            <Icon name="shield" />
            <span>
              <strong>{t('Lần quét gần nhất', 'Last scan')}:</strong> <span class="mono">{localTimeSeconds(scanStatus.last_success, zone)}</span> ·
              <strong>{t('Cửa sổ quét toàn hệ thống', 'System-wide scan window')}:</strong> <span class="mono">[{localTimeSeconds(scanStatus.checked_from, zone)}, {localTimeSeconds(scanStatus.checked_through, zone)})</span>.
              {t('Không chứng minh khoảng trước đó đã được quét; xung đột vẫn có thể tồn tại.', 'Earlier periods may not have been scanned; conflicts may still exist.')}
            </span>
          </p>
          {#if (scanStatus?.rooms ?? []).length > 0}
            <ul class="scan-rooms-grid tw:grid tw:grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] tw:gap-[0.65rem] tw:mt-[0.65rem]!" aria-label={t('Trạng thái quét theo phòng', 'Per-room scan status')}>
              {#each scanStatus?.rooms ?? [] as room (room.room_id)}
                <li class="scan-room-chip tw:py-[0.7rem] tw:px-[0.85rem] tw:rounded-[var(--radius-sm)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:bg-[var(--bg-surface)]">
                  <div class="scan-room-top tw:flex tw:items-center tw:justify-between tw:gap-[0.5rem] tw:mb-[0.25rem]">
                    <strong>{room.room}</strong>
                    <span class="ui-pill ui-pill--success">{t('Quét xong', 'Scanned')}</span>
                  </div>
                  {#if room.last_success}
                    <small class="tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:block tw:text-[var(--ink-muted)] tw:text-[0.76rem] tw:leading-[1.35]">{localTimeSeconds(room.last_success, zone)} [{localTimeSeconds(room.checked_from, zone)}, {localTimeSeconds(room.checked_through, zone)})</small>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
          {@render alertsSection()}
        </div>
      </div>
    {/if}
  {/if}

  {#if !loading && roomAvailability.length > 0}
    <div class="room-strip-wrap tw:mt-[1rem]" role="region" aria-label={t('Tình trạng phòng hiện tại', 'Live room availability')}>
      <ul class="room-strip tw:grid tw:grid-cols-[repeat(auto-fill,minmax(15.5rem,1fr))] tw:gap-[0.7rem]">
        {#each roomAvailability as avail (avail.room.id)}
          <li class={`room-strip-card tw:flex tw:flex-col tw:gap-[0.5rem] tw:py-[0.8rem] tw:px-[0.9rem] tw:border tw:border-solid tw:rounded-[var(--radius-md)] tw:transition-[border-color,box-shadow] tw:duration-[var(--duration-fast)] tw:ease-[var(--ease-out)] ${avail.status === 'free' ? 'is-free tw:border-[var(--success-border)] tw:bg-[color-mix(in_srgb,var(--success-soft)_55%,var(--bg-surface))]' : avail.status === 'busy' ? 'is-busy tw:border-[var(--danger-border)] tw:bg-[color-mix(in_srgb,var(--danger-soft)_45%,var(--bg-surface))]' : 'tw:border-[var(--border-subtle)] tw:bg-[var(--bg-subtle)]'}`}>
            <div class="room-strip-top tw:flex tw:items-start tw:justify-between tw:gap-[0.5rem]">
              <strong class="room-strip-name tw:min-w-0 tw:text-[0.98rem] tw:text-[var(--ink-primary)]">{avail.room.name}</strong>
              {#if avail.status === 'free'}
                <span class="ui-pill ui-pill--success tw:shrink-0">
                  <Icon name="check-circle" />
                  <span>{t('Trống', 'Available')}</span>
                </span>
              {:else}
                <span class="ui-pill ui-pill--danger tw:shrink-0">
                  <span class="live-dot live-dot--busy" aria-hidden="true"></span>
                  <span>{t('Đang họp', 'In meeting')}</span>
                </span>
              {/if}
            </div>

            <div class="room-strip-info tw:grid tw:gap-[0.12rem] tw:min-h-[2.2rem] tw:content-start">
              {#if avail.status === 'busy' && avail.current}
                <span class="room-strip-meeting tw:text-[0.84rem] tw:font-[600] tw:text-[var(--ink-primary)] tw:overflow-hidden tw:text-ellipsis tw:whitespace-nowrap">{avail.current.title}</span>
                <span class="room-strip-time tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:text-[0.78rem] tw:text-[var(--ink-muted)]">
                  {t('Đến', 'Until')} {zone ? localTime(avail.current.ends, zone).slice(11, 16) : ''} · {t('Còn', 'Remaining')} {remainingLabel(avail.current)}
                </span>
              {:else}
                <span class="room-strip-time tw:text-[0.78rem] tw:text-[var(--ink-muted)]">{freeStatusLabel(avail)}</span>
              {/if}
            </div>

            {#if canManage}
              <button
                type="button"
                class={avail.status === 'free' ? 'room-quick-btn' : 'secondary room-quick-btn'}
                disabled={busy}
                aria-label={`${avail.status === 'free' ? t('Đặt ngay', 'Book now') : t('Đặt tiếp', 'Book next')} ${avail.room.name}${avail.quickRange ? ` ${avail.quickRange.startTime}–${avail.quickRange.endTime}` : ''}`}
                onclick={() => openQuickCreate(avail.room.id, avail.quickRange)}
              >
                <Icon name="plus" />
                <span>{avail.status === 'free' ? t('Đặt ngay', 'Book now') : t('Đặt tiếp', 'Book next')}</span>
                {#if avail.quickRange}
                  <span class="mono">{avail.quickRange.startTime}–{avail.quickRange.endTime}</span>
                {/if}
              </button>
            {/if}
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#snippet activityMeta(activity)}
    <div class={`card-meta-activity tw:flex tw:flex-wrap tw:items-baseline tw:gap-y-[0.15rem] tw:gap-x-[0.35rem] tw:text-[0.8rem] ${activity.isCancel ? 'is-cancel tw:text-[var(--danger-ink)]' : 'tw:text-[var(--ink-muted)]'}`}>
      <span>{activity.label}:</span>
      {#if activity.actor}
        <strong class={`tw:font-[600] ${activity.isCancel ? 'tw:text-[inherit]' : 'tw:text-[var(--ink-secondary)]'}`}>{activity.actor}</strong>
      {/if}
      {#if activity.actor && activity.timeText}
        <span aria-hidden="true">·</span>
      {/if}
      {#if activity.timeText}
        <span class="mono">{activity.timeText}</span>
      {/if}
    </div>
  {/snippet}

  {#snippet scheduleCard(item)}
    {@const timeInfo = formatItemTime(item)}
    {@const lastActivity = formatLastActivity(item)}
    {@const isItemEditing = item.kind === 'single'
      ? (composerState?.kind === 'booking' && composerState.booking?.id === item.id)
      : (composerState?.kind === 'occurrence' && composerState.series?.id === item.seriesId && composerState.occurrence?.original_starts === item.originalStarts)}
    <li
      class="ui-card booking-card tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[0.85rem]"
      class:is-live={item.status === 'live'}
      class:is-past={item.status === 'past'}
      class:is-canceled={item.canceled || item.skipped}
      class:is-editing={isItemEditing}
    >
      <div class="card-time-col tw:flex-[0_0_9.5rem] tw:[@media(max-width:720px)]:flex-[1_1_100%] tw:grid tw:gap-[0.2rem] tw:content-start tw:pr-[0.75rem] tw:[@media(max-width:720px)]:pr-0 tw:[@media(max-width:720px)]:pb-[0.5rem] tw:border-0 tw:border-r tw:border-solid tw:border-[var(--border-subtle)] tw:[@media(max-width:720px)]:border-r-0 tw:[@media(max-width:720px)]:border-b">
        <div class="card-time-range tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:text-[0.92rem] tw:font-bold tw:text-[var(--ink-primary)]">{timeInfo.range}</div>
        <div class="card-time-meta tw:text-[0.78rem] tw:text-[var(--ink-muted)]">
          <span>{durationLabel(item)}</span>
          {#if item.status === 'live'}
            <span class="live-remaining tw:text-[var(--success-ink)] tw:font-[650]">· {t('Còn', 'Remaining')} {remainingLabel(item)}</span>
          {/if}
        </div>
      </div>

      <div class="card-body tw:min-w-0 tw:flex-[1_1_16rem] tw:grid tw:gap-[0.3rem]">
        <div class="card-badges tw:flex tw:flex-wrap tw:items-center tw:gap-[0.4rem]">
          {#if item.status === 'live'}
            <span class="ui-pill ui-pill--live">
              <span class="live-dot" aria-hidden="true"></span>
              <span>{t('Đang diễn ra', 'Happening now')}</span>
            </span>
          {/if}
          <span class="room-badge">{roomNamesById.get(item.room_id) ?? `${t('Phòng', 'Room')} #${item.room_id}`}</span>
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

        <strong class="card-title tw:text-[1.04rem] tw:text-[var(--ink-primary)] tw:whitespace-pre-line tw:[overflow-wrap:anywhere]">{item.title}</strong>

        <div class="card-meta tw:flex tw:flex-wrap tw:gap-y-[0.15rem] tw:gap-x-[0.75rem] tw:text-[0.85rem] tw:text-[var(--ink-muted)]">
          <span>{t('Người tổ chức', 'Organizer')}: <strong class="tw:text-[var(--ink-secondary)] tw:font-[600]">{item.organizer}</strong></span>
          {#if formatCreatedBy(item)}
            <span>{t('Người đặt', 'Booked by')}: <strong class="tw:text-[var(--ink-secondary)] tw:font-[600]">{formatCreatedBy(item)}</strong></span>
          {/if}
        </div>
        {#if lastActivity}
          {@render activityMeta(lastActivity)}
        {/if}
      </div>

      <div class="card-actions tw:flex tw:flex-wrap tw:gap-[0.45rem]">
        {#if canManage && !item.canceled && !item.skipped}
          {#if item.kind === 'single'}
            <button class="secondary" type="button" disabled={busy || !canModifyBooking(item, nowSec)} aria-label={`${t('Sửa lịch', 'Edit booking')} ${item.title}`} onclick={() => edit(item.booking)}>{t('Sửa', 'Edit')}</button>
            <button class="danger" type="button" disabled={busy || !canModifyBooking(item, nowSec)} aria-label={`${t('Hủy lịch', 'Cancel booking')} ${item.title}`} onclick={() => cancel(item.booking)}>{t('Hủy lịch', 'Cancel booking')}</button>
          {:else}
            <button class="secondary" type="button" disabled={busy || !canModifyBooking(item.occurrence, nowSec)} onclick={() => editOccurrence(item.series, item.occurrence)}>{t('Sửa buổi', 'Edit occurrence')}</button>
            <button class="danger" type="button" disabled={busy || !canModifyBooking(item.occurrence, nowSec)} onclick={() => cancelOccurrence(item.series, item.occurrence)}>{t('Hủy buổi', 'Cancel occurrence')}</button>
            <button class="secondary" type="button" disabled={busy} onclick={() => editSeries(item.series, 'from', item.occurrence)}>{t('Sửa từ buổi này', 'Edit from here')}</button>
            <button class="danger" type="button" disabled={busy} onclick={() => cancelSeries(item.series, 'from', item.originalStarts)}>{t('Hủy từ buổi này', 'Cancel from here')}</button>
          {/if}
        {/if}
        <button class="secondary" type="button" onclick={() => openHistoryModal(item.kind, item.kind === 'single' ? item.id : item.seriesId, item.title)}>{t('Lịch sử', 'History')}</button>
      </div>
    </li>
  {/snippet}

  <div class="subtabs-bar tw:flex tw:flex-wrap tw:gap-[0.5rem] tw:mt-[1.1rem] tw:pb-[0.7rem] tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-subtle)]" role="tablist" aria-label={t('Chế độ xem lịch phòng', 'Room schedule views')}>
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
    <button
      bind:this={tabButtons.audit}
      id="tab-audit"
      type="button"
      role="tab"
      class="subtab-btn"
      aria-selected={activeTab === 'audit'}
      aria-controls="panel-audit"
      tabindex={activeTab === 'audit' ? 0 : -1}
      onclick={() => selectTab('audit')}
      onkeydown={onTabKeydown}
    >
      <Icon name="clock" />
      <span>{t('Nhật ký', 'History')}</span>
    </button>
  </div>

  {#snippet auditChangesList(changes)}
    {#if changes?.length > 0}
      <ul class="audit-changes tw:grid tw:gap-[0.2rem] tw:list-none tw:py-[0.4rem]! tw:px-[0.6rem]! tw:mt-[0.25rem]! tw:mb-0! tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-subtle)] tw:text-[0.82rem]">
        {#each changes as change, i (`${change.field}:${i}`)}
          <li class="audit-change-item tw:flex tw:flex-wrap tw:items-baseline tw:gap-[0.35rem]">
            <span class="audit-change-field tw:font-[600] tw:text-[var(--ink-secondary)]">{auditFieldLabel(change.field)}:</span>
            <span class="audit-change-old tw:text-[var(--ink-muted)] tw:line-through">{formatAuditValue(change.field, change.old)}</span>
            <span class="audit-change-arrow tw:text-[var(--ink-muted)]" aria-hidden="true">→</span>
            <span class="audit-change-new tw:text-[var(--ink-primary)] tw:font-[600]">{formatAuditValue(change.field, change.new)}</span>
          </li>
        {/each}
      </ul>
    {/if}
  {/snippet}

  {#snippet archivedState(snapshot)}
    {#if snapshot}
      <details>
        <summary>{t('Trạng thái khi lưu trữ', 'State when archived')}</summary>
        <p>{snapshot.room_name} · {snapshot.title} · {snapshot.organizer}</p>
        <p class="mono">{zone ? localTime(snapshot.starts, zone) : snapshot.starts} — {zone ? localTime(snapshot.ends, zone) : snapshot.ends}</p>
        <p>{snapshot.skipped ? t('Bỏ qua buổi', 'Skipped occurrence') : t('Đã hủy', 'Canceled')}</p>
      </details>
    {/if}
  {/snippet}

  <div class="ui-view-body bookings-main tw:grid tw:gap-[1.25rem] tw:min-w-0">
    <div id="panel-schedule" class="tw:min-w-0" role="tabpanel" aria-labelledby="tab-schedule" hidden={activeTab !== 'schedule'}>
      <div class="schedule-toolbar tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[0.75rem] tw:mb-[0.85rem]">
        <div class="toolbar-left tw:flex tw:flex-wrap tw:items-center tw:gap-[0.65rem]">
          <div class="scope-pills tw:flex tw:flex-wrap tw:gap-[0.35rem] tw:p-[0.25rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:bg-[var(--bg-subtle)]" role="group" aria-label={t('Kiểu hiển thị', 'Display mode')}>
            {#if canReadRooms}
              <button
                type="button"
                class="scope-pill"
                class:is-active={scheduleMode === 'timeline'}
                aria-pressed={scheduleMode === 'timeline'}
                onclick={() => scheduleMode = 'timeline'}
              >
                <span>{t('Timeline', 'Timeline')}</span>
              </button>
            {/if}
            <button
              type="button"
              class="scope-pill"
              class:is-active={scheduleMode === 'list'}
              aria-pressed={scheduleMode === 'list'}
              onclick={() => scheduleMode = 'list'}
            >
              <span>{t('Danh sách', 'List')}</span>
            </button>
          </div>

          {#if scheduleMode === 'timeline'}
            <div class="date-nav tw:flex tw:flex-wrap tw:items-center tw:gap-[0.35rem]" role="group" aria-label={t('Điều hướng ngày', 'Date navigation')}>
              <button type="button" class="secondary date-nav-icon" aria-label={t('Ngày trước', 'Previous day')} onclick={() => shiftDate(-1)}>
                <Icon name="chevron-left" />
              </button>
              <button type="button" class="secondary date-today-btn" disabled={!anchors.today || effectiveDate === anchors.today} onclick={goToday}>
                {t('Hôm nay', 'Today')}
              </button>
              <label class="sr-only" for="timeline-date-picker">{t('Chọn ngày xem timeline', 'Select timeline date')}</label>
              <input id="timeline-date-picker" class="date-picker-input" type="date" bind:value={selectedDate} />
              <button type="button" class="secondary date-nav-icon" aria-label={t('Ngày sau', 'Next day')} onclick={() => shiftDate(1)}>
                <Icon name="chevron-right" />
              </button>
              {#if timelineHeading.label}
                <span class="date-nav-label tw:text-[0.84rem] tw:font-[600] tw:text-[var(--ink-secondary)] tw:pl-[0.25rem]">{timelineHeading.label}{#if timelineHeading.date} · {timelineHeading.date}{/if}</span>
              {/if}
            </div>
          {:else}
            <div class="scope-pills tw:flex tw:flex-wrap tw:gap-[0.35rem] tw:p-[0.25rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:bg-[var(--bg-subtle)]" role="group" aria-label={t('Lọc theo trạng thái thời gian', 'Filter by time status')}>
              <button
                type="button"
                class="scope-pill"
                class:is-active={timeScope === 'current'}
                aria-pressed={timeScope === 'current'}
                onclick={() => timeScope = 'current'}
              >
                <span>{t('Đang & sắp tới', 'Live & upcoming')}</span>
                <span class="scope-count tw:inline-flex tw:items-center tw:justify-center tw:min-w-[1.4rem] tw:py-[0.05rem] tw:px-[0.4rem] tw:rounded-[var(--radius-pill)] tw:text-[0.75rem] tw:font-bold tw:tabular-nums">{partitioned.live.length + partitioned.upcoming.length}</span>
              </button>
              <button
                type="button"
                class="scope-pill"
                class:is-active={timeScope === 'past'}
                aria-pressed={timeScope === 'past'}
                onclick={() => timeScope = 'past'}
              >
                <span>{t('Đã trôi qua', 'Past')}</span>
                <span class="scope-count tw:inline-flex tw:items-center tw:justify-center tw:min-w-[1.4rem] tw:py-[0.05rem] tw:px-[0.4rem] tw:rounded-[var(--radius-pill)] tw:text-[0.75rem] tw:font-bold tw:tabular-nums">{partitioned.past.length}</span>
              </button>
              <button
                type="button"
                class="scope-pill"
                class:is-active={timeScope === 'inactive'}
                aria-pressed={timeScope === 'inactive'}
                onclick={() => timeScope = 'inactive'}
              >
                <span>{t('Đã hủy / Bỏ qua', 'Canceled / Skipped')}</span>
                <span class="scope-count tw:inline-flex tw:items-center tw:justify-center tw:min-w-[1.4rem] tw:py-[0.05rem] tw:px-[0.4rem] tw:rounded-[var(--radius-pill)] tw:text-[0.75rem] tw:font-bold tw:tabular-nums">{partitioned.inactive.length}</span>
              </button>
            </div>
          {/if}
        </div>

        <div class="schedule-filters tw:flex tw:flex-wrap tw:items-center tw:justify-end tw:[@media(max-width:720px)]:justify-start tw:gap-[0.5rem] tw:flex-[1_1_18rem] tw:min-w-0 tw:max-w-full">
          <label class="sr-only" for="schedule-room-filter">{t('Lọc theo phòng', 'Filter by room')}</label>
          <select id="schedule-room-filter" class="tw:min-w-0 tw:max-w-full" bind:value={filterRoomId} aria-label={t('Lọc theo phòng', 'Filter by room')}>
            <option value="">{t('Tất cả phòng', 'All rooms')}</option>
            {#each rooms as room (room.id)}
              <option value={String(room.id)}>{room.name}{room.active ? '' : ` (${t('Ngừng dùng', 'Inactive')})`}</option>
            {/each}
          </select>

          <div class="search-wrap tw:min-w-0 tw:flex-[1_1_11rem] tw:max-w-[16rem] tw:[@media(max-width:720px)]:max-w-none tw:[@media(max-width:720px)]:flex-[1_1_10rem]">
            <label class="sr-only" for="schedule-search">{t('Tìm kiếm lịch họp', 'Search schedule')}</label>
            <input
              id="schedule-search"
              class="tw:min-w-0 tw:max-w-full"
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
      {:else if scheduleMode === 'timeline'}
        {#if loadFailed && timeline.rows.length === 0}
          <div class="ui-empty">
            <strong>{t('Không thể tải lịch hoặc trạng thái kiểm tra.', 'Could not load bookings or scan status.')}</strong>
            <div class="empty-actions tw:mt-[0.85rem]">
              <button type="button" class="secondary" onclick={load}>{t('Thử lại', 'Retry')}</button>
            </div>
          </div>
        {:else if timeline.rows.length === 0}
          <div class="ui-empty">
            <strong>{t('Chưa có phòng nào đang hoạt động.', 'No active rooms yet.')}</strong>
            {#if canReadRooms}<p><a href="#rooms">{t('Quản lý phòng', 'Manage rooms')}</a></p>{/if}
          </div>
        {:else}
          {#if canManage}
            <p class="tl-hint tw:mt-0 tw:mb-[0.5rem] tw:text-[0.8rem]">{t('Bấm vào ô trống để đặt nhanh · Bấm vào lịch để xem hoặc sửa', 'Click an open slot to book · Click a booking to view or edit')}</p>
          {/if}
          <div class="tl-scroll tw:overflow-x-auto tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-md)] tw:bg-[var(--bg-surface)]" role="region" aria-label={t('Lịch theo phòng và giờ', 'Room and hour schedule')}>
            <div class="tl-grid tw:min-w-[calc(9.5rem+var(--tl-hours,13)*4.25rem)]" style={`--tl-hours: ${timeline.hours.length}`}>
              <div class="tl-header tw:flex tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-strong)] tw:bg-[var(--bg-subtle)]">
                <div class="tl-room-col tl-corner tw:sticky tw:left-0 tw:z-[4] tw:flex-[0_0_9.5rem] tw:w-[9.5rem] tw:py-[0.55rem] tw:px-[0.75rem] tw:[@media(max-width:720px)]:flex-[0_0_7rem] tw:[@media(max-width:720px)]:w-[7rem] tw:[@media(max-width:720px)]:py-[0.45rem] tw:[@media(max-width:720px)]:px-[0.5rem] tw:border-0 tw:border-r tw:border-solid tw:border-[var(--border-strong)] tw:bg-[var(--bg-subtle)] tw:text-[0.78rem] tw:font-bold tw:uppercase tw:tracking-[0.06em] tw:text-[var(--ink-muted)]">{t('Phòng', 'Room')}</div>
                <div class="tl-track tl-hours-track tw:relative tw:flex-[1_1_auto] tw:min-w-0 tw:flex">
                  {#each timeline.hours as h (h.hour)}
                    <div class="tl-hour-label tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:flex-[1_1_0%] tw:py-[0.45rem] tw:px-[0.35rem] tw:border-0 tw:border-l tw:border-solid tw:border-[var(--border-subtle)] tw:first:border-l-0 tw:text-[0.76rem] tw:font-[650] tw:text-[var(--ink-muted)]">{h.label}</div>
                  {/each}
                </div>
              </div>

              <div class="tl-body">
                {#each timeline.rows as row (row.room.id)}
                  {@const rowHeightRem = Math.max(3.6, row.laneCount * 2.55)}
                  <div class="tl-row tw:flex tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-subtle)] tw:last:border-b-0" style={`min-height: ${rowHeightRem}rem`}>
                    <div class="tl-room-col tl-room-cell tw:sticky tw:left-0 tw:z-[4] tw:flex-[0_0_9.5rem] tw:w-[9.5rem] tw:py-[0.55rem] tw:px-[0.75rem] tw:[@media(max-width:720px)]:flex-[0_0_7rem] tw:[@media(max-width:720px)]:w-[7rem] tw:[@media(max-width:720px)]:py-[0.45rem] tw:[@media(max-width:720px)]:px-[0.5rem] tw:border-0 tw:border-r tw:border-solid tw:border-[var(--border-strong)] tw:grid tw:content-center tw:gap-[0.1rem] tw:bg-[var(--bg-surface)]">
                      <strong class="tw:min-w-0 tw:text-[0.88rem] tw:text-[var(--ink-primary)]">{row.room.name}</strong>
                      {#if !row.room.active}
                        <small class="tw:text-[0.72rem] tw:text-[var(--ink-muted)]">{t('Ngừng dùng', 'Inactive')}</small>
                      {/if}
                    </div>
                    <div class="tl-track tl-row-track tw:relative tw:flex-[1_1_auto] tw:min-w-0 tw:flex">
                      <div class="tl-slots tw:grid tw:w-full tw:h-full" style={`grid-template-columns: repeat(${timeline.slots.length}, minmax(0, 1fr))`}>
                        {#each timeline.slots as slot, idx (slot.startMin)}
                          <button
                            type="button"
                            class="tl-slot-btn"
                            class:is-hour-start={idx % 2 === 0}
                            disabled={busy || !canManage || !row.room.active}
                            aria-label={`${t('Đặt phòng', 'Book room')} ${row.room.name}: ${slot.startTime}–${slot.endTime} (${effectiveDate})`}
                            title={`${row.room.name} · ${slot.startTime}–${slot.endTime}`}
                            onclick={() => canManage && openSlotBooking(row.room.id, slot)}
                          ></button>
                        {/each}
                      </div>

                      {#if timelineNowPct !== null}
                        <div class="tl-now-line tw:absolute tw:top-0 tw:bottom-0 tw:w-[2px] tw:bg-[var(--danger)] tw:z-[3] tw:pointer-events-none" style={`left: ${timelineNowPct}%`} aria-hidden="true">
                          <span class="tl-now-dot tw:absolute tw:top-[-3px] tw:left-[-3px] tw:w-[8px] tw:h-[8px] tw:rounded-full tw:bg-[var(--danger)]"></span>
                        </div>
                      {/if}

                      {#each row.items as entry (entry.item.key)}
                        {@const leftPct = ((entry.startMin - timeline.displayStartMin) / timeline.totalMinutes) * 100}
                        {@const widthPct = ((entry.endMin - entry.startMin) / timeline.totalMinutes) * 100}
                        {@const topPct = (entry.lane / entry.laneCount) * 100}
                        {@const heightPct = 100 / entry.laneCount}
                        {@const itemStatus = classifyBookingStatus(entry.item, nowSec)}
                        {@const matches = itemMatchesSearch(entry.item, row.room.name)}
                        {@const isEditingItem = entry.item.kind === 'single'
                          ? (composerState?.kind === 'booking' && composerState.booking?.id === entry.item.id)
                          : (composerState?.kind === 'occurrence' && composerState.series?.id === entry.item.seriesId && composerState.occurrence?.original_starts === entry.item.originalStarts)}
                        {@const startText = zone ? localTime(entry.item.starts, zone).slice(11, 16) : ''}
                        {@const endText = zone ? localTime(entry.item.ends, zone).slice(11, 16) : ''}
                        <button
                          type="button"
                          class="tl-event"
                          class:is-live={itemStatus === 'live'}
                          class:is-past={itemStatus === 'past'}
                          class:is-conflicting={entry.item.conflicting}
                          class:is-editing={isEditingItem}
                          class:is-dimmed={!matches}
                          style={`left: ${leftPct}%; width: ${widthPct}%; top: calc(${topPct}% + 3px); height: calc(${heightPct}% - 6px);`}
                          aria-label={`${entry.item.title}, ${row.room.name}, ${startText}–${endText}${entry.item.private ? `, ${t('Riêng tư', 'Private')}` : ''}`}
                          title={`${entry.item.title} (${startText}–${endText}) · ${entry.item.organizer}`}
                          onclick={() => openTimelineItem(entry)}
                        >
                          <span class="tl-event-top tw:flex tw:items-center tw:gap-[0.25rem] tw:max-w-full">
                            <span class="tl-event-title tw:text-[0.78rem] tw:font-bold tw:overflow-hidden tw:text-ellipsis tw:whitespace-nowrap">{entry.item.title}</span>
                            {#if entry.item.private}<Icon name="lock" />{/if}
                            {#if entry.item.conflicting}<Icon name="warning" />{/if}
                          </span>
                          <span class="tl-event-meta tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:text-[0.7rem] tw:opacity-[0.85] tw:overflow-hidden tw:text-ellipsis tw:whitespace-nowrap tw:max-w-full">{startText}–{endText}</span>
                        </button>
                      {/each}
                    </div>
                  </div>
                {/each}
              </div>
            </div>
          </div>
        {/if}
      {:else if timeScope === 'current'}
        {#if loadFailed && allScheduleItems.length === 0}
          <div class="ui-empty">
            <strong>{t('Không thể tải lịch hoặc trạng thái kiểm tra.', 'Could not load bookings or scan status.')}</strong>
            <div class="empty-actions tw:mt-[0.85rem]">
              <button type="button" class="secondary" onclick={load}>{t('Thử lại', 'Retry')}</button>
            </div>
          </div>
        {:else if liveBlockItems.length === 0 && partitioned.upcoming.length === 0}
          <div class="ui-empty">
            {#if hasFilters}
              <strong>{t('Không có lịch phù hợp.', 'No matching bookings.')}</strong>
              <p>{t('Không có lịch đang diễn ra hoặc sắp tới khớp bộ lọc hiện tại.', 'No live or upcoming bookings match the current filter.')}</p>
              <div class="empty-actions tw:mt-[0.85rem]">
                <button type="button" class="secondary" onclick={clearFilters}>{t('Xóa bộ lọc', 'Clear filters')}</button>
              </div>
            {:else if allScheduleItems.length === 0}
              <strong>{t('Chưa có lịch.', 'No bookings yet.')}</strong>
              {#if canManage}<p>{t('Bấm "Tạo lịch" để tạo cuộc họp mới.', 'Click "Create booking" to add a new meeting.')}</p>{/if}
            {:else}
              <strong>{t('Hiện không có lịch nào đang diễn ra hoặc sắp tới.', 'No live or upcoming bookings right now.')}</strong>
              <p>{t('Bạn có thể xem lại các cuộc họp cũ ở mục "Đã trôi qua" hoặc tạo lịch mới.', 'Check "Past" for previous meetings or create a new booking.')}</p>
            {/if}
          </div>
        {:else}
          <div class="schedule-sections tw:grid tw:gap-[1.5rem]">
            {#if liveBlockItems.length > 0}
              <div class={`timeline-block timeline-block--live tw:py-[1rem] tw:px-[1.1rem] tw:border tw:border-solid tw:rounded-[var(--radius-md)] ${partitioned.live.length === 0 ? 'is-only-canceled tw:border-[var(--border-strong)] tw:bg-[var(--bg-surface)]' : 'tw:border-[var(--success-border)] tw:bg-[var(--success-soft)]'}`} role="region" aria-labelledby="live-heading">
                <div class="block-header tw:flex tw:items-center tw:gap-[0.55rem] tw:mb-[0.75rem]">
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
                <div class="block-header tw:flex tw:items-center tw:gap-[0.55rem] tw:mb-[0.75rem]">
                  <h3 id="upcoming-heading">{t('Sắp diễn ra', 'Upcoming')}</h3>
                  <span class="ui-pill ui-pill--neutral">{partitioned.upcoming.length}</span>
                </div>
                <div class="date-groups tw:grid tw:gap-[1.2rem]">
                  {#each upcomingGroups as group (group.date)}
                    {@const heading = formatDateHeading(group.date, anchors, language)}
                    <div class="date-group tw:grid tw:gap-[0.55rem]">
                      <div class="date-group-header tw:flex tw:flex-wrap tw:items-center tw:gap-[0.5rem] tw:pb-[0.35rem] tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-subtle)] tw:text-[var(--ink-primary)] tw:text-[0.94rem]">
                        <strong>{heading.label}</strong>
                        {#if heading.date}
                          <span class="date-group-sub tw:text-[var(--ink-muted)] tw:text-[0.84rem] tw:font-[500]">{heading.date}</span>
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
              <div class="empty-actions tw:mt-[0.85rem]">
                <button type="button" class="secondary" onclick={clearFilters}>{t('Xóa bộ lọc', 'Clear filters')}</button>
              </div>
            {/if}
          </div>
        {:else}
          <div class="date-groups tw:grid tw:gap-[1.2rem]">
            {#each pastGroups as group (group.date)}
              {@const heading = formatDateHeading(group.date, anchors, language)}
              <div class="date-group tw:grid tw:gap-[0.55rem]">
                <div class="date-group-header tw:flex tw:flex-wrap tw:items-center tw:gap-[0.5rem] tw:pb-[0.35rem] tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-subtle)] tw:text-[var(--ink-primary)] tw:text-[0.94rem]">
                  <strong>{heading.label}</strong>
                  {#if heading.date}
                    <span class="date-group-sub tw:text-[var(--ink-muted)] tw:text-[0.84rem] tw:font-[500]">{heading.date}</span>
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
              <div class="empty-actions tw:mt-[0.85rem]">
                <button type="button" class="secondary" onclick={clearFilters}>{t('Xóa bộ lọc', 'Clear filters')}</button>
              </div>
            {/if}
          </div>
        {:else}
          <div class="date-groups tw:grid tw:gap-[1.2rem]">
            {#each inactiveGroups as group (group.date)}
              {@const heading = formatDateHeading(group.date, anchors, language)}
              <div class="date-group tw:grid tw:gap-[0.55rem]">
                <div class="date-group-header tw:flex tw:flex-wrap tw:items-center tw:gap-[0.5rem] tw:pb-[0.35rem] tw:border-0 tw:border-b tw:border-solid tw:border-[var(--border-subtle)] tw:text-[var(--ink-primary)] tw:text-[0.94rem]">
                  <strong>{heading.label}</strong>
                  {#if heading.date}
                    <span class="date-group-sub tw:text-[var(--ink-muted)] tw:text-[0.84rem] tw:font-[500]">{heading.date}</span>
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
      <div id="panel-series" class="tw:min-w-0" role="tabpanel" aria-labelledby="tab-series" hidden={activeTab !== 'series'}>
        <div class="block-header tw:flex tw:items-center tw:gap-[0.55rem] tw:mb-[0.75rem]">
          <h3>{t('Quản lý chuỗi lịch lặp', 'Manage recurring series')}</h3>
          <span class="ui-pill ui-pill--neutral">{series.length}</span>
        </div>
        <p class="policy-note tw:mt-0 tw:mb-[0.85rem] tw:py-[0.75rem] tw:px-[0.95rem] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-subtle)] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:text-[0.84rem] tw:leading-[1.45]">
          {t('Lịch đơn được kiểm tra toàn bộ; xung đột giữa các chuỗi chỉ được kiểm tra trong 12 tháng. Xung đột ngoài cửa sổ có thể được lưu và chưa được cảnh báo cho đến khi vào cửa sổ quét. Cảnh báo không được bảo đảm nếu worker lỗi hoặc quá hạn; hãy kiểm tra thủ công lịch xa. Có thể sửa hoặc hủy từng buổi, từ buổi này trở đi hoặc toàn chuỗi; thay đổi làm mất giờ gốc của ngoại lệ sẽ bị từ chối.', 'Single bookings are checked throughout; conflicts between series are checked only within 12 months. Conflicts outside this window can be saved and are not alerted until they enter the scan window. Alerts are not guaranteed if the worker fails or is overdue; manually check distant schedules. Individual occurrences, this-and-following, or entire series can be edited or canceled; changes that would drop an exception’s original start are rejected.')}
        </p>
        {#if loading}
          <p class="ui-loading" role="status">
            <span class="ui-spinner" aria-hidden="true"></span>
            <span>{t('Đang tải chuỗi lịch…', 'Loading series…')}</span>
          </p>
        {:else if loadFailed && sortedSeries.length === 0}
          <div class="ui-empty">
            <strong>{t('Không thể tải lịch hoặc trạng thái kiểm tra.', 'Could not load bookings or scan status.')}</strong>
            <div class="empty-actions tw:mt-[0.85rem]">
              <button type="button" class="secondary" onclick={load}>{t('Thử lại', 'Retry')}</button>
            </div>
          </div>
        {:else if sortedSeries.length === 0}
          <div class="ui-empty">
            <strong>{t('Chưa có chuỗi lịch lặp nào.', 'No recurring series yet.')}</strong>
            {#if canManage}<p>{t('Bấm "Tạo lịch" và bật tùy chọn lặp lại để thiết lập lịch họp định kỳ.', 'Click "Create booking" and choose a repeat pattern to set up a recurring meeting.')}</p>{/if}
          </div>
        {:else}
          <ul class="ui-card-list">
            {#each sortedSeries as s (s.id)}
              {@const nextOcc = nextSeriesOccurrence(s, nowSec)}
              {@const lastSeriesActivity = formatLastActivity(s)}
              <li
                id={`series-card-${s.id}`}
                tabindex="-1"
                class="ui-card"
                class:is-canceled={s.canceled}
                class:is-editing={(composerState?.kind === 'series' && composerState.series?.id === s.id) || focusedSeriesId === s.id}
              >
                <div class="series-card-head tw:flex tw:flex-wrap tw:items-start tw:justify-between tw:gap-[0.75rem] tw:mb-[0.65rem]">
                  <div>
                    <div class="card-badges tw:flex tw:flex-wrap tw:items-center tw:gap-[0.4rem]">
                      <span class="room-badge">{rooms.find(r => r.id === s.room_id)?.name ?? s.room_id}</span>
                      {#if s.private}<span class="ui-pill ui-pill--neutral">{t('(Riêng tư)', '(Private)')}</span>{/if}
                      {#if s.canceled}<span class="ui-pill ui-pill--danger">{t('(Đã hủy)', '(Canceled)')}</span>{/if}
                      <span class="ui-pill ui-pill--accent">
                        {t('Lặp mỗi', 'Repeat every')} {s.rule.rule.Interval} {s.rule.rule.Frequency === 1 ? t('ngày', 'days') : s.rule.rule.Frequency === 2 ? t('tuần', 'weeks') : t('tháng', 'months')}
                      </span>
                    </div>
                    <strong class="card-title tw:text-[1.04rem] tw:text-[var(--ink-primary)]">{s.title}</strong>
                    <p class="series-organizer tw:flex tw:flex-wrap tw:gap-y-[0.15rem] tw:gap-x-[0.75rem] tw:mt-[0.25rem] tw:mb-[0.35rem] tw:text-[0.88rem]">
                      <span>{t('Người tổ chức', 'Organizer')}: <strong>{s.organizer}</strong></span>
                      {#if formatCreatedBy(s)}
                        <span>{t('Người đặt', 'Booked by')}: <strong>{formatCreatedBy(s)}</strong></span>
                      {/if}
                      {#if nextOcc}
                        <span class="series-next-occ tw:text-[var(--accent)] tw:font-[600]">{t('Buổi tiếp theo:', 'Next occurrence:')} <span class="mono">{localTime(nextOcc.starts, zone)}</span></span>
                      {/if}
                    </p>
                    {#if lastSeriesActivity}
                      {@render activityMeta(lastSeriesActivity)}
                    {/if}
                  </div>
                  <div class="card-actions tw:flex tw:flex-wrap tw:gap-[0.45rem]">
                    {#if canManage && !s.canceled}
                      <button class="secondary" type="button" disabled={busy} onclick={() => editSeries(s, 'all')}>{t('Sửa chuỗi', 'Edit series')}</button>
                      <button class="danger" type="button" disabled={busy} onclick={() => cancelSeries(s, 'all')}>{t('Hủy chuỗi', 'Cancel series')}</button>
                    {/if}
                    <button class="secondary" type="button" onclick={() => openHistoryModal('series', s.id, s.title)}>{t('Lịch sử', 'History')}</button>
                  </div>
                </div>

                <div class="series-meta-grid tw:grid tw:grid-cols-[repeat(auto-fit,minmax(12rem,1fr))] tw:gap-[0.6rem] tw:p-[0.75rem] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-subtle)] tw:mb-[0.65rem]">
                  <div class="tw:grid tw:gap-[0.15rem]"><span class="tw:text-[0.75rem] tw:text-[var(--ink-muted)]">{t('Múi giờ chuỗi', 'Series time zone')}</span><strong class="tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:text-[0.84rem] tw:text-[var(--ink-primary)]">{s.rule.location}</strong></div>
                  <div class="tw:grid tw:gap-[0.15rem]"><span class="tw:text-[0.75rem] tw:text-[var(--ink-muted)]">{t('Bắt đầu', 'Start')}</span><strong class="tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:text-[0.84rem] tw:text-[var(--ink-primary)]">{localTimeSeconds(Date.parse(s.rule.rule.Start) / 1000, s.rule.location)}</strong></div>
                  <div class="tw:grid tw:gap-[0.15rem]">
                    <span class="tw:text-[0.75rem] tw:text-[var(--ink-muted)]">{t('Quy tắc', 'Pattern')}</span>
                    <strong class="tw:text-[0.84rem] tw:text-[var(--ink-primary)]">
                      {#if s.rule.rule.Frequency === 2}{t('thứ', 'weekdays')}: {(s.rule.rule.Weekdays ?? []).join(', ')}{/if}
                      {#if s.rule.rule.Frequency === 3}{s.rule.rule.MonthDay ? `${t('ngày', 'day')} ${s.rule.rule.MonthDay}` : `${t('thứ tự', 'position')} ${s.rule.rule.Nth}, ${t('thứ', 'weekday')} ${s.rule.rule.NthWeekday}`}{/if}
                      {#if s.rule.rule.Frequency === 1}{t('Hàng ngày', 'Daily')}{/if}
                      ·
                      {#if s.rule.rule.Count}{s.rule.rule.Count} {t('buổi', 'occurrences')}{:else if s.rule.rule.Until.startsWith('0001-01-01')}{t('không có ngày kết thúc', 'no end date')}{:else}{t('đến hết ngày', 'through date')} {s.rule.rule.Until.slice(0, 10)}{/if}
                    </strong>
                  </div>
                  <div class="tw:grid tw:gap-[0.15rem]"><span class="tw:text-[0.75rem] tw:text-[var(--ink-muted)]">{t('Mốc bảo vệ khi tạo chuỗi (không biểu thị cửa sổ quét hiện tại)', 'Creation-time conflict protection horizon (not the current scan window)')}</span><strong class="tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:text-[0.84rem] tw:text-[var(--ink-primary)]">{localTimeSeconds(s.checked_through, s.rule.location)} ({s.rule.location})</strong></div>
                </div>

                <details class="occurrences-details" open={focusedSeriesId === s.id}>
                  <summary class="tw:cursor-pointer tw:font-[650] tw:text-[0.9rem] tw:text-[var(--accent)] tw:py-[0.35rem] tw:px-0">{t('Xem các buổi', 'View occurrences')} ({s.occurrences.length})</summary>
                  <ul class="occurrences-list tw:grid tw:gap-[0.5rem] tw:mt-[0.5rem]!">
                    {#each s.occurrences as occurrence (occurrence.original_starts)}
                      {@const occStatus = classifyBookingStatus({ ...occurrence, canceled: s.canceled || occurrence.canceled }, nowSec)}
                      {@const occActivity = formatLastActivity(occurrence)}
                      {@const isOverridden = !occurrence.canceled && (occurrence.room_id !== s.room_id || occurrence.starts !== occurrence.original_starts)}
                      {@const isConflicting = !occurrence.canceled && activeAlertKeys.has(`${s.id}:${occurrence.original_starts}`)}
                      <li class={`occurrence-row tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[0.65rem] tw:py-[0.65rem] tw:px-[0.8rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-subtle)] ${occurrence.canceled ? 'is-canceled tw:opacity-[0.7]' : occStatus === 'past' ? 'is-past tw:opacity-[0.82]' : ''}`}>
                        <div class="occ-info tw:grid tw:gap-[0.2rem] tw:text-[0.86rem]">
                          <span class="mono">{localTimeSeconds(occurrence.starts, zone)} — {localTimeSeconds(occurrence.ends, zone)}</span>
                          <span>{occurrence.title} · {rooms.find(r => r.id === occurrence.room_id)?.name ?? occurrence.room_id}</span>
                          <div class="card-badges tw:flex tw:flex-wrap tw:items-center tw:gap-[0.4rem]">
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
                          {#if occActivity}
                            {@render activityMeta(occActivity)}
                          {/if}
                        </div>
                        {#if canManage && !s.canceled && !occurrence.canceled}
                          <div class="card-actions tw:flex tw:flex-wrap tw:gap-[0.45rem]">
                            <button class="secondary" type="button" disabled={busy || !canModifyBooking(occurrence, nowSec)} onclick={() => editOccurrence(s, occurrence)}>{t('Sửa buổi', 'Edit occurrence')}</button>
                            <button class="danger" type="button" disabled={busy || !canModifyBooking(occurrence, nowSec)} onclick={() => cancelOccurrence(s, occurrence)}>{t('Hủy buổi', 'Cancel occurrence')}</button>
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

    <div id="panel-audit" class="tw:min-w-0" role="tabpanel" aria-labelledby="tab-audit" hidden={activeTab !== 'audit'}>
      <div class="audit-toolbar tw:flex tw:flex-wrap tw:items-center tw:justify-between tw:gap-[0.75rem] tw:mb-[0.9rem]">
        <span class="audit-subtitle tw:text-[0.88rem] tw:text-[var(--ink-muted)] tw:m-0">{t('100 thao tác tạo, sửa, hủy lịch gần nhất', 'Latest 100 booking and series actions')}</span>
        <button type="button" class="secondary" disabled={auditLoading} onclick={loadAuditFeed}>
          <Icon name="refresh" />
          <span>{t('Làm mới', 'Refresh')}</span>
        </button>
      </div>
      {#if auditError}
        <Banner kind="error" text={t(...auditError)} />
      {/if}
      {#if auditLoading && auditEntries.length === 0}
        <p class="ui-loading" role="status">
          <span class="ui-spinner" aria-hidden="true"></span>
          <span>{t('Đang tải nhật ký…', 'Loading history…')}</span>
        </p>
      {:else if auditEntries.length === 0}
        <div class="ui-empty">
          <strong>{t('Chưa có lịch sử thao tác.', 'No booking history yet.')}</strong>
        </div>
      {:else}
        <ul class="audit-list tw:grid tw:gap-[0.55rem] tw:list-none tw:p-0 tw:m-0">
          {#each auditEntries as entry (`${entry.kind}:${entry.id}`)}
            <li class="audit-row tw:grid tw:gap-[0.35rem] tw:py-[0.75rem] tw:px-[0.9rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)]">
              <div class="audit-row-head tw:flex tw:flex-wrap tw:items-center tw:gap-[0.45rem]">
                <span class={`ui-pill ${auditActionTone(entry.action)}`}>{auditActionLabel(entry.action)}</span>
                {#if entry.room_name}<span class="room-badge">{entry.room_name}</span>{/if}
                {#if entry.private}<span class="ui-pill ui-pill--neutral">{t('(Riêng tư)', '(Private)')}</span>{/if}
                <span class="audit-time tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:ml-auto tw:text-[0.82rem] tw:text-[var(--ink-muted)]">{zone ? localTime(entry.created_at, zone) : entry.created_at}</span>
              </div>
              <div class="audit-row-body tw:grid tw:gap-[0.2rem] tw:text-[0.9rem]">
                <strong>{entry.title || (entry.private ? t('(Riêng tư)', '(Private)') : '—')}</strong>
                <span class="audit-actor tw:text-[0.85rem] tw:text-[var(--ink-muted)]">
                  {t('Người thao tác', 'Actor')}: <strong class="tw:text-[var(--ink-secondary)]">{formatActor(entry) || (entry.private ? t('(Riêng tư)', '(Private)') : '—')}</strong>
                  {#if entry.kind === 'occurrence' && entry.original_starts > 0}
                    · <span class="mono">{zone ? localTime(entry.original_starts, zone) : entry.original_starts}</span>
                  {/if}
                </span>
                {@render auditChangesList(entry.changes)}
                {@render archivedState(entry.snapshot)}
              </div>
            </li>
          {/each}
        </ul>
      {/if}
    </div>
  </div>

  <Modal
    open={Boolean(historyModal)}
    title={historyModal ? `${t('Lịch sử', 'History')}: ${historyModal.title}` : ''}
    closeLabel={t('Đóng', 'Close')}
    size="lg"
    onclose={() => historyModal = null}
  >
    {#if historyModal}
      {#if historyModal.error}
        <Banner kind="error" text={t(...historyModal.error)} />
      {:else if historyModal.loading}
        <p class="ui-loading" role="status">
          <span class="ui-spinner" aria-hidden="true"></span>
          <span>{t('Đang tải nhật ký…', 'Loading history…')}</span>
        </p>
      {:else if historyModal.entries.length === 0}
        <p class="audit-empty tw:text-[0.88rem] tw:m-0">{t('Chưa có lịch sử thao tác.', 'No booking history yet.')}</p>
      {:else}
        <ul class="audit-list tw:grid tw:gap-[0.55rem] tw:list-none tw:p-0 tw:m-0">
          {#each historyModal.entries as entry (`${entry.kind}:${entry.id}`)}
            <li class="audit-row tw:grid tw:gap-[0.35rem] tw:py-[0.75rem] tw:px-[0.9rem] tw:border tw:border-solid tw:border-[var(--border-subtle)] tw:rounded-[var(--radius-sm)] tw:bg-[var(--bg-surface)]">
              <div class="audit-row-head tw:flex tw:flex-wrap tw:items-center tw:gap-[0.45rem]">
                <span class={`ui-pill ${auditActionTone(entry.action)}`}>{auditActionLabel(entry.action)}</span>
                <span class="audit-time tw:[font-family:var(--font-mono)] tw:[font-variant-numeric:tabular-nums] tw:ml-auto tw:text-[0.82rem] tw:text-[var(--ink-muted)]">{zone ? localTime(entry.created_at, zone) : entry.created_at}</span>
              </div>
              <div class="audit-row-body tw:grid tw:gap-[0.2rem] tw:text-[0.9rem]">
                <span class="audit-actor tw:text-[0.85rem] tw:text-[var(--ink-muted)]">
                  {t('Người thao tác', 'Actor')}: <strong class="tw:text-[var(--ink-secondary)]">{formatActor(entry) || (entry.private ? t('(Riêng tư)', '(Private)') : '—')}</strong>
                  {#if entry.kind === 'occurrence' && entry.original_starts > 0}
                    · <span class="mono">{zone ? localTime(entry.original_starts, zone) : entry.original_starts}</span>
                  {/if}
                </span>
                {@render auditChangesList(entry.changes)}
                {@render archivedState(entry.snapshot)}
              </div>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  </Modal>

  {#if canManage}
    <BookingComposer
      open={Boolean(composerState)}
      {rooms}
      {zone}
      {csrf}
      {language}
      {defaultOrganizer}
      {organizerOptions}
      request={composerState}
      onClose={() => closeComposer(true)}
      onSaved={handleComposerSaved}
    />
  {/if}
</section>

<ConfirmDialog bind:this={confirmDialog} {language} />

<style>
  /* Unlayered .ui-pill and .workspace-content overrides win over @layer utilities until T16 */
  .room-strip-name {
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  .tl-room-cell strong {
    white-space: pre-line;
    overflow-wrap: anywhere;
  }

  .tz-pill {
    font-size: 0.82rem;
    padding: 0.3rem 0.7rem;
  }

  .scan-pill-btn {
    min-height: 2.15rem !important;
    padding: 0.25rem 0.7rem !important;
    border-radius: var(--radius-pill) !important;
    border: 1px solid var(--success-border) !important;
    background: var(--success-soft) !important;
    color: var(--success-ink) !important;
    font-size: 0.8rem !important;
    font-weight: 650 !important;
  }

  .scan-pill-btn:hover:not(:disabled) {
    border-color: var(--success) !important;
  }

  .health-header h3,
  .block-header h3 {
    margin: 0;
  }

  .scan-close-btn {
    min-height: 2rem !important;
    padding: 0.25rem 0.65rem !important;
    font-size: 0.8rem !important;
  }

  .room-quick-btn {
    margin-top: auto;
    width: 100%;
    min-height: 2.25rem !important;
    padding: 0.35rem 0.7rem !important;
    font-size: 0.82rem !important;
  }

  .subtab-btn {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    min-height: 2.4rem;
    padding: 0.4rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    color: var(--ink-secondary);
    font-weight: 650;
    font-size: 0.9rem;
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

  .date-nav-icon {
    min-width: 2.25rem !important;
    min-height: 2.25rem !important;
    padding: 0.3rem !important;
  }

  .date-today-btn {
    min-height: 2.25rem !important;
    padding: 0.3rem 0.7rem !important;
    font-size: 0.84rem !important;
  }

  .date-picker-input {
    width: auto !important;
    min-height: 2.25rem !important;
    padding: 0.25rem 0.55rem !important;
    font-size: 0.84rem !important;
  }

  .scope-pill {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    min-height: 2.05rem !important;
    padding: 0.25rem 0.7rem !important;
    border: 1px solid transparent !important;
    border-radius: var(--radius-sm) !important;
    background: transparent !important;
    color: var(--ink-secondary) !important;
    font-size: 0.84rem !important;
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
    background: var(--bg-muted);
    color: var(--ink-secondary);
  }

  .scope-pill.is-active .scope-count {
    background: var(--accent-soft);
    color: var(--accent-ink);
  }

  .schedule-filters select {
    width: auto !important;
    min-width: 10rem;
    max-width: 15rem;
    min-height: 2.25rem !important;
  }

  .search-wrap input {
    min-height: 2.25rem !important;
  }

  .clear-filter-btn {
    min-height: 2.25rem !important;
    padding-inline: 0.75rem !important;
  }

  .tl-hint {
    color: var(--ink-muted);
  }

  .tl-slot-btn {
    width: 100%;
    height: 100%;
    min-height: 0 !important;
    padding: 0 !important;
    border: 0 !important;
    border-left: 1px dashed var(--border-subtle) !important;
    border-radius: 0 !important;
    background: transparent !important;
    cursor: pointer;
  }

  .tl-slot-btn.is-hour-start {
    border-left: 1px solid var(--border-subtle) !important;
  }

  .tl-slot-btn:first-child {
    border-left: 0 !important;
  }

  .tl-slot-btn:hover:not(:disabled),
  .tl-slot-btn:focus-visible {
    background: color-mix(in srgb, var(--accent) 12%, transparent) !important;
  }

  .tl-slot-btn:focus-visible {
    outline-offset: -3px;
    z-index: 3;
  }

  .tl-event {
    position: absolute;
    z-index: 2;
    display: flex !important;
    flex-direction: column;
    align-items: flex-start !important;
    justify-content: center !important;
    gap: 0.05rem !important;
    min-height: 0 !important;
    padding: 0.2rem 0.45rem !important;
    border: 1px solid var(--accent-border) !important;
    border-left: 3px solid var(--accent) !important;
    border-radius: var(--radius-sm) !important;
    background: var(--accent-soft) !important;
    color: var(--accent-ink) !important;
    text-align: left;
    overflow: hidden;
    box-shadow: var(--shadow-xs);
  }

  .tl-event:hover:not(:disabled) {
    background: var(--accent-soft-hover) !important;
    border-color: var(--accent) !important;
    z-index: 4;
  }

  .tl-event.is-live {
    background: var(--success-soft) !important;
    border-color: var(--success-border) !important;
    border-left-color: var(--success) !important;
    color: var(--success-ink) !important;
  }

  .tl-event.is-past {
    background: var(--bg-subtle) !important;
    border-color: var(--border-strong) !important;
    border-left-color: var(--ink-muted) !important;
    color: var(--ink-secondary) !important;
  }

  .tl-event.is-conflicting {
    border-color: var(--warning) !important;
    border-left-color: var(--warning) !important;
  }

  .tl-event.is-editing {
    box-shadow: 0 0 0 2px var(--accent);
    z-index: 4;
  }

  .tl-event.is-dimmed {
    opacity: 0.28;
  }

  .timeline-block--live .booking-card.is-canceled {
    border-style: dashed;
  }

  .live-dot {
    width: 0.55rem;
    height: 0.55rem;
    border-radius: 50%;
    background: var(--success);
    flex-shrink: 0;
    animation: live-pulse 2s ease-in-out infinite;
  }

  .live-dot--busy {
    background: var(--danger);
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

  .series-organizer strong {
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

  .bookings-main {
    margin-top: 0.9rem;
  }

  .booking-card.is-canceled {
    opacity: 0.72;
    background: var(--bg-subtle);
  }

  @media (max-width: 720px) {
    .schedule-filters select {
      min-width: 0;
      max-width: none;
      flex: 1 1 10rem;
    }
  }

  .policy-note,
  .alert-note,
  .series-organizer,
  .audit-empty {
    color: var(--ink-muted);
  }
</style>
