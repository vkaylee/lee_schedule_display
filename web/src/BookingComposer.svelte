<script>
  import { apiFetch } from './api.js';
  import { untrack } from 'svelte';
  import Icon from './Icon.svelte';
  import Banner from './Banner.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import { localTimeSeconds, instant, addMinutesLocal, diffMinutesLocal, defaultBookingRange, formatDuration } from './timezone.js';
  import { formatRecurrenceSummary } from './bookings-view.js';
  import { translate } from './i18n.js';

  let {
    rooms = [],
    zone = '',
    csrf,
    language = 'vi',
    request = { kind: 'create' },
    onClose,
    onSaved,
  } = $props();

  const t = (vi, en) => translate(vi, en, language);
  let confirmDialog = $state();

  const DURATION_PRESETS = [
    { minutes: 15, vi: '15p', en: '15m' },
    { minutes: 30, vi: '30p', en: '30m' },
    { minutes: 45, vi: '45p', en: '45m' },
    { minutes: 60, vi: '1g', en: '1h' },
    { minutes: 90, vi: '1g30', en: '1h30' },
    { minutes: 120, vi: '2g', en: '2h' },
  ];

  const WEEKDAY_NAMES = [
    ['Chủ nhật', 'Sunday'],
    ['Thứ hai', 'Monday'],
    ['Thứ ba', 'Tuesday'],
    ['Thứ tư', 'Wednesday'],
    ['Thứ năm', 'Thursday'],
    ['Thứ sáu', 'Friday'],
    ['Thứ bảy', 'Saturday'],
  ];

  let busy = $state(false);
  let formError = $state('');
  let step = $state('form');
  let previewData = $state(null);
  let conflictChoices = $state({});
  let createIdempotencyKey = $state('');
  let conflictHeadingEl = $state(null);

  let id = $state(null);
  let version = $state(0);
  let occurrenceTarget = $state(null);
  let seriesEdit = $state(null);
  let originalStart = 0;
  let originalEnd = 0;
  let originalStartText = '';
  let originalEndText = '';
  let seriesDuration = 0;
  let seriesStartText = '';
  let seriesEndText = '';

  let roomId = $state('');
  let title = $state('');
  let organizer = $state('');
  let isPrivate = $state(false);
  let startDate = $state('');
  let startTime = $state('');
  let endDate = $state('');
  let endTime = $state('');
  let multiDay = $state(false);
  let rememberedDuration = $state(30);

  // 0 = Single booking, 1 = Daily, 2 = Weekly, 3 = Monthly
  let repeatFrequency = $state(0);
  let repeatInterval = $state(1);
  let repeatCount = $state(2);
  let repeatUntil = $state('');
  let repeatEnd = $state('count');
  let repeatWeekdays = $state([]);
  let repeatMonthMode = $state('day');
  let repeatMonthDay = $state(1);
  let repeatNth = $state(1);
  let repeatNthWeekday = $state(1);

  const activeRooms = $derived(rooms.filter(r => r.active));
  const effectiveEndDate = $derived(multiDay ? endDate : startDate);
  const starts = $derived(startDate && startTime ? `${startDate}T${startTime}` : '');
  const ends = $derived(effectiveEndDate && endTime ? `${effectiveEndDate}T${endTime}` : '');
  const durationMinutes = $derived(diffMinutesLocal(startDate, startTime, effectiveEndDate, endTime));
  const isRecurring = $derived(Number(repeatFrequency) > 0);
  const isSingleEditLocked = $derived(Boolean(id || occurrenceTarget));
  const isSeriesEdit = $derived(Boolean(seriesEdit));
  const selectedRoomName = $derived(rooms.find(r => String(r.id) === String(roomId))?.name ?? '');

  const recurrenceSummaryText = $derived(
    isRecurring
      ? formatRecurrenceSummary(
          {
            frequency: repeatFrequency,
            interval: repeatInterval,
            weekdays: repeatWeekdays,
            monthMode: repeatMonthMode,
            monthDay: repeatMonthDay,
            nth: repeatNth,
            nthWeekday: repeatNthWeekday,
            endMode: repeatEnd,
            count: repeatCount,
            until: repeatUntil,
          },
          language
        )
      : ''
  );

  const pageTitle = $derived(
    seriesEdit
      ? seriesEdit.scope === 'all'
        ? t('Sửa toàn chuỗi', 'Edit entire series')
        : t('Sửa từ buổi đã chọn', 'Edit from selected occurrence')
      : occurrenceTarget
        ? t('Sửa buổi trong chuỗi', 'Edit series occurrence')
        : id
          ? t('Sửa lịch', 'Edit booking')
          : step === 'conflicts'
            ? t('Xử lý buổi trùng lịch', 'Resolve conflicting occurrences')
            : step === 'summary'
              ? t('Xác nhận tạo chuỗi', 'Confirm series creation')
              : t('Tạo lịch mới', 'Create new booking')
  );

  const modeBadge = $derived(
    seriesEdit
      ? seriesEdit.scope === 'all'
        ? t('Toàn chuỗi', 'Entire series')
        : t('Từ buổi này', 'From occurrence')
      : occurrenceTarget
        ? t('Chỉnh 1 buổi', 'Single occurrence')
        : id
          ? t('Lịch đơn', 'Single')
          : isRecurring
            ? t('Chuỗi lặp', 'Recurring')
            : t('Lịch đơn', 'Single')
  );

  const conflictStats = $derived.by(() => {
    const occs = previewData?.occurrences ?? [];
    let skipped = 0;
    let overridden = 0;
    let unresolved = 0;
    for (const occ of occs) {
      const m = conflictChoices[String(occ.original_starts)]?.mode;
      if (m === 'skip') skipped += 1;
      else if (m === 'override') overridden += 1;
      else unresolved += 1;
    }
    return { total: occs.length, skipped, overridden, unresolved };
  });

  const canSubmitForm = $derived(
    Boolean(
      !busy &&
        zone &&
        roomId &&
        title.trim() &&
        organizer.trim() &&
        starts &&
        ends &&
        (durationMinutes === null || durationMinutes > 0) &&
        (!isRecurring || Number(repeatFrequency) !== 2 || repeatWeekdays.length > 0)
    )
  );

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

  function resetAll() {
    occurrenceTarget = null;
    seriesEdit = null;
    id = null;
    version = 0;
    roomId = '';
    title = '';
    organizer = '';
    isPrivate = false;
    startDate = '';
    startTime = '';
    endDate = '';
    endTime = '';
    multiDay = false;
    rememberedDuration = 30;
    repeatFrequency = 0;
    repeatInterval = 1;
    repeatCount = 2;
    repeatUntil = '';
    repeatEnd = 'count';
    repeatWeekdays = [];
    repeatMonthMode = 'day';
    repeatMonthDay = 1;
    repeatNth = 1;
    repeatNthWeekday = 1;
    originalStart = 0;
    originalEnd = 0;
    originalStartText = '';
    originalEndText = '';
    seriesDuration = 0;
    seriesStartText = '';
    seriesEndText = '';
    step = 'form';
    previewData = null;
    conflictChoices = {};
    createIdempotencyKey = '';
    formError = '';
  }

  $effect(() => {
    const req = request;
    // Reinitialize only when request or system zone changes, not when form fields change.
    zone;
    untrack(() => initializeRequest(req));
  });

  function initializeRequest(req) {
    resetAll();
    if (!req || req.kind === 'create') {
      if (zone) applyDefaultRange();
      return;
    }
    if (req.kind === 'booking' && req.booking) {
      const b = req.booking;
      id = b.id;
      version = b.version;
      roomId = String(b.room_id);
      title = b.title;
      organizer = b.organizer;
      isPrivate = b.private;
      repeatFrequency = 0;
      if (zone) {
        const sText = localTimeSeconds(b.starts, zone);
        const eText = localTimeSeconds(b.ends, zone);
        setRangeFromLocalStrings(sText, eText);
        originalStart = b.starts;
        originalEnd = b.ends;
        originalStartText = sText;
        originalEndText = eText;
      }
      return;
    }
    if (req.kind === 'occurrence' && req.series && req.occurrence) {
      const s = req.series;
      const o = req.occurrence;
      id = s.id;
      version = o.version;
      occurrenceTarget = { series: s.id, original: o.original_starts };
      roomId = String(o.room_id);
      title = o.title;
      organizer = o.organizer;
      isPrivate = o.private;
      repeatFrequency = 0;
      if (zone) {
        const sText = localTimeSeconds(o.starts, zone);
        const eText = localTimeSeconds(o.ends, zone);
        setRangeFromLocalStrings(sText, eText);
        originalStart = o.starts;
        originalEnd = o.ends;
        originalStartText = sText;
        originalEndText = eText;
      }
      return;
    }
    if (req.kind === 'series' && req.series) {
      const s = req.series;
      const scope = req.scope || 'all';
      const occ = req.occurrence || null;
      const rule = s.rule.rule;
      const durSec = Math.max(1, Math.round(rule.Duration / 1e9));
      const baseStart = scope === 'from' && occ ? occ.original_starts : Math.round(Date.parse(rule.Start) / 1000);
      roomId = String(s.room_id);
      title = s.title;
      organizer = s.organizer;
      isPrivate = s.private;
      if (zone) {
        const sStart = localTimeSeconds(baseStart, zone);
        const sEnd = localTimeSeconds(baseStart + durSec, zone);
        setRangeFromLocalStrings(sStart, sEnd);
        seriesDuration = durSec;
        seriesStartText = sStart;
        seriesEndText = sEnd;
      }
      repeatFrequency = rule.Frequency;
      repeatInterval = rule.Interval;
      repeatWeekdays = rule.Weekdays ?? [];
      if (rule.Frequency === 3) {
        repeatMonthMode = rule.MonthDay ? 'day' : 'nth';
        repeatMonthDay = rule.MonthDay || 1;
        repeatNth = rule.Nth || 1;
        repeatNthWeekday = rule.NthWeekday ?? 1;
      }
      if (rule.Count > 0) {
        repeatEnd = 'count';
        if (scope === 'from' && occ) {
          const remaining = s.occurrences.filter(o => o.original_starts >= occ.original_starts).length;
          repeatCount = Math.max(1, remaining);
        } else {
          repeatCount = rule.Count;
        }
        repeatUntil = '';
      } else if (!rule.Until.startsWith('0001-01-01')) {
        repeatEnd = 'until';
        repeatUntil = rule.Until.slice(0, 10);
      } else {
        repeatEnd = 'infinite';
        repeatUntil = '';
      }
      seriesEdit = { id: s.id, version: s.version, scope, originalStarts: occ ? occ.original_starts : null };
    }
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

  function selectRepeatFrequency(freq) {
    if (isSingleEditLocked && freq !== 0) return;
    if (isSeriesEdit && freq === 0) return;
    const prev = repeatFrequency;
    repeatFrequency = freq;
    formError = '';
    if (prev === 0 && freq === 2 && repeatWeekdays.length === 0 && startDate) {
      const wd = new Date(`${startDate}T00:00:00Z`).getUTCDay();
      if (Number.isInteger(wd)) repeatWeekdays = [wd];
    }
    if (prev === 0 && freq === 3 && !seriesEdit && startDate) {
      const dayNum = Number(startDate.slice(8, 10));
      if (Number.isInteger(dayNum) && dayNum >= 1 && dayNum <= 31) repeatMonthDay = dayNum;
      const wd = new Date(`${startDate}T00:00:00Z`).getUTCDay();
      if (Number.isInteger(wd)) repeatNthWeekday = wd;
    }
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
    if (frequency === 2 && repeatWeekdays.length === 0) {
      return { error: ['Hãy chọn ít nhất một thứ trong tuần.', 'Select at least one weekday.'] };
    }
    const rule = {
      frequency,
      interval: Number(repeatInterval),
      count: repeatEnd === 'count' ? Number(repeatCount) : 0,
      until: repeatEnd === 'until' ? repeatUntil : '',
    };
    if (frequency === 2) rule.weekdays = repeatWeekdays.map(Number);
    if (frequency === 3 && repeatMonthMode === 'day') rule.month_day = Number(repeatMonthDay);
    if (frequency === 3 && repeatMonthMode === 'nth') {
      rule.nth = Number(repeatNth);
      rule.nth_weekday = Number(repeatNthWeekday);
    }
    return {
      payload: {
        room_id: Number(roomId),
        title: title.trim(),
        organizer: organizer.trim(),
        private: isPrivate,
        starts: start,
        duration_seconds: end - start,
        ...rule,
      },
    };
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
      if (!choice || !choice.mode) unresolved.push(occ.original_starts);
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
    formError = '';
  }

  async function saveSingleBooking() {
    formError = '';
    busy = true;
    try {
      if (!zone) {
        formError = ['Chưa tải được múi giờ hệ thống. Vui lòng tải lại trang.', 'System time zone has not loaded. Please reload the page.'];
        return;
      }
      const start = id && starts === originalStartText.slice(0, 16) ? originalStart : instant(starts, zone);
      const end = id && ends === originalEndText.slice(0, 16) ? originalEnd : instant(ends, zone);
      if (start === null || end === null) {
        formError = ['Giờ không tồn tại hoặc mơ hồ do chuyển giờ. Hãy chọn giờ khác.', 'Time is invalid or ambiguous due to a clock change. Choose another time.'];
        return;
      }
      if (end <= start) {
        formError = ['Giờ kết thúc phải sau giờ bắt đầu.', 'End time must be after start time.'];
        return;
      }
      const url = occurrenceTarget
        ? `/api/series/${occurrenceTarget.series}/occurrences/${occurrenceTarget.original}`
        : id
          ? `/api/bookings/${id}`
          : '/api/bookings';
      const response = await apiFetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify({
          room_id: Number(roomId),
          title: title.trim(),
          organizer: organizer.trim(),
          private: isPrivate,
          starts: start,
          ends: end,
          version: id ? version : 0,
        }),
      });
      if (response.status === 409) {
        formError = ['Lịch đã thay đổi hoặc phòng có lịch trùng. Tải lại và thử lại.', 'Booking changed or overlaps another booking. Reload and try again.'];
        return;
      }
      if (!response.ok) throw new Error();
      await onSaved?.(['Đã lưu lịch.', 'Booking saved.']);
    } catch {
      formError = ['Không thể lưu lịch. Kiểm tra thông tin và thử lại.', 'Could not save booking. Check the details and try again.'];
    } finally {
      busy = false;
    }
  }

  async function reviewConflictsAndProceed() {
    formError = '';
    const builtBase = buildSeriesBasePayload(null);
    if (builtBase.error) { formError = builtBase.error; return; }
    const builtExc = buildExceptionsPayload(true);
    if (builtExc.error) { formError = builtExc.error; return; }
    busy = true;
    try {
      const response = await apiFetch('/api/series/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify({ ...builtBase.payload, exceptions: builtExc.exceptions }),
      });
      if (response.status === 409) { formError = ['Chuỗi có các buổi tự chồng lấn nhau.', 'Series occurrences overlap each other.']; return; }
      if (!response.ok) { formError = ['Lựa chọn ngoại lệ không hợp lệ hoặc toàn bộ buổi đều bị bỏ qua.', 'Invalid exception choices or all occurrences were skipped.']; return; }
      const nextPreview = await response.json();
      previewData = nextPreview;
      if (nextPreview.occurrences.length > 0) {
        initConflictChoices(nextPreview.occurrences, true);
        formError = ['Vẫn còn buổi bị trùng sau khi kiểm tra lại. Hãy đổi giờ/phòng khác hoặc bỏ qua.', 'Some occurrences still conflict after re-checking. Choose another time/room or skip them.'];
        return;
      }
      createIdempotencyKey = newIdempotencyKey();
      step = 'summary';
    } catch {
      formError = ['Không thể kiểm tra lại xung đột. Hãy thử lại.', 'Could not re-check conflicts. Try again.'];
    } finally {
      busy = false;
    }
  }

  async function confirmCreateSeries(exceptions = [], key = '') {
    formError = '';
    const builtBase = buildSeriesBasePayload(null);
    if (builtBase.error) { formError = builtBase.error; return; }
    busy = true;
    try {
      const payload = { ...builtBase.payload };
      if (exceptions.length > 0) payload.exceptions = exceptions;
      if (key) payload.idempotency_key = key;
      const response = await apiFetch('/api/series', {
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
          step = 'conflicts';
          formError = ['Lịch phòng vừa thay đổi sau bước xem trước; vui lòng xử lý các buổi trùng mới.', 'Room schedule changed after preview; please resolve the updated conflicts.'];
          queueMicrotask(() => conflictHeadingEl?.focus());
          return;
        }
        formError = ['Chuỗi đã thay đổi hoặc có lịch trùng.', 'Series changed or booking conflict.'];
        return;
      }
      if (!response.ok) {
        formError = ['Quy tắc, ngoại lệ hoặc giờ không hợp lệ, hoặc giờ bị mơ hồ do DST.', 'Invalid rule, exceptions, or time, or ambiguous DST time.'];
        return;
      }
      const skipCount = exceptions.filter(e => e.action === 'skip').length;
      const ovCount = exceptions.filter(e => e.action === 'override').length;
      await onSaved?.(
        skipCount > 0 || ovCount > 0
          ? ['Đã tạo chuỗi kèm ngoại lệ đã chọn.', 'Series created with selected exceptions.']
          : ['Đã tạo chuỗi.', 'Series created.']
      );
    } catch {
      formError = ['Không thể tạo chuỗi (mạng lỗi hoặc máy chủ không phản hồi). Bạn có thể thử lại an toàn.', 'Could not create series (network or server error). You can safely retry.'];
    } finally {
      busy = false;
    }
  }

  async function saveSeriesForm() {
    formError = '';
    const editingSeries = seriesEdit;
    const builtBase = buildSeriesBasePayload(editingSeries);
    if (builtBase.error) { formError = builtBase.error; return; }
    busy = true;
    try {
      if (editingSeries) {
        const payload = { ...builtBase.payload, scope: editingSeries.scope, version: editingSeries.version };
        if (editingSeries.scope === 'from') payload.original_starts = editingSeries.originalStarts;
        const response = await apiFetch(`/api/series/${editingSeries.id}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
          body: JSON.stringify(payload),
        });
        if (response.status === 409) {
          const message = await response.text();
          formError = message.includes('exception_conflict')
            ? ['Không thể sửa hoặc tách chuỗi vì một ngoại lệ sẽ mất giờ gốc. Hãy sửa hoặc hủy ngoại lệ đó trước.', 'Cannot modify or split series because an exception would lose its original start. Resolve that exception first.']
            : ['Chuỗi đã thay đổi hoặc có lịch trùng.', 'Series changed or booking conflict.'];
          return;
        }
        if (!response.ok) {
          formError = ['Quy tắc hoặc giờ không hợp lệ, hoặc giờ bị mơ hồ do DST.', 'Invalid rule or time, or ambiguous DST time.'];
          return;
        }
        await onSaved?.(['Đã cập nhật chuỗi.', 'Series updated.']);
        return;
      }

      const prevRes = await apiFetch('/api/series/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
        body: JSON.stringify(builtBase.payload),
      });
      if (prevRes.status === 409) {
        formError = ['Các buổi trong chuỗi tự chồng lấn thời gian với nhau. Hãy giảm thời lượng hoặc đổi tần suất.', 'Series occurrences overlap each other. Reduce duration or change recurrence.'];
        return;
      }
      if (!prevRes.ok) {
        formError = ['Quy tắc hoặc giờ không hợp lệ, hoặc giờ bị mơ hồ do DST.', 'Invalid rule or time, or ambiguous DST time.'];
        return;
      }
      const preview = await prevRes.json();
      previewData = preview;
      if (preview.occurrences.length > 0) {
        initConflictChoices(preview.occurrences, false);
        step = 'conflicts';
        busy = false;
        queueMicrotask(() => conflictHeadingEl?.focus());
        return;
      }
      busy = false;
      await confirmCreateSeries([], newIdempotencyKey());
    } catch {
      formError = editingSeries ? ['Không thể cập nhật chuỗi.', 'Could not update series.'] : ['Không thể tạo chuỗi.', 'Could not create series.'];
    } finally {
      busy = false;
    }
  }

  async function handleFormSubmit(event) {
    event.preventDefault();
    if (!isRecurring) {
      await saveSingleBooking();
    } else {
      await saveSeriesForm();
    }
  }

  function handleBack() {
    if (busy) return;
    onClose?.();
  }
</script>

<ConfirmDialog bind:this={confirmDialog} {language} />

<section class="composer-page" aria-labelledby="composer-heading">
  <header class="composer-header">
    <div class="composer-header-left">
      <button type="button" class="secondary composer-back-btn" disabled={busy} onclick={handleBack}>
        <Icon name="arrow-left" />
        <span>{t('Quay lại Lịch phòng', 'Back to bookings')}</span>
      </button>
      <div class="composer-heading-wrap">
        <p class="section-kicker">{t('ĐẶT LỊCH PHÒNG', 'BOOKING COMPOSER')}</p>
        <div class="composer-title-row">
          <h1 id="composer-heading">{pageTitle}</h1>
          <span class="ui-pill" class:ui-pill--accent={isRecurring} class:ui-pill--neutral={!isRecurring}>{modeBadge}</span>
        </div>
      </div>
    </div>
    <span class="ui-pill ui-pill--neutral tz-pill">
      <Icon name="clock" />
      <span>{t('Múi giờ hệ thống:', 'System time zone:')} {zone || t('đang tải', 'loading')}</span>
    </span>
  </header>

  {#if isRecurring && !seriesEdit}
    <nav class="composer-stepper" aria-label={t('Các bước tạo chuỗi lịch', 'Series creation steps')}>
      <ol>
        <li class:is-active={step === 'form'} class:is-done={step !== 'form'} aria-current={step === 'form' ? 'step' : undefined}>
          <span class="step-num">1</span>
          <span>{t('Thông tin & Quy tắc', 'Details & pattern')}</span>
        </li>
        <li class:is-active={step === 'conflicts'} class:is-done={step === 'summary'} aria-current={step === 'conflicts' ? 'step' : undefined}>
          <span class="step-num">2</span>
          <span>{t('Xử lý trùng lịch', 'Resolve conflicts')}</span>
          {#if step === 'conflicts' && previewData?.occurrences?.length}
            <span class="ui-pill ui-pill--warning">{previewData.occurrences.length}</span>
          {/if}
        </li>
        <li class:is-active={step === 'summary'} aria-current={step === 'summary' ? 'step' : undefined}>
          <span class="step-num">3</span>
          <span>{t('Xác nhận', 'Confirm')}</span>
        </li>
      </ol>
    </nav>
  {/if}

  {#if formError}<Banner kind="error" text={t(...formError)} />{/if}

  <div class="composer-grid">
    <div class="composer-main">
      {#if step === 'form' || seriesEdit}
        <form id="booking-composer-form" class="composer-form" onsubmit={handleFormSubmit}>
          <div class="composer-card">
            <div class="composer-card-head">
              <h2>{t('Thông tin cuộc họp', 'Meeting details')}</h2>
              <p>{t('Chọn phòng họp, tiêu đề hiển thị và quyền riêng tư.', 'Choose the room, display title, and privacy.')}</p>
            </div>

            <div class="composer-fields">
              <div>
                <label for="composer-room">{t('Phòng', 'Room')}</label>
                <select id="composer-room" bind:value={roomId} required>
                  <option value="">{t('Chọn phòng', 'Select room')}</option>
                  {#each activeRooms as room (room.id)}
                    <option value={String(room.id)}>{room.name}</option>
                  {/each}
                </select>
                {#if activeRooms.length === 0}
                  <p class="field-hint">{t('Chưa có phòng nào đang hoạt động. Hãy tạo hoặc kích hoạt phòng trước.', 'No active rooms yet. Create or activate a room first.')}</p>
                {/if}
              </div>

              <div>
                <label for="composer-title">{t('Tiêu đề', 'Title')}</label>
                <input id="composer-title" bind:value={title} maxlength="256" required placeholder={t('Ví dụ: Họp giao ban tuần', 'e.g. Weekly sync')} />
              </div>

              <div>
                <label for="composer-organizer">{t('Người tổ chức', 'Organizer')}</label>
                <input id="composer-organizer" bind:value={organizer} maxlength="128" required placeholder={t('Ví dụ: Nguyễn Văn A', 'e.g. Alex Rivera')} />
              </div>

              <label class="checkbox-card">
                <input type="checkbox" bind:checked={isPrivate} />
                <div>
                  <strong>{t('Riêng tư', 'Private')}</strong>
                  <span class="checkbox-sub">{t('Ẩn tiêu đề và người tổ chức trên màn hình công khai.', 'Hides title and organizer on public displays.')}</span>
                </div>
              </label>
            </div>
          </div>

          <div class="composer-card">
            <div class="composer-card-head">
              <h2>{t('Thời gian', 'Date & time')}</h2>
              <p>{t('Thiết lập ngày, khung giờ và thời lượng cuộc họp.', 'Set the meeting date, time range, and duration.')}</p>
            </div>

            <fieldset class="time-section">
              <legend class="sr-only">{t('Thời gian họp', 'Meeting time')}</legend>

              <div class="time-date-row" class:has-end-date={multiDay}>
                <div class="time-field">
                  <label for="composer-date">{multiDay ? t('Ngày bắt đầu', 'Start date') : t('Ngày họp', 'Date')}</label>
                  <input id="composer-date" type="date" bind:value={startDate} oninput={() => queueMicrotask(onStartChanged)} required />
                </div>
                {#if multiDay}
                  <div class="time-field">
                    <label for="composer-end-date">{t('Ngày kết thúc', 'End date')}</label>
                    <input id="composer-end-date" type="date" bind:value={endDate} min={startDate || undefined} oninput={() => queueMicrotask(onEndChanged)} required />
                  </div>
                {/if}
              </div>

              <div class="form-grid-2">
                <div class="time-field">
                  <label for="composer-start">{t('Bắt đầu', 'Start')}</label>
                  <input id="composer-start" type="time" step="60" bind:value={startTime} oninput={() => queueMicrotask(onStartChanged)} required />
                </div>
                <div class="time-field">
                  <label for="composer-end">{t('Kết thúc', 'End')}</label>
                  <input id="composer-end" type="time" step="60" bind:value={endTime} oninput={() => queueMicrotask(onEndChanged)} required />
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
          </div>

          <div class="composer-card">
            <div class="composer-card-head">
              <h2>{t('Lặp lại', 'Recurrence')}</h2>
              <p>
                {#if isSingleEditLocked}
                  {t('Chế độ sửa lịch đơn hoặc 1 buổi không thay đổi quy tắc lặp.', 'Editing a single booking or single occurrence does not change recurrence.')}
                {:else}
                  {t('Chọn không lặp cho lịch đơn, hoặc thiết lập chu kỳ lặp để tạo chuỗi.', 'Keep no repeat for a single booking, or configure a cycle to create a series.')}
                {/if}
              </p>
            </div>

            {#if !isSingleEditLocked}
              <div class="repeat-segmented" role="group" aria-label={t('Chế độ lặp lại', 'Recurrence mode')}>
                {#if !isSeriesEdit}
                  <button
                    type="button"
                    class="repeat-seg-btn"
                    class:is-active={Number(repeatFrequency) === 0}
                    aria-pressed={Number(repeatFrequency) === 0}
                    onclick={() => selectRepeatFrequency(0)}
                  >
                    {t('Không lặp', 'Does not repeat')}
                  </button>
                {/if}
                <button
                  type="button"
                  class="repeat-seg-btn"
                  class:is-active={Number(repeatFrequency) === 1}
                  aria-pressed={Number(repeatFrequency) === 1}
                  onclick={() => selectRepeatFrequency(1)}
                >
                  {t('Hàng ngày', 'Daily')}
                </button>
                <button
                  type="button"
                  class="repeat-seg-btn"
                  class:is-active={Number(repeatFrequency) === 2}
                  aria-pressed={Number(repeatFrequency) === 2}
                  onclick={() => selectRepeatFrequency(2)}
                >
                  {t('Hàng tuần', 'Weekly')}
                </button>
                <button
                  type="button"
                  class="repeat-seg-btn"
                  class:is-active={Number(repeatFrequency) === 3}
                  aria-pressed={Number(repeatFrequency) === 3}
                  onclick={() => selectRepeatFrequency(3)}
                >
                  {t('Hàng tháng', 'Monthly')}
                </button>
              </div>
            {/if}

            {#if isRecurring}
              <div class="recurrence-fields">
                <div class="form-grid-2">
                  <div>
                    <label for="composer-interval">{t('Khoảng lặp', 'Interval')}</label>
                    <input id="composer-interval" type="number" min="1" max="366" bind:value={repeatInterval} required />
                  </div>
                  <div>
                    <label for="composer-end-mode">{t('Kết thúc theo', 'End by')}</label>
                    <select id="composer-end-mode" bind:value={repeatEnd}>
                      <option value="count">{t('Số buổi', 'Occurrence count')}</option>
                      <option value="until">{t('Ngày', 'Date')}</option>
                      <option value="infinite">{t('Không có ngày kết thúc', 'No end date')}</option>
                    </select>
                  </div>
                </div>

                {#if Number(repeatFrequency) === 2}
                  <fieldset class="weekdays-fieldset">
                    <legend>{t('Thứ trong tuần', 'Weekdays')}</legend>
                    <div class="weekdays-grid">
                      {#each WEEKDAY_NAMES as [viDay, enDay], i}
                        <label class="weekday-chip">
                          <input type="checkbox" value={i} bind:group={repeatWeekdays} />
                          <span>{t(viDay, enDay)}</span>
                        </label>
                      {/each}
                    </div>
                  </fieldset>
                {/if}

                {#if Number(repeatFrequency) === 3}
                  <div class="form-grid-2">
                    <div>
                      <label for="composer-month-mode">{t('Quy tắc tháng', 'Monthly rule')}</label>
                      <select id="composer-month-mode" bind:value={repeatMonthMode}>
                        <option value="day">{t('Ngày trong tháng', 'Day of month')}</option>
                        <option value="nth">{t('Thứ tự thứ trong tháng', 'Nth weekday')}</option>
                      </select>
                    </div>
                    {#if repeatMonthMode === 'day'}
                      <div>
                        <label for="composer-month-day">{t('Ngày trong tháng', 'Day of month')}</label>
                        <input id="composer-month-day" type="number" min="1" max="31" bind:value={repeatMonthDay} required />
                      </div>
                    {/if}
                  </div>
                  {#if repeatMonthMode === 'day'}
                    <p class="field-hint">{t('Tháng không có ngày này sẽ được bỏ qua.', 'Months without this day are skipped.')}</p>
                  {:else}
                    <div class="form-grid-2">
                      <div>
                        <label for="composer-nth">{t('Thứ tự', 'Position')}</label>
                        <select id="composer-nth" bind:value={repeatNth}>
                          <option value={1}>1</option>
                          <option value={2}>2</option>
                          <option value={3}>3</option>
                          <option value={4}>4</option>
                          <option value={5}>5</option>
                          <option value={-1}>{t('Cuối', 'Last')}</option>
                        </select>
                      </div>
                      <div>
                        <label for="composer-nth-weekday">{t('Thứ', 'Weekday')}</label>
                        <select id="composer-nth-weekday" bind:value={repeatNthWeekday}>
                          {#each WEEKDAY_NAMES as [viDay, enDay], i}
                            <option value={i}>{t(viDay, enDay)}</option>
                          {/each}
                        </select>
                      </div>
                    </div>
                  {/if}
                {/if}

                {#if repeatEnd === 'count'}
                  <div>
                    <label for="composer-repeat-count">{t('Số buổi', 'Number of occurrences')}</label>
                    <input id="composer-repeat-count" type="number" min="1" max="10000" bind:value={repeatCount} required />
                  </div>
                {:else if repeatEnd === 'until'}
                  <div>
                    <label for="composer-repeat-until">{t('Ngày cuối (bao gồm)', 'Last date (inclusive)')}</label>
                    <input id="composer-repeat-until" type="date" bind:value={repeatUntil} min={startDate || undefined} required />
                  </div>
                {:else}
                  <Banner kind="warning" text={t('Chuỗi không có ngày kết thúc chỉ được quét từng cửa sổ 12 tháng và chỉ hỗ trợ đến năm 2400. Giờ không tồn tại hoặc mơ hồ do DST có thể làm worker ngừng quét; khi worker lỗi hoặc quá hạn, cảnh báo có thể thiếu và màn hình có thể chuyển Không xác định.', 'A series without an end date is scanned in 12-month windows and supported only through year 2400. A nonexistent or ambiguous DST time can stop the worker scan; when the worker fails or is overdue, alerts may be incomplete and displays may become Unknown.')} />
                {/if}
              </div>
            {/if}
          </div>
        </form>
      {:else if step === 'conflicts' && previewData}
        <div class="composer-card conflict-review" tabindex="-1" bind:this={conflictHeadingEl}>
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
            <button type="button" class="secondary" disabled={busy} onclick={() => { formError = ''; step = 'form'; }}>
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
                        {#each activeRooms as room (room.id)}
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
        </div>
      {:else if step === 'summary' && previewData}
        {@const builtExc = buildExceptionsPayload(false)}
        {@const exList = builtExc.exceptions ?? []}
        {@const skipCount = exList.filter(e => e.action === 'skip').length}
        {@const overrideCount = exList.filter(e => e.action === 'override').length}
        {@const bookedCount = Math.max(0, previewData.total_occurrences - skipCount)}
        <div class="composer-card conflict-summary">
          <div class="composer-card-head">
            <h2>{t('Chi tiết xác nhận', 'Confirmation details')}</h2>
            <p>{t('Kiểm tra lại toàn bộ thông số và ngoại lệ trước khi lưu chuỗi.', 'Review all details and exceptions before creating the series.')}</p>
          </div>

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

          <div class="conflict-toolbar">
            <button type="button" class="secondary" disabled={busy} onclick={() => { formError = ''; step = 'conflicts'; }}>
              {t('Quay lại chỉnh ngoại lệ', 'Back to exceptions')}
            </button>
            <button type="button" class="secondary" disabled={busy} onclick={() => { formError = ''; step = 'form'; }}>
              {t('Quay lại sửa chuỗi', 'Back to edit series')}
            </button>
          </div>
        </div>
      {/if}
    </div>

    <aside class="composer-summary" aria-label={t('Tóm tắt lịch đặt', 'Booking summary')}>
      <div class="summary-card">
        <div class="summary-top">
          <span class="summary-kicker">{t('TÓM TẮT LỊCH', 'BOOKING SUMMARY')}</span>
          <div class="summary-badges">
            <span class="ui-pill" class:ui-pill--accent={isRecurring} class:ui-pill--neutral={!isRecurring}>{modeBadge}</span>
            {#if isPrivate}
              <span class="ui-pill ui-pill--neutral">
                <Icon name="lock" />
                <span>{t('Riêng tư', 'Private')}</span>
              </span>
            {/if}
          </div>
        </div>

        <h3 class="summary-title">{title.trim() || t('Chưa nhập tiêu đề', 'Untitled meeting')}</h3>

        <dl class="summary-dl">
          <div>
            <dt>{t('Phòng', 'Room')}</dt>
            <dd>
              {#if selectedRoomName}
                <span class="room-badge">{selectedRoomName}</span>
              {:else}
                <span class="summary-placeholder">{t('Chưa chọn phòng', 'No room selected')}</span>
              {/if}
            </dd>
          </div>

          <div>
            <dt>{t('Người tổ chức', 'Organizer')}</dt>
            <dd>{organizer.trim() || '—'}</dd>
          </div>

          <div>
            <dt>{t('Thời gian', 'Schedule')}</dt>
            <dd class="mono">
              {#if startDate && startTime && effectiveEndDate && endTime}
                {#if multiDay && effectiveEndDate !== startDate}
                  {startDate} {startTime} → {effectiveEndDate} {endTime}
                {:else}
                  {startDate} · {startTime} – {endTime}
                {/if}
              {:else}
                —
              {/if}
            </dd>
          </div>

          {#if durationMinutes !== null && durationMinutes > 0}
            <div>
              <dt>{t('Thời lượng:', 'Duration:')}</dt>
              <dd><strong>{formatDuration(durationMinutes, language)}</strong></dd>
            </div>
          {/if}

          {#if isRecurring}
            <div>
              <dt>{t('Lặp lại', 'Recurrence')}</dt>
              <dd>{recurrenceSummaryText}</dd>
            </div>
          {/if}
        </dl>

        {#if step === 'conflicts' && previewData}
          <div class="summary-stats">
            <div><span>{t('Buổi trùng', 'Conflicting')}</span><strong>{conflictStats.total}</strong></div>
            <div><span>{t('Chưa chọn', 'Pending')}</span><strong>{conflictStats.unresolved}</strong></div>
            <div><span>{t('Bỏ qua', 'Skip')}</span><strong>{conflictStats.skipped}</strong></div>
            <div><span>{t('Đổi giờ/phòng', 'Reschedule')}</span><strong>{conflictStats.overridden}</strong></div>
          </div>
        {:else if step === 'summary' && previewData}
          {@const exList = buildExceptionsPayload(false).exceptions ?? []}
          {@const skipCount = exList.filter(e => e.action === 'skip').length}
          <div class="summary-stats">
            <div><span>{t('Buổi sẽ đặt', 'Occurrences to book')}</span><strong>{Math.max(0, previewData.total_occurrences - skipCount)}</strong></div>
            <div><span>{t('Buổi bỏ qua', 'Skipped occurrences')}</span><strong>{skipCount}</strong></div>
          </div>
        {/if}

        {#if isRecurring && (step === 'form' || seriesEdit)}
          <p class="summary-policy">
            <Icon name="shield" />
            <span>{t('Hệ thống sẽ kiểm tra trùng lịch trong 12 tháng tới trước khi tạo chuỗi.', 'Conflicts are checked 12 months ahead before creating the series.')}</span>
          </p>
        {/if}

        <div class="summary-actions">
          {#if step === 'form' || seriesEdit}
            <button type="submit" form="booking-composer-form" disabled={!canSubmitForm}>
              {#if seriesEdit}
                {t('Lưu thay đổi chuỗi', 'Save series changes')}
              {:else if isRecurring}
                {t('Tạo chuỗi', 'Create series')}
              {:else if id || occurrenceTarget}
                {t('Lưu lịch', 'Save booking')}
              {:else}
                {t('Tạo lịch', 'Create booking')}
              {/if}
            </button>
          {:else if step === 'conflicts'}
            <button type="button" disabled={busy || conflictStats.unresolved > 0} onclick={reviewConflictsAndProceed}>
              {t('Kiểm tra & xem tóm tắt', 'Verify & review summary')}
            </button>
          {:else if step === 'summary'}
            {@const exList = buildExceptionsPayload(false).exceptions ?? []}
            <button type="button" disabled={busy} onclick={() => confirmCreateSeries(exList, createIdempotencyKey)}>
              {t('Xác nhận tạo chuỗi', 'Confirm series creation')}
            </button>
          {/if}
          <button type="button" class="secondary" disabled={busy} onclick={handleBack}>{t('Hủy', 'Cancel')}</button>
        </div>
      </div>
    </aside>
  </div>
</section>

<style>
  .composer-page {
    display: grid;
    gap: 1.15rem;
  }

  .composer-header {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: 1rem;
    padding-bottom: 1rem;
    border-bottom: 1px solid var(--border-subtle);
  }

  .composer-header-left {
    display: grid;
    gap: 0.75rem;
  }

  .composer-back-btn {
    justify-self: start;
    min-height: 2.35rem !important;
    padding: 0.35rem 0.8rem !important;
  }

  .composer-title-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.6rem;
  }

  .composer-header h1 {
    margin: 0;
    font-size: clamp(1.4rem, 2.5vw, 1.85rem);
    letter-spacing: -0.025em;
    line-height: 1.2;
    color: var(--ink-primary);
  }

  .tz-pill {
    font-size: 0.84rem;
    padding: 0.35rem 0.8rem;
  }

  .composer-stepper ol {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .composer-stepper li {
    display: inline-flex;
    align-items: center;
    gap: 0.5rem;
    padding: 0.45rem 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-pill);
    background: var(--bg-subtle);
    color: var(--ink-muted);
    font-size: 0.86rem;
    font-weight: 600;
  }

  .composer-stepper li.is-active {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent-ink);
  }

  .composer-stepper li.is-done {
    border-color: var(--accent-border);
    color: var(--ink-secondary);
  }

  .step-num {
    display: inline-grid;
    place-items: center;
    width: 1.35rem;
    height: 1.35rem;
    border-radius: 50%;
    background: var(--bg-surface);
    border: 1px solid currentColor;
    font-size: 0.76rem;
    font-weight: 700;
  }

  .composer-grid {
    display: grid;
    grid-template-columns: minmax(0, 1.55fr) minmax(19rem, 0.95fr);
    gap: 1.35rem;
    align-items: start;
  }

  .composer-main {
    min-width: 0;
  }

  .composer-form {
    display: grid;
    gap: 1rem;
    padding: 0 !important;
    border: 0 !important;
    background: transparent !important;
  }

  .composer-card {
    display: grid;
    gap: 0.9rem;
    padding: 1.25rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-subtle);
  }

  .composer-card-head h2 {
    margin: 0;
    font-size: 1.05rem;
    color: var(--ink-primary);
  }

  .composer-card-head p {
    margin: 0.2rem 0 0;
    font-size: 0.86rem;
    color: var(--ink-muted);
  }

  .composer-fields {
    display: grid;
    gap: 0.75rem;
  }

  .composer-fields > div {
    display: grid;
    gap: 0.3rem;
  }

  .checkbox-card {
    display: flex;
    align-items: flex-start;
    gap: 0.65rem;
    padding: 0.7rem 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    cursor: pointer;
  }

  .checkbox-card input {
    margin-top: 0.2rem;
  }

  .checkbox-card > div {
    display: grid;
    gap: 0.12rem;
  }

  .checkbox-sub {
    font-size: 0.8rem;
    font-weight: 450;
    color: var(--ink-muted);
  }

  .time-section {
    display: grid;
    gap: 0.7rem;
    margin: 0;
    padding: 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }

  .time-date-row {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 0.65rem;
  }

  .time-date-row.has-end-date {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .time-field {
    display: grid;
    gap: 0.3rem;
    min-width: 0;
  }

  .form-grid-2 {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.65rem;
  }

  .form-grid-2 > div {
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
    background: var(--bg-subtle) !important;
    border-color: var(--accent) !important;
    color: var(--accent-ink) !important;
  }

  .preset-chip.is-active,
  .preset-chip.is-active:hover:not(:disabled) {
    background: var(--accent-soft) !important;
    border-color: var(--accent) !important;
    color: var(--accent-ink) !important;
  }

  .preset-chip.is-active:hover:not(:disabled) {
    background: var(--accent-soft-hover) !important;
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

  .field-hint {
    margin: 0;
    font-size: 0.8rem;
    color: var(--ink-muted);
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
    color: var(--danger-ink);
    font-size: 0.82rem;
    font-weight: 550;
  }

  .repeat-segmented {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(7.25rem, 1fr));
    gap: 0.4rem;
    padding: 0.3rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
  }

  .repeat-seg-btn {
    min-height: 2.35rem !important;
    padding: 0.35rem 0.65rem !important;
    border: 1px solid transparent !important;
    border-radius: var(--radius-sm) !important;
    background: transparent !important;
    color: var(--ink-secondary) !important;
    font-size: 0.86rem !important;
    font-weight: 600 !important;
  }

  .repeat-seg-btn:hover:not(:disabled) {
    background: var(--bg-subtle) !important;
    color: var(--ink-primary) !important;
  }

  .repeat-seg-btn.is-active,
  .repeat-seg-btn.is-active:hover:not(:disabled) {
    background: var(--accent-soft) !important;
    border-color: var(--accent) !important;
    color: var(--accent-ink) !important;
  }

  .repeat-seg-btn.is-active:hover:not(:disabled) {
    background: var(--accent-soft-hover) !important;
  }

  .recurrence-fields {
    display: grid;
    gap: 0.75rem;
    padding-top: 0.25rem;
  }

  .recurrence-fields > div {
    display: grid;
    gap: 0.3rem;
  }

  .weekdays-fieldset {
    margin: 0;
    padding: 0.7rem 0.8rem;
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
    padding: 0.35rem 0.65rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-pill);
    background: var(--bg-surface);
    font-size: 0.82rem !important;
    cursor: pointer;
  }

  .weekday-chip:has(input:checked) {
    background: var(--accent-soft);
    border-color: var(--accent);
    color: var(--accent-ink);
  }

  .composer-summary {
    position: sticky;
    top: 1.25rem;
  }

  .summary-card {
    display: grid;
    gap: 1rem;
    padding: 1.25rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    box-shadow: var(--shadow-sm);
  }

  .summary-top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }

  .summary-kicker {
    font-size: 0.72rem;
    font-weight: 700;
    letter-spacing: 0.12em;
    color: var(--accent);
  }

  .summary-badges {
    display: flex;
    flex-wrap: wrap;
    gap: 0.35rem;
  }

  .summary-title {
    margin: 0;
    font-size: 1.15rem;
    color: var(--ink-primary);
    overflow-wrap: anywhere;
  }

  .summary-dl {
    display: grid;
    gap: 0.65rem;
    margin: 0;
    padding: 0.85rem;
    border-radius: var(--radius-md);
    background: var(--bg-subtle);
    border: 1px solid var(--border-subtle);
  }

  .summary-dl > div {
    display: grid;
    gap: 0.15rem;
  }

  .summary-dl dt {
    font-size: 0.76rem;
    font-weight: 650;
    color: var(--ink-muted);
  }

  .summary-dl dd {
    margin: 0;
    font-size: 0.9rem;
    color: var(--ink-primary);
    overflow-wrap: anywhere;
  }

  .summary-placeholder {
    color: var(--ink-muted);
    font-style: italic;
  }

  .summary-stats {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0.55rem;
    padding: 0.75rem;
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    border: 1px solid var(--border-subtle);
  }

  .summary-stats > div {
    display: grid;
    gap: 0.1rem;
  }

  .summary-stats span {
    font-size: 0.75rem;
    color: var(--ink-muted);
  }

  .summary-stats strong {
    font-size: 1.05rem;
    color: var(--ink-primary);
    font-variant-numeric: tabular-nums;
  }

  .summary-policy {
    display: flex;
    align-items: flex-start;
    gap: 0.5rem;
    margin: 0;
    padding: 0.7rem 0.8rem;
    border-radius: var(--radius-sm);
    background: var(--bg-subtle);
    border: 1px solid var(--border-subtle);
    font-size: 0.82rem;
    line-height: 1.45;
    color: var(--ink-secondary);
  }

  .summary-actions {
    display: grid;
    gap: 0.5rem;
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
    gap: 0.65rem;
    padding: 0.95rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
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
    background: var(--warning-soft);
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
    padding: 0.45rem 0.7rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    font-size: 0.85rem;
    cursor: pointer;
  }

  .choice-radio:has(input:checked) {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent-ink);
    font-weight: 600;
  }

  .override-fields {
    display: grid;
    gap: 0.55rem;
    padding: 0.75rem;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-subtle);
    background: var(--bg-subtle);
  }

  .override-fields > div {
    display: grid;
    gap: 0.25rem;
  }

  .series-meta-grid {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
    gap: 0.6rem;
    padding: 0.8rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    border: 1px solid var(--border-subtle);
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
    font-size: 0.9rem;
    color: var(--ink-primary);
  }

  .summary-exc-list li {
    padding: 0.55rem 0.75rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    font-size: 0.86rem;
  }

  @media (max-width: 900px) {
    .composer-grid {
      grid-template-columns: 1fr;
    }
    .composer-summary {
      position: static;
    }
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
