import { localTime, addMinutesLocal, instant } from './timezone.js';

export function canModifyBooking(booking, nowSec) {
  return booking.ends > nowSec;
}

export function normalizeBookings(bookings = [], series = []) {
  const items = [];
  for (const b of bookings) {
    items.push({
      kind: 'single',
      key: `booking:${b.id}`,
      id: b.id,
      room_id: b.room_id,
      title: b.title,
      organizer: b.organizer,
      created_by_username: b.created_by_username ?? '',
      created_by_display_name: b.created_by_display_name ?? '',
      last_action: b.last_action ?? '',
      last_action_at: b.last_action_at ?? 0,
      last_actor_username: b.last_actor_username ?? '',
      last_actor_display_name: b.last_actor_display_name ?? '',
      private: Boolean(b.private),
      starts: b.starts,
      ends: b.ends,
      canceled: Boolean(b.canceled),
      skipped: false,
      rescheduled: false,
      seriesId: null,
      originalStarts: null,
      booking: b,
      series: null,
      occurrence: null,
    });
  }
  for (const s of series) {
    for (const o of s.occurrences ?? []) {
      const canceled = Boolean(s.canceled || o.canceled);
      items.push({
        kind: 'occurrence',
        key: `series:${s.id}:${o.original_starts}`,
        id: s.id,
        room_id: o.room_id,
        title: o.title,
        organizer: o.organizer,
        created_by_username: o.created_by_username ?? s.created_by_username ?? '',
        created_by_display_name: o.created_by_display_name ?? s.created_by_display_name ?? '',
        last_action: o.last_action ?? '',
        last_action_at: o.last_action_at ?? 0,
        last_actor_username: o.last_actor_username ?? '',
        last_actor_display_name: o.last_actor_display_name ?? '',
        private: Boolean(o.private),
        starts: o.starts,
        ends: o.ends,
        canceled,
        skipped: Boolean(o.skipped),
        rescheduled: !canceled && (o.room_id !== s.room_id || o.starts !== o.original_starts),
        seriesId: s.id,
        originalStarts: o.original_starts,
        booking: null,
        series: s,
        occurrence: o,
      });
    }
  }
  return items;
}

export function organizerSuggestions(items, nowSec) {
  const counts = new Map();
  for (const item of items) {
    if (item.canceled || item.skipped || item.starts > nowSec) continue;
    const organizer = item.organizer?.trim();
    if (organizer) counts.set(organizer, (counts.get(organizer) || 0) + 1);
  }
  return [...counts].sort((a, b) => b[1] - a[1]).map(([organizer]) => organizer);
}

export function classifyBookingStatus(item, nowSec) {
  if (item.canceled || item.skipped) return 'inactive';
  if (item.starts <= nowSec && nowSec < item.ends) return 'live';
  if (item.starts > nowSec) return 'upcoming';
  return 'past';
}

export function filterAndPartitionBookings(
  items,
  { nowSec, roomId = '', query = '', roomNamesById = null, activeAlertKeys = null }
) {
  const roomFilter = roomId ? String(roomId) : '';
  const needle = query.trim().toLowerCase();
  const live = [];
  const canceledLive = [];
  const upcoming = [];
  const past = [];
  const inactive = [];

  for (const item of items) {
    if (roomFilter && String(item.room_id) !== roomFilter) continue;
    if (needle) {
      const roomName = roomNamesById?.get(item.room_id) ?? '';
      const haystack = `${item.title ?? ''}\n${item.organizer ?? ''}\n${item.created_by_display_name ?? ''}\n${item.created_by_username ?? ''}\n${item.last_actor_display_name ?? ''}\n${item.last_actor_username ?? ''}\n${roomName}`.toLowerCase();
      if (!haystack.includes(needle)) continue;
    }
    const status = classifyBookingStatus(item, nowSec);
    const conflicting =
      item.kind === 'occurrence' &&
      !item.canceled &&
      Boolean(activeAlertKeys?.has(`${item.seriesId}:${item.originalStarts}`));
    const enriched = { ...item, status, conflicting };
    if (status === 'live') live.push(enriched);
    else if (status === 'upcoming') upcoming.push(enriched);
    else if (status === 'past') past.push(enriched);
    else {
      inactive.push(enriched);
      if (item.starts <= nowSec && nowSec < item.ends) canceledLive.push(enriched);
    }
  }

  live.sort((a, b) => a.ends - b.ends || a.starts - b.starts || a.key.localeCompare(b.key));
  canceledLive.sort((a, b) => a.ends - b.ends || a.starts - b.starts || a.key.localeCompare(b.key));
  upcoming.sort((a, b) => a.starts - b.starts || a.ends - b.ends || a.key.localeCompare(b.key));
  past.sort((a, b) => b.ends - a.ends || b.starts - a.starts || a.key.localeCompare(b.key));
  inactive.sort((a, b) => b.starts - a.starts || a.key.localeCompare(b.key));

  return { live, canceledLive, upcoming, past, inactive };
}

export function groupByLocalDate(items, zone, localTimeFn = localTime) {
  if (!zone) return items.length ? [{ date: '', items }] : [];
  const groups = [];
  const byDate = new Map();
  for (const item of items) {
    const date = localTimeFn(item.starts, zone).slice(0, 10);
    let group = byDate.get(date);
    if (!group) {
      group = { date, items: [] };
      byDate.set(date, group);
      groups.push(group);
    }
    group.items.push(item);
  }
  return groups;
}

export function relativeDateAnchors(nowSec, zone, localTimeFn = localTime) {
  if (!zone) return { today: '', tomorrow: '', yesterday: '' };
  const today = localTimeFn(nowSec, zone).slice(0, 10);
  const tomorrow = addMinutesLocal(today, '00:00', 1440)?.date ?? '';
  const yesterday = addMinutesLocal(today, '00:00', -1440)?.date ?? '';
  return { today, tomorrow, yesterday };
}

export function formatDateHeading(dateStr, anchors, language = 'vi') {
  if (!dateStr) return { label: '', date: '' };
  const locale = language === 'en' ? 'en-US' : language === 'zh-CN' ? 'zh-CN' : 'vi-VN';
  const [y, m, d] = dateStr.split('-').map(Number);
  const formatted = Number.isFinite(y) && Number.isFinite(m) && Number.isFinite(d)
    ? new Intl.DateTimeFormat(locale, {
        timeZone: 'UTC',
        weekday: 'short',
        year: 'numeric',
        month: '2-digit',
        day: '2-digit',
      }).format(new Date(Date.UTC(y, m - 1, d)))
    : dateStr;

  if (dateStr === anchors.today) {
    return {
      label: language === 'en' ? 'Today' : language === 'zh-CN' ? '今天' : 'Hôm nay',
      date: formatted,
    };
  }
  if (dateStr === anchors.tomorrow) {
    return {
      label: language === 'en' ? 'Tomorrow' : language === 'zh-CN' ? '明天' : 'Ngày mai',
      date: formatted,
    };
  }
  if (dateStr === anchors.yesterday) {
    return {
      label: language === 'en' ? 'Yesterday' : language === 'zh-CN' ? '昨天' : 'Hôm qua',
      date: formatted,
    };
  }
  return { label: formatted, date: '' };
}

export function countScheduleStatus(bookings = [], series = [], nowSec = Math.floor(Date.now() / 1000)) {
  let live = 0;
  let upcoming = 0;
  for (const item of normalizeBookings(bookings, series)) {
    const status = classifyBookingStatus(item, nowSec);
    if (status === 'live') live += 1;
    else if (status === 'upcoming') upcoming += 1;
  }
  return { live, upcoming };
}

export function nextSeriesOccurrence(s, nowSec) {
  let best = null;
  if (s.canceled) return null;
  for (const o of s.occurrences ?? []) {
    if (o.canceled || o.skipped || o.ends <= nowSec) continue;
    if (!best || o.starts < best.starts) best = o;
  }
  return best;
}

const WEEKDAY_SHORT = {
  vi: ['CN', 'T2', 'T3', 'T4', 'T5', 'T6', 'T7'],
  en: ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'],
  'zh-CN': ['周日', '周一', '周二', '周三', '周四', '周五', '周六'],
};

export function formatRecurrenceSummary(
  {
    frequency = 1,
    interval = 1,
    weekdays = [],
    monthMode = 'day',
    monthDay = 1,
    nth = 1,
    nthWeekday = 1,
    endMode = 'count',
    count = 1,
    until = '',
  },
  language = 'vi'
) {
  const lang = language === 'en' ? 'en' : language === 'zh-CN' ? 'zh-CN' : 'vi';
  const freq = Number(frequency);
  const iv = Math.max(1, Number(interval) || 1);
  const days = WEEKDAY_SHORT[lang];

  let base;
  if (freq === 1) {
    base = iv === 1
      ? (lang === 'en' ? 'Daily' : lang === 'zh-CN' ? '每天' : 'Hàng ngày')
      : (lang === 'en' ? `Every ${iv} days` : lang === 'zh-CN' ? `每 ${iv} 天` : `Mỗi ${iv} ngày`);
  } else if (freq === 2) {
    const sorted = [...new Set((weekdays ?? []).map(Number).filter(n => n >= 0 && n <= 6))].sort((a, b) => a - b);
    const dayText = sorted.length ? sorted.map(d => days[d]).join(', ') : (lang === 'en' ? 'no weekday selected' : lang === 'zh-CN' ? '未选星期' : 'chưa chọn thứ');
    const prefix = iv === 1
      ? (lang === 'en' ? 'Weekly' : lang === 'zh-CN' ? '每周' : 'Hàng tuần')
      : (lang === 'en' ? `Every ${iv} weeks` : lang === 'zh-CN' ? `每 ${iv} 周` : `Mỗi ${iv} tuần`);
    base = `${prefix} (${dayText})`;
  } else {
    const prefix = iv === 1
      ? (lang === 'en' ? 'Monthly' : lang === 'zh-CN' ? '每月' : 'Hàng tháng')
      : (lang === 'en' ? `Every ${iv} months` : lang === 'zh-CN' ? `每 ${iv} 月` : `Mỗi ${iv} tháng`);
    if (monthMode === 'nth') {
      const nthLabel = Number(nth) === -1
        ? (lang === 'en' ? 'last' : lang === 'zh-CN' ? '最后一个' : 'cuối')
        : (lang === 'en' ? `#${nth}` : lang === 'zh-CN' ? `第 ${nth} 个` : `thứ tự ${nth}`);
      const wd = days[Number(nthWeekday)] ?? days[1];
      base = `${prefix} (${nthLabel} ${wd})`;
    } else {
      const d = Math.max(1, Math.min(31, Number(monthDay) || 1));
      base = lang === 'en' ? `${prefix} (day ${d})` : lang === 'zh-CN' ? `${prefix}（${d} 日）` : `${prefix} (ngày ${d})`;
    }
  }

  let tail;
  if (endMode === 'count') {
    const c = Math.max(1, Number(count) || 1);
    tail = lang === 'en' ? `${c} occurrences` : lang === 'zh-CN' ? `共 ${c} 场` : `${c} buổi`;
  } else if (endMode === 'until') {
    tail = until
      ? (lang === 'en' ? `through ${until}` : lang === 'zh-CN' ? `至 ${until}` : `đến ${until}`)
      : (lang === 'en' ? 'until date' : lang === 'zh-CN' ? '按结束日期' : 'chọn ngày cuối');
  } else {
    tail = lang === 'en' ? 'no end date' : lang === 'zh-CN' ? '无结束日期' : 'không giới hạn';
  }

  return `${base} · ${tail}`;
}

function roundUp15Sec(epochSec, zone) {
  if (!zone) return epochSec;
  const [date, time] = localTime(epochSec, zone).split('T');
  const mm = Number(time.slice(3, 5));
  const step = 15 - (mm % 15);
  for (let add = step; add <= 180; add += 15) {
    const next = addMinutesLocal(date, time, add);
    if (!next) break;
    const sec = instant(`${next.date}T${next.time}`, zone);
    if (sec !== null && sec > epochSec) return sec;
  }
  return epochSec + step * 60;
}

function mergeBusyIntervals(sortedItems) {
  const merged = [];
  for (const item of sortedItems) {
    if (!merged.length || item.starts > merged[merged.length - 1].end) {
      merged.push({ start: item.starts, end: item.ends });
    } else if (item.ends > merged[merged.length - 1].end) {
      merged[merged.length - 1].end = item.ends;
    }
  }
  return merged;
}

function buildQuickRange(cursorStartSec, busyIntervals, zone) {
  let cursor = cursorStartSec;
  let duration = 30;
  for (const b of busyIntervals) {
    if (b.end <= cursor) continue;
    if (b.start <= cursor && cursor < b.end) {
      cursor = b.end;
      continue;
    }
    const gapMin = Math.floor((b.start - cursor) / 60);
    if (gapMin < 15) {
      cursor = b.end;
      continue;
    }
    duration = Math.min(30, gapMin);
    break;
  }
  const endSec = cursor + duration * 60;
  const startLocal = localTime(cursor, zone);
  const endLocal = localTime(endSec, zone);
  return {
    startDate: startLocal.slice(0, 10),
    startTime: startLocal.slice(11, 16),
    endDate: endLocal.slice(0, 10),
    endTime: endLocal.slice(11, 16),
    durationMinutes: duration,
    startsSec: cursor,
    endsSec: endSec,
  };
}

export function computeRoomAvailability(rooms = [], scheduleItems = [], nowSec = Math.floor(Date.now() / 1000), zone = '') {
  const activeRooms = rooms.filter(r => r.active);
  const byRoom = new Map();
  for (const room of activeRooms) byRoom.set(room.id, []);
  for (const item of scheduleItems) {
    if (item.canceled || item.skipped) continue;
    const bucket = byRoom.get(item.room_id);
    if (bucket) bucket.push(item);
  }

  return activeRooms.map(room => {
    const items = byRoom.get(room.id) ?? [];
    items.sort((a, b) => a.starts - b.starts || a.ends - b.ends || a.key.localeCompare(b.key));
    const busyIntervals = mergeBusyIntervals(items);
    const liveItems = items
      .filter(i => i.starts <= nowSec && nowSec < i.ends)
      .sort((a, b) => a.ends - b.ends || a.starts - b.starts || a.key.localeCompare(b.key));
    const current = liveItems[0] ?? null;
    const liveInterval = current ? busyIntervals.find(b => b.start <= nowSec && nowSec < b.end) : null;
    const status = current ? 'busy' : 'free';
    const next = current
      ? (items.find(i => i.starts >= (liveInterval?.end ?? current.ends)) ?? null)
      : (items.find(i => i.starts > nowSec) ?? null);
    const freeUntil = current ? null : (next?.starts ?? null);
    const busyUntil = current ? current.ends : null;
    const anchorSec = zone
      ? (current ? (liveInterval?.end ?? current.ends) : roundUp15Sec(nowSec, zone))
      : null;
    const quickRange = zone && anchorSec !== null ? buildQuickRange(anchorSec, busyIntervals, zone) : null;

    return {
      room,
      status,
      current,
      next,
      freeUntil,
      busyUntil,
      quickRange,
    };
  });
}

function resolveDayBoundarySec(dateStr, zone) {
  if (!dateStr || !zone) return null;
  const direct = instant(`${dateStr}T00:00`, zone);
  if (direct !== null) return direct;
  const atOne = instant(`${dateStr}T01:00`, zone);
  if (atOne !== null) return atOne - 3600;
  const atTwo = instant(`${dateStr}T02:00`, zone);
  return atTwo !== null ? atTwo - 7200 : null;
}

function assignOverlapLanes(entries) {
  if (!entries.length) return { items: [], laneCount: 1 };
  const sorted = [...entries].sort((a, b) => a.startMin - b.startMin || a.endMin - b.endMin || a.item.key.localeCompare(b.item.key));
  let maxLanes = 1;
  let idx = 0;
  while (idx < sorted.length) {
    let clusterEnd = sorted[idx].endMin;
    let endIdx = idx + 1;
    while (endIdx < sorted.length && sorted[endIdx].startMin < clusterEnd) {
      clusterEnd = Math.max(clusterEnd, sorted[endIdx].endMin);
      endIdx += 1;
    }
    const laneEnds = [];
    for (let j = idx; j < endIdx; j++) {
      const entry = sorted[j];
      let lane = laneEnds.findIndex(end => end <= entry.startMin);
      if (lane === -1) {
        lane = laneEnds.length;
        laneEnds.push(entry.endMin);
      } else {
        laneEnds[lane] = entry.endMin;
      }
      entry.lane = lane;
    }
    const clusterLanes = Math.max(1, laneEnds.length);
    maxLanes = Math.max(maxLanes, clusterLanes);
    for (let j = idx; j < endIdx; j++) {
      sorted[j].laneCount = clusterLanes;
    }
    idx = endIdx;
  }
  return { items: sorted, laneCount: maxLanes };
}

export function buildTimelineModel(rooms = [], scheduleItems = [], dateStr = '', zone = '', options = {}) {
  const { roomId = '' } = options;
  const roomFilter = roomId ? String(roomId) : '';
  const visibleRooms = rooms.filter(r => (roomFilter ? String(r.id) === roomFilter : r.active));
  const dayStartSec = resolveDayBoundarySec(dateStr, zone);
  const nextDateStr = dateStr ? addMinutesLocal(dateStr, '00:00', 1440)?.date ?? '' : '';
  const dayEndSec = resolveDayBoundarySec(nextDateStr, zone);

  if (dayStartSec === null || dayEndSec === null || dayEndSec <= dayStartSec) {
    return {
      date: dateStr,
      dayStartSec: null,
      dayEndSec: null,
      dayMinutes: 1440,
      startHour: 7,
      endHour: 20,
      displayStartMin: 420,
      displayEndMin: 1200,
      totalMinutes: 780,
      hours: [],
      slots: [],
      rows: visibleRooms.map(room => ({ room, items: [], laneCount: 1 })),
    };
  }

  const dayMinutes = Math.round((dayEndSec - dayStartSec) / 60);
  const dayHours = Math.ceil(dayMinutes / 60);
  const visibleRoomIds = new Set(visibleRooms.map(r => r.id));
  const rawByRoom = new Map(visibleRooms.map(r => [r.id, []]));

  let minStartMin = 7 * 60;
  let maxEndMin = Math.min(dayMinutes, 20 * 60);

  for (const item of scheduleItems) {
    if (item.canceled || item.skipped) continue;
    if (!visibleRoomIds.has(item.room_id)) continue;
    if (item.ends <= dayStartSec || item.starts >= dayEndSec) continue;

    const clampedStartSec = Math.max(item.starts, dayStartSec);
    const clampedEndSec = Math.min(item.ends, dayEndSec);
    const startMin = Math.max(0, Math.floor((clampedStartSec - dayStartSec) / 60));
    const endMin = Math.min(dayMinutes, Math.max(startMin + 1, Math.ceil((clampedEndSec - dayStartSec) / 60)));

    minStartMin = Math.min(minStartMin, startMin);
    maxEndMin = Math.max(maxEndMin, endMin);

    rawByRoom.get(item.room_id).push({
      item,
      startMin,
      endMin,
      clippedStart: item.starts < dayStartSec,
      clippedEnd: item.ends > dayEndSec,
      lane: 0,
      laneCount: 1,
    });
  }

  const startHour = Math.max(0, Math.floor(minStartMin / 60));
  const endHour = Math.min(dayHours, Math.max(startHour + 1, Math.ceil(maxEndMin / 60)));
  const displayStartMin = startHour * 60;
  const displayEndMin = endHour * 60;
  const totalMinutes = displayEndMin - displayStartMin;

  const hours = [];
  for (let h = startHour; h < endHour; h++) {
    const hSec = dayStartSec + h * 3600;
    const hLocal = localTime(hSec, zone);
    hours.push({
      hour: h,
      label: hLocal.slice(11, 16),
      offsetMin: h * 60 - displayStartMin,
    });
  }

  const slots = [];
  for (let m = displayStartMin; m < displayEndMin; m += 30) {
    const slotStartSec = dayStartSec + m * 60;
    const slotEndSec = Math.min(dayEndSec, slotStartSec + 1800);
    const sLocal = localTime(slotStartSec, zone);
    const eLocal = localTime(slotEndSec, zone);
    slots.push({
      startMin: m,
      endMin: Math.min(displayEndMin, m + 30),
      startDate: sLocal.slice(0, 10),
      startTime: sLocal.slice(11, 16),
      endDate: eLocal.slice(0, 10),
      endTime: eLocal.slice(11, 16),
      startsSec: slotStartSec,
      endsSec: slotEndSec,
    });
  }

  const rows = visibleRooms.map(room => {
    const assigned = assignOverlapLanes(rawByRoom.get(room.id) ?? []);
    return {
      room,
      items: assigned.items,
      laneCount: assigned.laneCount,
    };
  });

  return {
    date: dateStr,
    dayStartSec,
    dayEndSec,
    dayMinutes,
    startHour,
    endHour,
    displayStartMin,
    displayEndMin,
    totalMinutes,
    hours,
    slots,
    rows,
  };
}
