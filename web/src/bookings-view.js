import { localTime, addMinutesLocal } from './timezone.js';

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
      const haystack = `${item.title ?? ''}\n${item.organizer ?? ''}\n${roomName}`.toLowerCase();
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
