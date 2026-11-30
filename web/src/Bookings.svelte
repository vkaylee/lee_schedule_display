<script>
  import { onMount } from 'svelte';
  import Icon from './Icon.svelte';
  import Banner from './Banner.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import Modal from './Modal.svelte';
  let confirmDialog = $state();
  import { localTime, localTimeSeconds, instant, addMinutesLocal, diffMinutesLocal, defaultBookingRange, formatDuration } from './timezone.js';
  import { normalizeBookings, filterAndPartitionBookings, groupByLocalDate, relativeDateAnchors, formatDateHeading, nextSeriesOccurrence, classifyBookingStatus } from './bookings-view.js';
  import { translate } from './i18n.js';
  let { csrf, language = 'vi' } = $props();
  const t = (vi, en) => translate(vi, en, language);
  const DURATION_PRESETS = [
    { minutes: 15, vi: '15p', en: '15m' },
    { minutes: 30, vi: '30p', en: '30m' },
    { minutes: 45, vi: '45p', en: '45m' },
    { minutes: 60, vi: '1g', en: '1h' },
    { minutes: 90, vi: '1g30', en: '1h30' },
    { minutes: 120, vi: '2g', en: '2h' },
  ];
  let rooms = $state([]), bookings = $state([]), series = $state([]), loading = $state(true), error = $state(''), notice = $state(''), busy = $state(false), zone = $state('');
  let bookingModalOpen = $state(false), bookingError = $state(''), seriesModalOpen = $state(false), seriesError = $state('');
  let seriesStep = $state('form'), previewData = $state(null), conflictChoices = $state({}), createIdempotencyKey = $state('');
  let conflictHeadingEl = $state(null);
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
  let repeatFrequency = $state(1), repeatInterval = $state(1), repeatCount = $state(2), repeatUntil = $state(''), repeatEnd = $state('count');
  let repeatWeekdays = $state([]), repeatMonthMode = $state('day'), repeatMonthDay = $state(1), repeatNth = $state(1), repeatNthWeekday = $state(1);
  let originalStart = 0, originalEnd = 0, originalStartText = '', originalEndText = '';
  let occurrenceTarget = $state(null);
  let seriesEdit = $state(null);
  let seriesDuration = 0, seriesStartText = '', seriesEndText = '';
  let id = $state(null), version = $state(0), roomId = $state(''), title = $state(''), organizer = $state(''), isPrivate = $state(false);
  let startDate = $state(''), startTime = $state(''), endDate = $state(''), endTime = $state(''), multiDay = $state(false), rememberedDuration = $state(30);
  const effectiveEndDate = $derived(multiDay ? endDate : startDate);
  const starts = $derived(startDate && startTime ? `${startDate}T${startTime}` : '');
  const ends = $derived(effectiveEndDate && endTime ? `${effectiveEndDate}T${endTime}` : '');
  const durationMinutes = $derived(diffMinutesLocal(startDate, startTime, effectiveEndDate, endTime));
  async function load() {
    try {
      const [r, b, z, s, a, status] = await Promise.all([fetch('/api/rooms'), fetch('/api/bookings'), fetch('/api/timezone'), seriesEnabled ? fetch('/api/series') : Promise.resolve(null), fetch('/api/alerts'), fetch('/api/alerts/status')]);
      if (!r.ok || !b.ok || !z.ok || !a.ok || !status.ok || (s && !s.ok)) throw new Error();
      rooms = await r.json(); bookings = await b.json(); zone = (await z.json()).timezone; series = s ? await s.json() : []; alerts = await a.json(); scanStatus = await status.json();
      nowSec = Math.floor(Date.now() / 1000);
    } catch { scanStatus = null; error = ['Không thể tải lịch hoặc trạng thái kiểm tra.', 'Could not load bookings or scan status.']; }
    finally { loading = false; }
  }
  async function acknowledge(a) {
    busy = true;
    try { const response = await fetch(`/api/alerts/${a.id}/acknowledge`, {method:'POST',headers:{'X-CSRF-Token':csrf}}); if (!response.ok) throw new Error(); await load(); }
    catch { error = ['Không thể xác nhận cảnh báo.', 'Could not acknowledge alert.']; }
    finally { busy = false; }
  }
  function clear() {
    occurrenceTarget = null; seriesEdit = null; id = null; roomId = ''; title = ''; organizer = ''; isPrivate = false;
    startDate = ''; startTime = ''; endDate = ''; endTime = ''; multiDay = false; rememberedDuration = 30;
    repeatFrequency = 1; repeatInterval = 1; repeatCount = 2; repeatUntil = ''; repeatEnd = 'count';
    repeatWeekdays = []; repeatMonthMode = 'day'; repeatMonthDay = 1; repeatNth = 1; repeatNthWeekday = 1;
    seriesDuration = 0; seriesStartText = ''; seriesEndText = '';
    seriesStep = 'form'; previewData = null; conflictChoices = {}; createIdempotencyKey = '';
  }
  function applyDefaultRange() {
    const def = defaultBookingRange(zone);
    startDate = def.startDate;
    startTime = def.startTime;
    endDate = def.endDate;
    endTime = def.endTime;
    multiDay = def.multiDay;
    rememberedDuration = 30;
  }
  function setRangeFromLocalStrings(startLocal, endLocal) {
    startDate = startLocal.slice(0, 10);
    startTime = startLocal.slice(11, 16);
    endDate = endLocal.slice(0, 10);
    endTime = endLocal.slice(11, 16);
    multiDay = endDate !== startDate;
    const diff = diffMinutesLocal(startDate, startTime, endDate, endTime);
    rememberedDuration = diff && diff > 0 ? diff : 30;
  }
  function onStartChanged() {
    if (!startDate || !startTime) return;
    const shifted = addMinutesLocal(startDate, startTime, rememberedDuration > 0 ? rememberedDuration : 30);
    if (!shifted) return;
    endDate = shifted.date;
    endTime = shifted.time;
    multiDay = shifted.date !== startDate;
  }
  function onEndChanged() {
    const targetEndDate = multiDay ? endDate : startDate;
    if (!startDate || !startTime || !targetEndDate || !endTime) return;
    const diff = diffMinutesLocal(startDate, startTime, targetEndDate, endTime);
    if (diff !== null && diff > 0) rememberedDuration = diff;
  }
  function applyDurationPreset(mins) {
    rememberedDuration = mins;
    if (!startDate || !startTime) return;
    const next = addMinutesLocal(startDate, startTime, mins);
    if (!next) return;
    endDate = next.date;
    endTime = next.time;
    multiDay = next.date !== startDate;
  }
  function toggleMultiDay() {
    if (!multiDay) {
      multiDay = true;
      if (!endDate || endDate === startDate) {
        if (startDate && startTime && endTime && endTime <= startTime) {
          const nextDay = addMinutesLocal(startDate, '00:00', 1440);
          if (nextDay) endDate = nextDay.date;
        } else {
          endDate = startDate;
        }
      }
    } else {
      multiDay = false;
      endDate = startDate;
    }
    onEndChanged();
  }
  function moveEndToNextDay() {
    if (!startDate) return;
    const nextDay = addMinutesLocal(startDate, '00:00', 1440);
    if (!nextDay) return;
    multiDay = true;
    endDate = nextDay.date;
    onEndChanged();
  }
  function openCreateBooking() {
    clear();
    applyDefaultRange();
    bookingError = '';
    notice = '';
    bookingModalOpen = true;
  }
  function closeBookingModal() {
    if (busy) return;
    bookingModalOpen = false;
    bookingError = '';
    clear();
  }
  function openCreateSeries() {
    clear();
    applyDefaultRange();
    seriesError = '';
    notice = '';
    seriesModalOpen = true;
  }
  function closeSeriesModal() {
    if (busy) return;
    seriesModalOpen = false;
    seriesError = '';
    clear();
  }
  function edit(b) {
    bookingError = ''; notice = '';
    occurrenceTarget = null; seriesEdit = null; id = b.id; version = b.version; roomId = String(b.room_id); title = b.title; organizer = b.organizer; isPrivate = b.private;
    const startText = localTimeSeconds(b.starts, zone);
    const endText = localTimeSeconds(b.ends, zone);
    setRangeFromLocalStrings(startText, endText);
    originalStart = b.starts; originalEnd = b.ends; originalStartText = startText; originalEndText = endText;
    bookingModalOpen = true;
  }
  function editSeries(s, scope, occurrence = null) {
    seriesError = ''; notice = ''; occurrenceTarget = null; id = null;
    const rule = s.rule.rule;
    const durSec = Math.max(1, Math.round(rule.Duration / 1e9));
    const baseStart = scope === 'from' && occurrence ? occurrence.original_starts : Math.round(Date.parse(rule.Start) / 1000);
    roomId = String(s.room_id); title = s.title; organizer = s.organizer; isPrivate = s.private;
    const sStart = localTimeSeconds(baseStart, zone);
    const sEnd = localTimeSeconds(baseStart + durSec, zone);
    setRangeFromLocalStrings(sStart, sEnd);
    seriesDuration = durSec; seriesStartText = sStart; seriesEndText = sEnd;
    repeatFrequency = rule.Frequency; repeatInterval = rule.Interval;
    repeatWeekdays = rule.Weekdays ?? [];
    if (rule.Frequency === 3) {
      repeatMonthMode = rule.MonthDay ? 'day' : 'nth';
      repeatMonthDay = rule.MonthDay || 1;
      repeatNth = rule.Nth || 1;
      repeatNthWeekday = rule.NthWeekday ?? 1;
    }
    if (rule.Count > 0) {
      repeatEnd = 'count';
      if (scope === 'from' && occurrence) {
        const remaining = s.occurrences.filter(o => o.original_starts >= occurrence.original_starts).length;
        repeatCount = Math.max(1, remaining);
      } else {
        repeatCount = rule.Count;
      }
      repeatUntil = '';
    } else if (!rule.Until.startsWith('0001-01-01')) {
      repeatEnd = 'until'; repeatUntil = rule.Until.slice(0, 10);
    } else {
      repeatEnd = 'infinite'; repeatUntil = '';
    }
    seriesEdit = { id: s.id, version: s.version, scope, originalStarts: occurrence ? occurrence.original_starts : null };
    seriesModalOpen = true;
  }
  async function cancelSeries(s, scope, originalStarts = null) {
    const prompt = scope === 'all'
      ? t('Hủy toàn bộ chuỗi này?', 'Cancel this entire series?')
      : t('Hủy chuỗi từ buổi này trở đi?', 'Cancel this and all following occurrences?');
    if (!await confirmDialog.ask(prompt)) return;
    busy = true; error = ''; notice = '';
    try {
      const body = scope === 'all' ? { scope: 'all' } : { scope: 'from', original_starts: originalStarts };
      const response = await fetch(`/api/series/${s.id}/cancel`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf, 'If-Match': String(s.version) },
        body: JSON.stringify(body),
      });
      if (response.status === 409) { error = ['Chuỗi đã thay đổi hoặc đã bị hủy. Tải lại và thử lại.', 'Series changed or was already canceled. Reload and try again.']; return; }
      if (!response.ok) throw new Error();
      if (seriesEdit?.id === s.id) { seriesModalOpen = false; seriesError = ''; clear(); }
      await load();
      notice = scope === 'all' ? ['Đã hủy toàn chuỗi.', 'Entire series canceled.'] : ['Đã hủy từ buổi đã chọn.', 'Series canceled from selected occurrence.'];
    } catch { error = ['Không thể hủy chuỗi; hãy tải lại.', 'Could not cancel series; reload and retry.']; }
    finally { busy = false; }
  }
  function editOccurrence(s, o) {
    edit({...o, id: s.id});
    occurrenceTarget = { series: s.id, original: o.original_starts };
  }
  async function cancelOccurrence(s, o) {
    if (!await confirmDialog.ask(t('Hủy buổi này?', 'Cancel this occurrence?'))) return;
    busy = true; error = ''; notice = '';
    try {
      const response = await fetch(`/api/series/${s.id}/occurrences/${o.original_starts}/cancel`, {method:'POST', headers:{'X-CSRF-Token':csrf, 'If-Match':String(o.version)}});
      if (!response.ok) throw new Error();
      await load(); notice = ['Đã hủy buổi.', 'Occurrence canceled.'];
    } catch { error = ['Không thể hủy buổi; hãy tải lại.', 'Could not cancel occurrence; reload and retry.']; }
    finally { busy = false; }
  }
  async function save(event) {
    event.preventDefault(); bookingError = ''; notice = ''; busy = true;
    try {
      if (!zone) { bookingError = ['Chưa tải được múi giờ hệ thống. Vui lòng tải lại trang.', 'System time zone has not loaded. Please reload the page.']; return; }
      const start = id && starts === originalStartText.slice(0, 16) ? originalStart : instant(starts, zone);
      const end = id && ends === originalEndText.slice(0, 16) ? originalEnd : instant(ends, zone);
      if (start === null || end === null) { bookingError = ['Giờ không tồn tại hoặc mơ hồ do chuyển giờ. Hãy chọn giờ khác.', 'Time is invalid or ambiguous due to a clock change. Choose another time.']; return; }
      if (end <= start) { bookingError = ['Giờ kết thúc phải sau giờ bắt đầu.', 'End time must be after start time.']; return; }
      const response = await fetch(occurrenceTarget ? `/api/series/${occurrenceTarget.series}/occurrences/${occurrenceTarget.original}` : id ? `/api/bookings/${id}` : '/api/bookings', {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify({room_id: Number(roomId), title: title.trim(), organizer: organizer.trim(), private: isPrivate, starts: start, ends: end, version: id ? version : 0}),
      });
      if (response.status === 409) { bookingError = ['Lịch đã thay đổi hoặc phòng có lịch trùng. Tải lại và thử lại.', 'Booking changed or overlaps another booking. Reload and try again.']; return; }
      if (!response.ok) throw new Error();
      bookingModalOpen = false; clear(); await load(); notice = ['Đã lưu lịch.', 'Booking saved.'];
    } catch { bookingError = ['Không thể lưu lịch. Kiểm tra thông tin và thử lại.', 'Could not save booking. Check the details and try again.']; }
    finally { busy = false; }
  }
  function newIdempotencyKey() {
    if (typeof globalThis.crypto?.randomUUID === 'function') return globalThis.crypto.randomUUID();
    return `series-${Date.now()}-${Math.random().toString(36).slice(2, 12)}`;
  }
  function buildSeriesBasePayload(editingSeries = null) {
    if (!zone) return { error: ['Chưa tải được múi giờ hệ thống. Vui lòng tải lại trang.', 'System time zone has not loaded. Please reload the page.'] };
    const start = editingSeries && starts === seriesStartText.slice(0, 16) ? instant(seriesStartText, zone) : instant(starts, zone);
    const end = editingSeries && starts === seriesStartText.slice(0, 16) && ends === seriesEndText.slice(0, 16) && start !== null ? start + seriesDuration : instant(ends, zone);
    if (start === null || end === null || end <= start) return { error: ['Giờ không hợp lệ hoặc mơ hồ.', 'Invalid or ambiguous time.'] };
    const frequency = Number(repeatFrequency);
    const rule = { frequency, interval: Number(repeatInterval), count: repeatEnd === 'count' ? Number(repeatCount) : 0, until: repeatEnd === 'until' ? repeatUntil : '' };
    if (frequency === 2) rule.weekdays = repeatWeekdays.map(Number);
    if (frequency === 3 && repeatMonthMode === 'day') rule.month_day = Number(repeatMonthDay);
    if (frequency === 3 && repeatMonthMode === 'nth') { rule.nth = Number(repeatNth); rule.nth_weekday = Number(repeatNthWeekday); }
    return { payload: { room_id: Number(roomId), title: title.trim(), organizer: organizer.trim(), private: isPrivate, starts: start, duration_seconds: end - start, ...rule } };
  }
  function makeDefaultChoice(occ) {
    const sText = localTimeSeconds(occ.starts, zone);
    const eText = localTimeSeconds(occ.ends, zone);
    return {
      mode: '',
      roomId: String(occ.room_id || roomId),
      startDate: sText.slice(0, 10),
      startTime: sText.slice(11, 16),
      endDate: eText.slice(0, 10),
      endTime: eText.slice(11, 16),
    };
  }
  function initConflictChoices(occurrences, preserveExisting = false) {
    const next = {};
    if (preserveExisting) {
      for (const [key, val] of Object.entries(conflictChoices)) {
        if (val && (val.mode === 'skip' || val.mode === 'override')) next[key] = { ...val };
      }
    }
    for (const occ of occurrences) {
      const k = String(occ.original_starts);
      if (!next[k]) next[k] = makeDefaultChoice(occ);
    }
    conflictChoices = next;
  }
  function buildExceptionsPayload(requireAllResolved = false) {
    const list = [];
    const unresolved = [];
    for (const occ of previewData?.occurrences ?? []) {
      const choice = conflictChoices[String(occ.original_starts)];
      if (!choice || !choice.mode) {
        unresolved.push(occ.original_starts);
      }
    }
    if (requireAllResolved && unresolved.length > 0) {
      return { error: ['Vui lòng chọn bỏ qua hoặc đổi phòng/giờ cho tất cả buổi bị trùng trước khi tiếp tục.', 'Choose skip or reschedule for every conflicting occurrence before continuing.'] };
    }
    const keys = Object.keys(conflictChoices).map(Number).sort((a, b) => a - b);
    for (const orig of keys) {
      const choice = conflictChoices[String(orig)];
      if (!choice || !choice.mode) continue;
      if (choice.mode === 'skip') {
        list.push({ original_starts: orig, action: 'skip' });
      } else if (choice.mode === 'override') {
        const s = instant(`${choice.startDate}T${choice.startTime}`, zone);
        const e = instant(`${choice.endDate}T${choice.endTime}`, zone);
        if (s === null || e === null) {
          return { error: ['Giờ thay thế không hợp lệ hoặc mơ hồ do DST. Hãy chọn giờ khác.', 'Replacement time is invalid or ambiguous due to a clock change. Choose another time.'] };
        }
        if (e <= s) {
          return { error: ['Giờ kết thúc thay thế phải sau giờ bắt đầu.', 'Replacement end time must be after start time.'] };
        }
        if (!choice.roomId) {
          return { error: ['Hãy chọn phòng thay thế hợp lệ.', 'Select a valid replacement room.'] };
        }
        list.push({ original_starts: orig, action: 'override', room_id: Number(choice.roomId), starts: s, ends: e });
      }
    }
    return { exceptions: list };
  }
  function setChoiceMode(orig, mode) {
    const k = String(orig);
    const cur = conflictChoices[k] || { mode: '', roomId: String(roomId), startDate: '', startTime: '', endDate: '', endTime: '' };
    conflictChoices = { ...conflictChoices, [k]: { ...cur, mode } };
    createIdempotencyKey = '';
  }
  function updateChoiceField(orig, field, value) {
    const k = String(orig);
    const cur = conflictChoices[k];
    if (!cur) return;
    conflictChoices = { ...conflictChoices, [k]: { ...cur, [field]: value } };
    createIdempotencyKey = '';
  }
  async function skipAllConflicts() {
    if (!previewData?.occurrences?.length) return;
    if (!await confirmDialog.ask(t('Đặt tất cả các buổi trùng thành bỏ qua? Những buổi này sẽ không được đặt phòng.', 'Mark all conflicting occurrences as skipped? These occurrences will not be booked.'))) return;
    const next = { ...conflictChoices };
    for (const occ of previewData.occurrences) {
      const k = String(occ.original_starts);
      next[k] = { ...(next[k] || makeDefaultChoice(occ)), mode: 'skip' };
    }
    conflictChoices = next;
    createIdempotencyKey = '';
    seriesError = '';
  }
  async function reviewConflictsAndProceed() {
    seriesError = '';
    const builtBase = buildSeriesBasePayload(null);
    if (builtBase.error) { seriesError = builtBase.error; return; }
    const builtExc = buildExceptionsPayload(true);
    if (builtExc.error) { seriesError = builtExc.error; return; }
    busy = true;
    try {
      const response = await fetch('/api/series/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify({ ...builtBase.payload, exceptions: builtExc.exceptions }),
      });
      if (response.status === 409) { seriesError = ['Chuỗi có các buổi tự chồng lấn nhau.', 'Series occurrences overlap each other.']; return; }
      if (!response.ok) { seriesError = ['Lựa chọn ngoại lệ không hợp lệ hoặc toàn bộ buổi đều bị bỏ qua.', 'Invalid exception choices or all occurrences were skipped.']; return; }
      const nextPreview = await response.json();
      previewData = nextPreview;
      if (nextPreview.occurrences.length > 0) {
        initConflictChoices(nextPreview.occurrences, true);
        seriesError = ['Vẫn còn buổi bị trùng sau khi kiểm tra lại. Hãy đổi giờ/phòng khác hoặc bỏ qua.', 'Some occurrences still conflict after re-checking. Choose another time/room or skip them.'];
        return;
      }
      createIdempotencyKey = newIdempotencyKey();
      seriesStep = 'summary';
    } catch {
      seriesError = ['Không thể kiểm tra lại xung đột. Hãy thử lại.', 'Could not re-check conflicts. Try again.'];
    } finally {
      busy = false;
    }
  }
  async function confirmCreateSeries(exceptions = [], key = '') {
    seriesError = ''; notice = '';
    const builtBase = buildSeriesBasePayload(null);
    if (builtBase.error) { seriesError = builtBase.error; return; }
    busy = true;
    try {
      const payload = { ...builtBase.payload };
      if (exceptions.length > 0) payload.exceptions = exceptions;
      if (key) payload.idempotency_key = key;
      const response = await fetch('/api/series', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify(payload),
      });
      if (response.status === 409) {
        const text = await response.text();
        let parsed = null;
        try { parsed = JSON.parse(text); } catch {}
        if (parsed?.preview) {
          previewData = parsed.preview;
          initConflictChoices(parsed.preview.occurrences || [], true);
          createIdempotencyKey = '';
          seriesStep = 'conflicts';
          seriesError = ['Lịch phòng vừa thay đổi sau bước xem trước; vui lòng xử lý các buổi trùng mới.', 'Room schedule changed after preview; please resolve the updated conflicts.'];
          queueMicrotask(() => conflictHeadingEl?.focus());
          return;
        }
        seriesError = ['Chuỗi đã thay đổi hoặc có lịch trùng.', 'Series changed or booking conflict.'];
        return;
      }
      if (!response.ok) {
        seriesError = ['Quy tắc, ngoại lệ hoặc giờ không hợp lệ, hoặc giờ bị mơ hồ do DST.', 'Invalid rule, exceptions, or time, or ambiguous DST time.'];
        return;
      }
      const skipCount = exceptions.filter(e => e.action === 'skip').length;
      const ovCount = exceptions.filter(e => e.action === 'override').length;
      seriesModalOpen = false; clear(); await load();
      if (skipCount > 0 || ovCount > 0) {
        notice = ['Đã tạo chuỗi kèm ngoại lệ đã chọn.', 'Series created with selected exceptions.'];
      } else {
        notice = ['Đã tạo chuỗi.', 'Series created.'];
      }
    } catch {
      seriesError = ['Không thể tạo chuỗi (mạng lỗi hoặc máy chủ không phản hồi). Bạn có thể thử lại an toàn.', 'Could not create series (network or server error). You can safely retry.'];
    } finally {
      busy = false;
    }
  }
  async function saveSeries(event) {
    event.preventDefault(); seriesError = ''; notice = '';
    const editingSeries = seriesEdit;
    const builtBase = buildSeriesBasePayload(editingSeries);
    if (builtBase.error) { seriesError = builtBase.error; return; }
    busy = true;
    try {
      if (editingSeries) {
        const payload = { ...builtBase.payload, scope: editingSeries.scope, version: editingSeries.version };
        if (editingSeries.scope === 'from') payload.original_starts = editingSeries.originalStarts;
        const response = await fetch(`/api/series/${editingSeries.id}`, { method:'POST', headers:{'Content-Type':'application/json','X-CSRF-Token':csrf}, body:JSON.stringify(payload) });
        if (response.status === 409) {
          const message = await response.text();
          seriesError = message.includes('exception_conflict')
            ? ['Không thể sửa hoặc tách chuỗi vì một ngoại lệ sẽ mất giờ gốc. Hãy sửa hoặc hủy ngoại lệ đó trước.', 'Cannot modify or split series because an exception would lose its original start. Resolve that exception first.']
            : ['Chuỗi đã thay đổi hoặc có lịch trùng.', 'Series changed or booking conflict.'];
          return;
        }
        if (!response.ok) { seriesError = ['Quy tắc hoặc giờ không hợp lệ, hoặc giờ bị mơ hồ do DST.', 'Invalid rule or time, or ambiguous DST time.']; return; }
        seriesModalOpen = false; clear(); await load();
        notice = ['Đã cập nhật chuỗi.', 'Series updated.'];
        return;
      }

      const prevRes = await fetch('/api/series/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify(builtBase.payload),
      });
      if (prevRes.status === 409) {
        seriesError = ['Các buổi trong chuỗi tự chồng lấn thời gian với nhau. Hãy giảm thời lượng hoặc đổi tần suất.', 'Series occurrences overlap each other. Reduce duration or change recurrence.'];
        return;
      }
      if (!prevRes.ok) {
        seriesError = ['Quy tắc hoặc giờ không hợp lệ, hoặc giờ bị mơ hồ do DST.', 'Invalid rule or time, or ambiguous DST time.'];
        return;
      }
      const preview = await prevRes.json();
      previewData = preview;
      if (preview.occurrences.length > 0) {
        initConflictChoices(preview.occurrences, false);
        seriesStep = 'conflicts';
        busy = false;
        queueMicrotask(() => conflictHeadingEl?.focus());
        return;
      }
      busy = false;
      await confirmCreateSeries([], newIdempotencyKey());
    } catch { seriesError = editingSeries ? ['Không thể cập nhật chuỗi.', 'Could not update series.'] : ['Không thể tạo chuỗi.', 'Could not create series.']; }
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
      const response = await fetch(`/api/bookings/${b.id}/cancel`, { method:'POST', headers:{'X-CSRF-Token':csrf, 'If-Match': String(b.version)} });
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
  onMount(() => {
    load();
    window.addEventListener('rooms-changed', load);
    const loadTimer = setInterval(load, 60000);
    const clockTimer = setInterval(() => { nowSec = Math.floor(Date.now() / 1000); }, 15000);
    return () => { clearInterval(loadTimer); clearInterval(clockTimer); window.removeEventListener('rooms-changed', load); };
  });
</script>

{#snippet bookingCoreFields(prefix)}
  <label for={`${prefix}-room`}>{t('Phòng', 'Room')}</label>
  <select id={`${prefix}-room`} bind:value={roomId} required>
    <option value="">{t('Chọn phòng', 'Select room')}</option>
    {#each rooms.filter(r => r.active) as room}
      <option value={String(room.id)}>{room.name}</option>
    {/each}
  </select>

  <label for={`${prefix}-title`}>{t('Tiêu đề', 'Title')}</label>
  <input id={`${prefix}-title`} bind:value={title} maxlength="256" required placeholder={t('Ví dụ: Họp giao ban tuần', 'e.g. Weekly sync')} />

  <label for={`${prefix}-organizer`}>{t('Người tổ chức', 'Organizer')}</label>
  <input id={`${prefix}-organizer`} bind:value={organizer} maxlength="128" required placeholder={t('Ví dụ: Nguyễn Văn A', 'e.g. Alex Rivera')} />

  <label class="checkbox-card">
    <input type="checkbox" bind:checked={isPrivate} />
    <span>{t('Riêng tư', 'Private')}</span>
  </label>

  <fieldset class="time-section">
    <legend class="sr-only">{t('Thời gian họp', 'Meeting time')}</legend>

    <div class="time-date-row" class:has-end-date={multiDay}>
      <div class="time-field">
        <label for={`${prefix}-date`}>{multiDay ? t('Ngày bắt đầu', 'Start date') : t('Ngày họp', 'Date')}</label>
        <input id={`${prefix}-date`} type="date" bind:value={startDate} oninput={() => queueMicrotask(onStartChanged)} required />
      </div>
      {#if multiDay}
        <div class="time-field">
          <label for={`${prefix}-end-date`}>{t('Ngày kết thúc', 'End date')}</label>
          <input id={`${prefix}-end-date`} type="date" bind:value={endDate} min={startDate || undefined} oninput={() => queueMicrotask(onEndChanged)} required />
        </div>
      {/if}
    </div>

    <div class="form-grid-2">
      <div class="time-field">
        <label for={`${prefix}-start`}>{t('Bắt đầu', 'Start')}</label>
        <input id={`${prefix}-start`} type="time" step="60" bind:value={startTime} oninput={() => queueMicrotask(onStartChanged)} required />
      </div>
      <div class="time-field">
        <label for={`${prefix}-end`}>{t('Kết thúc', 'End')}</label>
        <input id={`${prefix}-end`} type="time" step="60" bind:value={endTime} oninput={() => queueMicrotask(onEndChanged)} required />
      </div>
    </div>

    <div class="time-meta-bar">
      <div class="duration-presets" role="group" aria-label={t('Thời lượng nhanh', 'Quick duration')}>
        {#each DURATION_PRESETS as preset (preset.minutes)}
          <button
            type="button"
            class="preset-chip"
            class:is-active={durationMinutes === preset.minutes}
            aria-pressed={durationMinutes === preset.minutes}
            onclick={() => applyDurationPreset(preset.minutes)}
          >
            {language === 'zh-CN' ? formatDuration(preset.minutes, language) : language === 'en' ? preset.en : preset.vi}
          </button>
        {/each}
      </div>
      <button type="button" class="link-toggle" aria-pressed={multiDay} onclick={toggleMultiDay}>
        {multiDay ? t('Gộp về 1 ngày', 'Same-day only') : t('+ Kết thúc ngày khác', '+ Different end date')}
      </button>
    </div>

    {#if durationMinutes !== null && durationMinutes > 0}
      <p class="field-hint duration-summary">
        {t('Thời lượng:', 'Duration:')} <strong>{formatDuration(durationMinutes, language)}</strong>
        {#if multiDay && startDate && endDate && endDate !== startDate}
          <span class="mono">({startDate} → {endDate})</span>
        {/if}
      </p>
    {:else if durationMinutes !== null && durationMinutes <= 0 && startTime && endTime}
      <div class="time-error" role="alert">
        <span>{t('Giờ kết thúc phải sau giờ bắt đầu.', 'End time must be after start time.')}</span>
        {#if !multiDay}
          <button type="button" class="link-toggle" onclick={moveEndToNextDay}>
            {t('Đẩy sang ngày hôm sau (+1 ngày)', 'Move end to next day (+1 day)')}
          </button>
        {/if}
      </div>
    {/if}
  </fieldset>
{/snippet}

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
      <button type="button" disabled={busy} onclick={openCreateBooking}>
        <Icon name="plus" />
        <span>{t('Tạo lịch', 'Create booking')}</span>
      </button>
      {#if seriesEnabled}
        <button class="secondary" type="button" disabled={busy} onclick={openCreateSeries}>
          <Icon name="plus" />
          <span>{t('Tạo chuỗi', 'Create series')}</span>
        </button>
      {/if}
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
      ? (bookingModalOpen && id === item.id && !occurrenceTarget)
      : (bookingModalOpen && occurrenceTarget?.series === item.seriesId && occurrenceTarget?.original === item.originalStarts)}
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
      <span class="ui-pill" class:ui-pill--success={activeTab === 'schedule'} class:ui-pill--neutral={activeTab !== 'schedule'}>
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
        <span class="ui-pill" class:ui-pill--success={activeTab === 'series'} class:ui-pill--neutral={activeTab !== 'series'}>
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
            <p>{t('Bấm "Tạo chuỗi" để thiết lập lịch họp định kỳ.', 'Click "Create series" to set up a recurring meeting.')}</p>
          </div>
        {:else}
          <ul class="ui-card-list">
            {#each sortedSeries as s (s.id)}
              {@const nextOcc = nextSeriesOccurrence(s, nowSec)}
              <li
                class="ui-card"
                class:is-canceled={s.canceled}
                class:is-editing={(seriesModalOpen && seriesEdit?.id === s.id) || focusedSeriesId === s.id}
              >
                <div class="series-card-head">
                  <div>
                    <div class="card-badges">
                      <span class="room-badge">{rooms.find(r => r.id === s.room_id)?.name ?? s.room_id}</span>
                      {#if s.private}<span class="ui-pill ui-pill--neutral">{t('(Riêng tư)', '(Private)')}</span>{/if}
                      {#if s.canceled}<span class="ui-pill ui-pill--danger">{t('(Đã hủy)', '(Canceled)')}</span>{/if}
                      <span class="ui-pill ui-pill--success">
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

  <Modal
    open={bookingModalOpen}
    title={id ? t('Sửa lịch', 'Edit booking') : t('Tạo lịch', 'Create booking')}
    badge={occurrenceTarget ? t('Chỉnh 1 buổi', 'Single occurrence') : ''}
    {busy}
    closeLabel={t('Đóng', 'Close')}
    onclose={closeBookingModal}
  >
    {#if bookingError}<Banner kind="error" text={t(...bookingError)} />{/if}
    <form onsubmit={save}>
      {@render bookingCoreFields('booking')}
      <div class="ui-form-actions">
        <button type="submit" disabled={busy}>{t('Lưu lịch', 'Save booking')}</button>
        <button class="secondary" type="button" onclick={closeBookingModal} disabled={busy}>{t('Hủy', 'Cancel')}</button>
      </div>
    </form>
  </Modal>

  {#if seriesEnabled}
    <Modal
      open={seriesModalOpen}
      title={seriesEdit ? (seriesEdit.scope === 'all' ? t('Sửa toàn chuỗi', 'Edit entire series') : t('Sửa từ buổi đã chọn', 'Edit from selected occurrence')) : seriesStep === 'conflicts' ? t('Xử lý buổi trùng lịch', 'Resolve conflicting occurrences') : seriesStep === 'summary' ? t('Xác nhận tạo chuỗi', 'Confirm series creation') : t('Tạo chuỗi', 'Create series')}
      badge={seriesEdit ? (seriesEdit.scope === 'all' ? t('Toàn chuỗi', 'Entire series') : t('Từ buổi này', 'From occurrence')) : seriesStep === 'conflicts' ? t('Xem trước xung đột', 'Conflict preview') : seriesStep === 'summary' ? t('Tóm tắt', 'Summary') : ''}
      size="lg"
      {busy}
      closeLabel={t('Đóng', 'Close')}
      onclose={closeSeriesModal}
    >
      {#if seriesError}<Banner kind="error" text={t(...seriesError)} />{/if}
      {#if seriesStep === 'form' || seriesEdit}
      <form onsubmit={saveSeries}>
        {@render bookingCoreFields('series')}

        <div class="form-grid-2">
          <div>
            <label for="repeat-frequency">{t('Tần suất', 'Frequency')}</label>
            <select id="repeat-frequency" bind:value={repeatFrequency}>
              <option value={1}>{t('Ngày', 'Daily')}</option>
              <option value={2}>{t('Tuần', 'Weekly')}</option>
              <option value={3}>{t('Tháng', 'Monthly')}</option>
            </select>
          </div>
          <div>
            <label for="repeat-interval">{t('Khoảng lặp', 'Interval')}</label>
            <input id="repeat-interval" type="number" min="1" max="366" bind:value={repeatInterval} required />
          </div>
        </div>

        {#if Number(repeatFrequency) === 2}
          <fieldset class="weekdays-fieldset">
            <legend>{t('Thứ trong tuần', 'Weekdays')}</legend>
            <div class="weekdays-grid">
              {#each [t('Chủ nhật','Sunday'),t('Thứ hai','Monday'),t('Thứ ba','Tuesday'),t('Thứ tư','Wednesday'),t('Thứ năm','Thursday'),t('Thứ sáu','Friday'),t('Thứ bảy','Saturday')] as day, i}
                <label class="weekday-chip">
                  <input type="checkbox" value={i} bind:group={repeatWeekdays} />
                  <span>{day}</span>
                </label>
              {/each}
            </div>
          </fieldset>
        {/if}

        {#if Number(repeatFrequency) === 3}
          <label for="repeat-month-mode">{t('Quy tắc tháng', 'Monthly rule')}</label>
          <select id="repeat-month-mode" bind:value={repeatMonthMode}>
            <option value="day">{t('Ngày trong tháng', 'Day of month')}</option>
            <option value="nth">{t('Thứ tự thứ trong tháng', 'Nth weekday')}</option>
          </select>
          {#if repeatMonthMode === 'day'}
            <label for="repeat-month-day">{t('Ngày trong tháng', 'Day of month')}</label>
            <input id="repeat-month-day" type="number" min="1" max="31" bind:value={repeatMonthDay} required />
            <p class="field-hint">{t('Tháng không có ngày này sẽ được bỏ qua.', 'Months without this day are skipped.')}</p>
          {:else}
            <div class="form-grid-2">
              <div>
                <label for="repeat-nth">{t('Thứ tự', 'Position')}</label>
                <select id="repeat-nth" bind:value={repeatNth}>
                  <option value={1}>1</option><option value={2}>2</option><option value={3}>3</option><option value={4}>4</option><option value={5}>5</option><option value={-1}>{t('Cuối', 'Last')}</option>
                </select>
              </div>
              <div>
                <label for="repeat-weekday">{t('Thứ', 'Weekday')}</label>
                <select id="repeat-weekday" bind:value={repeatNthWeekday}>
                  {#each [t('Chủ nhật','Sunday'),t('Thứ hai','Monday'),t('Thứ ba','Tuesday'),t('Thứ tư','Wednesday'),t('Thứ năm','Thursday'),t('Thứ sáu','Friday'),t('Thứ bảy','Saturday')] as day, i}
                    <option value={i}>{day}</option>
                  {/each}
                </select>
              </div>
            </div>
          {/if}
        {/if}

        <label for="repeat-end">{t('Kết thúc theo', 'End by')}</label>
        <select id="repeat-end" bind:value={repeatEnd}>
          <option value="count">{t('Số buổi', 'Occurrence count')}</option>
          <option value="until">{t('Ngày', 'Date')}</option>
          <option value="infinite">{t('Không có ngày kết thúc', 'No end date')}</option>
        </select>

        {#if repeatEnd === 'count'}
          <label for="repeat-count">{t('Số buổi', 'Number of occurrences')}</label>
          <input id="repeat-count" type="number" min="1" max="10000" bind:value={repeatCount} required />
        {:else if repeatEnd === 'until'}
          <label for="repeat-until">{t('Ngày cuối (bao gồm)', 'Last date (inclusive)')}</label>
          <input id="repeat-until" type="date" bind:value={repeatUntil} required />
        {:else}
          <Banner kind="warning" text={t('Chuỗi không có ngày kết thúc chỉ được quét từng cửa sổ 12 tháng và chỉ hỗ trợ đến năm 2400. Giờ không tồn tại hoặc mơ hồ do DST có thể làm worker ngừng quét; khi worker lỗi hoặc quá hạn, cảnh báo có thể thiếu và màn hình có thể chuyển Không xác định.', 'A series without an end date is scanned in 12-month windows and supported only through year 2400. A nonexistent or ambiguous DST time can stop the worker scan; when the worker fails or is overdue, alerts may be incomplete and displays may become Unknown.')} />
        {/if}

        <div class="ui-form-actions">
          <button type="submit" disabled={busy || !roomId || !title || !organizer || !starts || !ends || (durationMinutes !== null && durationMinutes <= 0)}>{seriesEdit ? t('Lưu thay đổi chuỗi', 'Save series changes') : t('Tạo chuỗi', 'Create series')}</button>
          <button class="secondary" type="button" onclick={closeSeriesModal} disabled={busy}>{t('Hủy', 'Cancel')}</button>
        </div>
      </form>
      {:else if seriesStep === 'conflicts' && previewData}
        {@const unresolvedCount = (previewData.occurrences ?? []).filter(occ => !conflictChoices[String(occ.original_starts)]?.mode).length}
        <div class="conflict-review" tabindex="-1" bind:this={conflictHeadingEl}>
          <p class="ui-banner ui-banner--info">
            <Icon name="shield" />
            <span>
              <strong>{t('Phạm vi đã kiểm tra:', 'Checked range:')}</strong>
              <span class="mono">{localTimeSeconds(previewData.checked_from, zone)} – {localTimeSeconds(previewData.checked_through, zone)}</span> ·
              {previewData.total_occurrences} {t('buổi dự kiến', 'planned occurrences')}, <strong>{(previewData.occurrences ?? []).length}</strong> {t('buổi trùng', 'conflicting')}.
            </span>
          </p>

          {#if previewData.unbounded}
            <Banner kind="warning" text={t('Chuỗi không có ngày kết thúc chỉ được kiểm tra trước 12 tháng. Các buổi sau mốc trên có thể phát sinh trùng về sau và sẽ được cảnh báo để bạn xử lý riêng.', 'Series without an end date are only checked 12 months ahead. Later occurrences may conflict later and will trigger alerts for individual resolution.')} />
          {/if}
          {#if previewData.truncated}
            <Banner kind="warning" text={t('Có quá nhiều xung đột nên danh sách chỉ hiển thị tối đa 100 buổi đầu. Bạn nên quay lại chỉnh quy tắc chung.', 'Too many conflicts; only the first 100 conflicting occurrences are shown. Consider adjusting the series rule.')} />
          {/if}
          {#if previewData.scan_unhealthy}
            <Banner kind="warning" text={t('Trạng thái quét nền đang lỗi hoặc quá hạn; nên kiểm tra kỹ lịch phòng.', 'Background conflict scan is failing or overdue; verify room schedules carefully.')} />
          {/if}

          <div class="conflict-toolbar">
            <button type="button" class="secondary" disabled={busy} onclick={() => { seriesError = ''; seriesStep = 'form'; }}>
              {t('Quay lại sửa chuỗi', 'Back to edit series')}
            </button>
            <button type="button" class="secondary" disabled={busy || !(previewData.occurrences?.length)} onclick={skipAllConflicts}>
              {t('Bỏ qua tất cả buổi trùng', 'Skip all conflicting')}
            </button>
          </div>

          <ul class="conflict-occ-list">
            {#each previewData.occurrences ?? [] as occ (occ.original_starts)}
              {@const choice = conflictChoices[String(occ.original_starts)] || makeDefaultChoice(occ)}
              <li class="conflict-occ-card">
                <div class="conflict-occ-head">
                  <div>
                    <strong class="mono">{localTimeSeconds(occ.original_starts, zone)} – {localTimeSeconds(occ.ends, zone)}</strong>
                    <span class="room-badge">{rooms.find(r => r.id === occ.room_id)?.name ?? occ.room_id}</span>
                  </div>
                  <span class="ui-pill" class:ui-pill--warning={!choice.mode} class:ui-pill--neutral={choice.mode === 'skip'} class:ui-pill--success={choice.mode === 'override'}>
                    {choice.mode === 'skip' ? t('Sẽ bỏ qua', 'Will skip') : choice.mode === 'override' ? t('Đổi phòng/giờ', 'Reschedule') : t('Chưa chọn xử lý', 'Action required')}
                  </span>
                </div>

                <ul class="conflict-items">
                  {#each occ.conflicts as c}
                    {@const overlapStart = Math.max(occ.starts, c.starts)}
                    {@const overlapEnd = Math.min(occ.ends, c.ends)}
                    <li class="conflict-item">
                      {#if c.kind === 'self'}
                        <strong>{t('Trùng với buổi khác trong chính chuỗi này', 'Overlaps another occurrence in this series')}</strong>
                      {:else if c.private}
                        <strong>{t('Lịch bận (Riêng tư)', 'Busy (Private)')}</strong>
                      {:else}
                        <strong>{c.title}</strong>
                        <span>({c.organizer} · {c.kind === 'booking' ? t('Lịch đơn', 'Single booking') : t('Chuỗi lịch', 'Series')})</span>
                      {/if}
                      <div class="mono conflict-overlap">
                        {t('Giao nhau:', 'Overlap:')} {localTimeSeconds(overlapStart, zone)} – {localTimeSeconds(overlapEnd, zone)}
                      </div>
                    </li>
                  {/each}
                </ul>

                <fieldset class="conflict-choice-group">
                  <legend class="sr-only">{t('Chọn cách xử lý buổi trùng', 'Choose how to resolve conflict')}</legend>
                  <label class="choice-radio">
                    <input
                      type="radio"
                      name={`choice-${occ.original_starts}`}
                      checked={choice.mode === 'skip'}
                      onchange={() => setChoiceMode(occ.original_starts, 'skip')}
                    />
                    <span>{t('Bỏ qua buổi này', 'Skip this occurrence')}</span>
                  </label>
                  <label class="choice-radio">
                    <input
                      type="radio"
                      name={`choice-${occ.original_starts}`}
                      checked={choice.mode === 'override'}
                      onchange={() => setChoiceMode(occ.original_starts, 'override')}
                    />
                    <span>{t('Đổi phòng / giờ cho riêng buổi này', 'Change room / time for this occurrence')}</span>
                  </label>
                </fieldset>

                {#if choice.mode === 'override'}
                  <div class="override-fields">
                    <div>
                      <label for={`ov-room-${occ.original_starts}`}>{t('Phòng thay thế', 'Replacement room')}</label>
                      <select
                        id={`ov-room-${occ.original_starts}`}
                        value={choice.roomId}
                        onchange={(e) => updateChoiceField(occ.original_starts, 'roomId', e.currentTarget.value)}
                      >
                        {#each rooms.filter(r => r.active) as room}
                          <option value={String(room.id)}>{room.name}</option>
                        {/each}
                      </select>
                    </div>
                    <div class="form-grid-2">
                      <div>
                        <label for={`ov-sdate-${occ.original_starts}`}>{t('Ngày bắt đầu', 'Start date')}</label>
                        <input id={`ov-sdate-${occ.original_starts}`} type="date" value={choice.startDate} oninput={(e) => updateChoiceField(occ.original_starts, 'startDate', e.currentTarget.value)} required />
                      </div>
                      <div>
                        <label for={`ov-edate-${occ.original_starts}`}>{t('Ngày kết thúc', 'End date')}</label>
                        <input id={`ov-edate-${occ.original_starts}`} type="date" value={choice.endDate} oninput={(e) => updateChoiceField(occ.original_starts, 'endDate', e.currentTarget.value)} required />
                      </div>
                    </div>
                    <div class="form-grid-2">
                      <div>
                        <label for={`ov-stime-${occ.original_starts}`}>{t('Bắt đầu', 'Start')}</label>
                        <input id={`ov-stime-${occ.original_starts}`} type="time" step="60" value={choice.startTime} oninput={(e) => updateChoiceField(occ.original_starts, 'startTime', e.currentTarget.value)} required />
                      </div>
                      <div>
                        <label for={`ov-etime-${occ.original_starts}`}>{t('Kết thúc', 'End')}</label>
                        <input id={`ov-etime-${occ.original_starts}`} type="time" step="60" value={choice.endTime} oninput={(e) => updateChoiceField(occ.original_starts, 'endTime', e.currentTarget.value)} required />
                      </div>
                    </div>
                  </div>
                {/if}
              </li>
            {/each}
          </ul>

          <div class="ui-form-actions">
            <button type="button" disabled={busy || unresolvedCount > 0} onclick={reviewConflictsAndProceed}>
              {t('Kiểm tra & xem tóm tắt', 'Verify & review summary')}
            </button>
            <button type="button" class="secondary" disabled={busy} onclick={closeSeriesModal}>{t('Hủy', 'Cancel')}</button>
          </div>
        </div>
      {:else if seriesStep === 'summary' && previewData}
        {@const builtExc = buildExceptionsPayload(false)}
        {@const exList = builtExc.exceptions ?? []}
        {@const skipCount = exList.filter(e => e.action === 'skip').length}
        {@const overrideCount = exList.filter(e => e.action === 'override').length}
        {@const bookedCount = Math.max(0, previewData.total_occurrences - skipCount)}
        <div class="conflict-summary">
          <div class="series-meta-grid">
            <div><span>{t('Chuỗi lịch', 'Recurring series')}</span><strong>{title}</strong></div>
            <div><span>{t('Buổi sẽ đặt', 'Occurrences to book')}</span><strong>{bookedCount}</strong></div>
            <div><span>{t('Buổi bỏ qua', 'Skipped occurrences')}</span><strong>{skipCount}</strong></div>
            <div><span>{t('Buổi đổi phòng/giờ', 'Rescheduled occurrences')}</span><strong>{overrideCount}</strong></div>
          </div>
          <p class="ui-banner ui-banner--info">
            <Icon name="shield" />
            <span>
              <strong>{t('Phạm vi đã kiểm tra:', 'Checked range:')}</strong>
              <span class="mono">{localTimeSeconds(previewData.checked_from, zone)} – {localTimeSeconds(previewData.checked_through, zone)}</span>
            </span>
          </p>
          {#if previewData.unbounded}
            <Banner kind="warning" text={t('Chuỗi không có ngày kết thúc chỉ được kiểm tra trước 12 tháng. Các buổi sau mốc trên có thể phát sinh trùng về sau và sẽ được cảnh báo để bạn xử lý riêng.', 'Series without an end date are only checked 12 months ahead. Later occurrences may conflict later and will trigger alerts for individual resolution.')} />
          {/if}
          {#if exList.length > 0}
            <ul class="summary-exc-list">
              {#each exList as ex (ex.original_starts)}
                <li>
                  <span class="mono">{localTimeSeconds(ex.original_starts, zone)}</span>:
                  {#if ex.action === 'skip'}
                    <strong>{t('Bỏ qua buổi này', 'Skip this occurrence')}</strong>
                  {:else}
                    <strong>{t('Đổi sang', 'Move to')} {rooms.find(r => r.id === ex.room_id)?.name ?? ex.room_id}</strong>
                    <span class="mono">({localTimeSeconds(ex.starts, zone)} – {localTimeSeconds(ex.ends, zone)})</span>
                  {/if}
                </li>
              {/each}
            </ul>
          {/if}
          <div class="ui-form-actions">
            <button type="button" disabled={busy} onclick={() => confirmCreateSeries(exList, createIdempotencyKey)}>
              {t('Xác nhận tạo chuỗi', 'Confirm series creation')}
            </button>
            <button type="button" class="secondary" disabled={busy} onclick={() => { seriesError = ''; seriesStep = 'conflicts'; }}>
              {t('Quay lại chỉnh ngoại lệ', 'Back to exceptions')}
            </button>
            <button type="button" class="secondary" disabled={busy} onclick={() => { seriesError = ''; seriesStep = 'form'; }}>
              {t('Quay lại sửa chuỗi', 'Back to edit series')}
            </button>
          </div>
        </div>
      {/if}
    </Modal>
  {/if}
</section>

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

  .subtab-btn:hover {
    border-color: var(--border-strong);
    color: var(--ink-primary);
  }

  .subtab-btn[aria-selected='true'] {
    background: var(--bg-surface);
    border-color: var(--accent);
    color: var(--accent);
    box-shadow: var(--shadow-xs);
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

  .scope-pill:hover {
    color: var(--ink-primary) !important;
    background: rgba(255, 255, 255, 0.55) !important;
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
    color: #134e31;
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
    border: 1px solid var(--accent-border);
    border-radius: var(--radius-md);
    background: var(--accent-soft);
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
    background: var(--accent);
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
    background: var(--accent-soft);
    border-color: var(--accent);
    color: #115833;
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
    color: #134e31 !important;
    font-size: 0.76rem !important;
    font-weight: 650 !important;
    cursor: pointer;
  }

  .series-tag-btn:hover {
    border-color: var(--accent) !important;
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
    color: var(--accent);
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
    border-color: var(--accent);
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

  .checkbox-card {
    display: flex;
    align-items: center;
    gap: 0.55rem;
    padding: 0.55rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    cursor: pointer;
  }

  .form-grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.6rem;
  }

  .form-grid-2 > div {
    display: grid;
    gap: 0.3rem;
    min-width: 0;
  }

  .weekdays-fieldset {
    margin: 0;
    padding: 0.65rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }

  .weekdays-fieldset legend {
    padding-inline: 0.25rem;
    font-size: 0.84rem;
    font-weight: 600;
    color: var(--ink-secondary);
  }

  .weekdays-grid {
    display: flex;
    flex-wrap: wrap;
    gap: 0.4rem;
  }

  .weekday-chip {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.35rem 0.6rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-pill);
    background: var(--bg-surface);
    font-size: 0.82rem !important;
    cursor: pointer;
    transition: background var(--duration-fast) var(--ease-out), border-color var(--duration-fast) var(--ease-out);
  }

  .weekday-chip:has(input:checked) {
    background: var(--accent-soft);
    border-color: var(--accent);
    color: #134e31;
  }

  .field-hint {
    margin: 0;
    font-size: 0.8rem;
    color: var(--ink-muted);
  }

  .time-section {
    display: grid;
    gap: 0.6rem;
    margin: 0;
    padding: 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
  }

  .time-date-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.6rem;
  }

  .time-date-row.has-end-date {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .time-field {
    display: grid;
    gap: 0.3rem;
    min-width: 0;
  }

  .time-meta-bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }

  .duration-presets {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }

  .preset-chip {
    min-height: 2rem !important;
    padding: 0.25rem 0.65rem !important;
    border: 1px solid var(--border-strong) !important;
    border-radius: var(--radius-pill) !important;
    background: var(--bg-surface) !important;
    color: var(--ink-secondary) !important;
    font-size: 0.8rem !important;
    font-weight: 600 !important;
  }

  .preset-chip:hover:not(:disabled) {
    border-color: var(--accent) !important;
    color: var(--accent) !important;
    background: var(--bg-surface) !important;
  }

  .preset-chip.is-active {
    background: var(--accent-soft) !important;
    border-color: var(--accent) !important;
    color: #134e31 !important;
  }

  .link-toggle {
    min-height: auto !important;
    padding: 0.2rem 0.4rem !important;
    border: 0 !important;
    border-radius: var(--radius-sm) !important;
    background: transparent !important;
    color: var(--accent) !important;
    font-size: 0.8rem !important;
    font-weight: 600 !important;
    text-decoration: underline;
    text-underline-offset: 2px;
  }

  .link-toggle:hover:not(:disabled) {
    background: var(--accent-soft) !important;
  }

  .duration-summary strong {
    color: var(--ink-primary);
  }

  .time-error {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.4rem;
    padding: 0.45rem 0.6rem;
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    border: 1px solid var(--danger-border);
    color: #7d201a;
    font-size: 0.82rem;
    font-weight: 550;
  }

  .alert-head-pills,
  .alert-pair {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.45rem;
  }

  .conflict-review,
  .conflict-summary {
    display: grid;
    gap: 0.75rem;
  }

  .conflict-review:focus {
    outline: none;
  }

  .conflict-toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }

  .conflict-occ-list,
  .conflict-items,
  .summary-exc-list {
    display: grid;
    gap: 0.65rem;
    margin: 0 !important;
    padding: 0 !important;
    list-style: none;
  }

  .conflict-occ-card {
    display: grid;
    gap: 0.6rem;
    padding: 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
  }

  .conflict-occ-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }

  .conflict-occ-head > div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.45rem;
  }

  .conflict-item {
    padding: 0.5rem 0.65rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--warning-border);
    background: var(--bg-surface);
    font-size: 0.85rem;
  }

  .conflict-overlap {
    font-size: 0.78rem;
    color: var(--ink-muted);
    margin-top: 0.15rem;
  }

  .conflict-choice-group {
    display: flex;
    flex-wrap: wrap;
    gap: 0.6rem;
    margin: 0;
    padding: 0;
    border: 0;
  }

  .choice-radio {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    padding: 0.4rem 0.65rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    font-size: 0.85rem;
    cursor: pointer;
  }

  .choice-radio:has(input:checked) {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: #134e31;
    font-weight: 600;
  }

  .override-fields {
    display: grid;
    gap: 0.5rem;
    padding: 0.7rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-subtle);
    background: var(--bg-surface);
  }

  .override-fields > div {
    display: grid;
    gap: 0.25rem;
  }

  .summary-exc-list li {
    padding: 0.45rem 0.65rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    font-size: 0.86rem;
  }

  @media (max-width: 560px) {
    .form-grid-2,
    .time-date-row.has-end-date {
      grid-template-columns: 1fr;
    }
    .conflict-choice-group {
      flex-direction: column;
    }
  }
</style>
