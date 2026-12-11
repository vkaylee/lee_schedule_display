import { strict as assert } from 'node:assert';
import { readFileSync } from 'node:fs';
import {
  normalizeBookings,
  canModifyBooking,
  organizerSuggestions,
  classifyBookingStatus,
  filterAndPartitionBookings,
  groupByLocalDate,
  relativeDateAnchors,
  formatDateHeading,
  countScheduleStatus,
  nextSeriesOccurrence,
  formatRecurrenceSummary,
  computeRoomAvailability,
  buildTimelineModel,
} from './bookings-view.js';
import { instant } from './timezone.js';

// Room names must remain readable in availability cards and timeline rows.
const bookingsSource = readFileSync(new URL('./Bookings.svelte', import.meta.url), 'utf8');
const roomsSource = readFileSync(new URL('./Rooms.svelte', import.meta.url), 'utf8');
const composerSource = readFileSync(new URL('./BookingComposer.svelte', import.meta.url), 'utf8');
assert.match(roomsSource, /<textarea\s+id="room-name"[^>]*bind:value=\{name\}/);
assert.match(composerSource, /<textarea\s+id="composer-title"[^>]*bind:value=\{title\}/);
for (const [file, selector] of [['widgets/RoomWidget.svelte', '.room-name'], ['widgets/StatusWidget.svelte', '.status-booking-title'], ['widgets/UpcomingWidget.svelte', '.upcoming-title']]) {
  const source = readFileSync(new URL(`./${file}`, import.meta.url), 'utf8');
  assert.match(source, /split\(\/\\r\\n\|\\r\|\\n\/\)/, `${selector} must split language lines`);
  assert.match(source, /class="language-segment"/, `${selector} must group language lines`);
}
for (const selector of ['.room-strip-name', '.tl-room-cell strong']) {
  const rule = bookingsSource.slice(bookingsSource.indexOf(`  ${selector} {`)).split('}')[0];
  assert.match(rule, /overflow-wrap: anywhere;/, `${selector} must wrap long names`);
  assert.doesNotMatch(rule, /text-overflow: ellipsis|white-space: nowrap|overflow: hidden/);
}

const now = 1796000000; // fixed epoch seconds
assert.equal(canModifyBooking({ ends: now - 1 }, now), false);
assert.equal(canModifyBooking({ ends: now }, now), false);
assert.equal(canModifyBooking({ ends: now + 1 }, now), true);
// Rescheduled occurrence eligibility follows its actual end, not its original start.
assert.equal(canModifyBooking({ original_starts: now + 3600, ends: now - 1 }, now), false);
assert.equal(canModifyBooking({ original_starts: now - 3600, ends: now + 1 }, now), true);

const bookings = [
  { id: 1, room_id: 10, title: 'Past Single', organizer: 'An', private: false, starts: now - 3600, ends: now - 1800, canceled: false, version: 1 },
  { id: 2, room_id: 10, title: 'Live Single', organizer: 'Binh', private: false, starts: now - 600, ends: now + 1200, canceled: false, version: 1 },
  { id: 3, room_id: 20, title: 'Future Single', organizer: 'Chi', private: true, starts: now + 7200, ends: now + 10800, canceled: false, version: 1 },
  { id: 4, room_id: 10, title: 'Canceled Single', organizer: 'Dung', private: false, starts: now + 3600, ends: now + 5400, canceled: true, version: 2, last_action: 'cancel', last_action_at: now - 100, last_actor_username: 'bob', last_actor_display_name: 'Bob B' },
];

const series = [
  {
    id: 100,
    room_id: 10,
    title: 'Weekly Sync',
    organizer: 'Team',
    private: false,
    canceled: false,
    occurrences: [
      { original_starts: now - 7200, starts: now - 7200, ends: now - 5400, room_id: 10, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: false, skipped: false, version: 1 },
      { original_starts: now - 300, starts: now - 300, ends: now + 900, room_id: 10, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: false, skipped: false, version: 1 },
      { original_starts: now + 1800, starts: now + 1800, ends: now + 3600, room_id: 20, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: false, skipped: false, version: 1 },
      { original_starts: now + 86400, starts: now + 86400, ends: now + 90000, room_id: 10, title: 'Weekly Sync', organizer: 'Team', private: false, canceled: true, skipped: true, version: 1 },
    ],
  },
  {
    id: 101,
    room_id: 20,
    title: 'Canceled Series',
    organizer: 'Lead',
    private: false,
    canceled: true,
    occurrences: [
      { original_starts: now + 4000, starts: now + 4000, ends: now + 5000, room_id: 20, title: 'Canceled Series', organizer: 'Lead', private: false, canceled: false, skipped: false, version: 1 },
    ],
  },
];

const items = normalizeBookings(bookings, series);
assert.equal(items.length, 9);
assert.deepEqual(organizerSuggestions(items, now), ['Team', 'An', 'Binh']);
assert.deepEqual(organizerSuggestions([
  { organizer: '  Alex  ', starts: now - 1 },
  { organizer: 'Alex', starts: now },
  { organizer: 'Binh', starts: now - 1 },
  { organizer: 'Future', starts: now + 1 },
  { organizer: 'Canceled', starts: now - 1, canceled: true },
  { organizer: 'Skipped', starts: now - 1, skipped: true },
  { organizer: '   ', starts: now - 1 },
], now), ['Alex', 'Binh']);

const rescheduledOcc = items.find(i => i.key === 'series:100:' + (now + 1800));
assert.equal(rescheduledOcc.rescheduled, true);

const canceledSingle = items.find(i => i.key === 'booking:4');
assert.equal(canceledSingle.last_action, 'cancel');
assert.equal(canceledSingle.last_actor_username, 'bob');

const canceledSeriesOcc = items.find(i => i.key === 'series:101:' + (now + 4000));
assert.equal(classifyBookingStatus(canceledSeriesOcc, now), 'inactive');

const partitioned = filterAndPartitionBookings(items, {
  nowSec: now,
  activeAlertKeys: new Set([`100:${now + 1800}`]),
});

// Live sorted by ends ascending: series occ (now+900) before single (now+1200)
assert.deepEqual(partitioned.live.map(i => i.key), [`series:100:${now - 300}`, 'booking:2']);
// Upcoming sorted by starts ascending: series occ (now+1800) before single (now+7200)
assert.deepEqual(partitioned.upcoming.map(i => i.key), [`series:100:${now + 1800}`, 'booking:3']);
assert.equal(partitioned.upcoming[0].conflicting, true);
assert.equal(partitioned.upcoming[1].conflicting, false);
// Past sorted by ends descending: single (now-1800) before series occ (now-5400)
assert.deepEqual(partitioned.past.map(i => i.key), ['booking:1', `series:100:${now - 7200}`]);
// Inactive contains canceled single, skipped occ, and occ under canceled series
assert.equal(partitioned.inactive.length, 3);

// Room filter + search query
const room20Filtered = filterAndPartitionBookings(items, {
  nowSec: now,
  roomId: '20',
  query: 'weekly',
});
assert.deepEqual(room20Filtered.upcoming.map(i => i.key), [`series:100:${now + 1800}`]);
assert.equal(room20Filtered.live.length, 0);

// Search by room name
const roomNames = new Map([[10, 'Boardroom Alpha'], [20, 'Huddle Beta']]);
const byRoomName = filterAndPartitionBookings(items, {
  nowSec: now,
  query: 'alpha',
  roomNamesById: roomNames,
});
assert.equal(byRoomName.live.length, 2);
assert.equal(byRoomName.upcoming.length, 0);

// Date grouping & anchors
const zone = 'Asia/Ho_Chi_Minh';
const anchors = relativeDateAnchors(now, zone);
assert.ok(/^\d{4}-\d{2}-\d{2}$/.test(anchors.today));
assert.notEqual(anchors.today, anchors.tomorrow);
assert.notEqual(anchors.today, anchors.yesterday);

const grouped = groupByLocalDate(partitioned.upcoming, zone);
assert.equal(grouped.length, 1);
assert.equal(grouped[0].items.length, 2);

const todayLabel = formatDateHeading(anchors.today, anchors, 'vi');
assert.equal(todayLabel.label, 'Hôm nay');
const tomorrowLabel = formatDateHeading(anchors.tomorrow, anchors, 'en');
assert.equal(tomorrowLabel.label, 'Tomorrow');

// Overview status counts include both single bookings and occurrences
const counts = countScheduleStatus(bookings, series, now);
assert.deepEqual(counts, { live: 2, upcoming: 2 });

// Canceled or skipped items overlapping nowSec surface in canceledLive without inflating live KPI
const withCanceledNow = normalizeBookings(
  [
    ...bookings,
    { id: 5, room_id: 10, title: 'Canceled Now Single', organizer: 'Eva', private: false, starts: now - 300, ends: now + 1500, canceled: true, version: 1 },
  ],
  [
    ...series,
    {
      id: 102,
      room_id: 10,
      title: 'Skipped Now Series',
      organizer: 'Team',
      private: false,
      canceled: false,
      occurrences: [
        { original_starts: now - 100, starts: now - 100, ends: now + 600, room_id: 10, title: 'Skipped Now Series', organizer: 'Team', private: false, canceled: true, skipped: true, version: 1 },
      ],
    },
  ]
);
const withCanceledNowPart = filterAndPartitionBookings(withCanceledNow, { nowSec: now });
assert.deepEqual(withCanceledNowPart.canceledLive.map(i => i.key), [`series:102:${now - 100}`, 'booking:5']);
assert.equal(withCanceledNowPart.live.length, 2);
assert.equal(withCanceledNowPart.inactive.length, 5);
assert.deepEqual(countScheduleStatus(
  [...bookings, { id: 5, room_id: 10, title: 'Canceled Now Single', organizer: 'Eva', private: false, starts: now - 300, ends: now + 1500, canceled: true, version: 1 }],
  series,
  now
), { live: 2, upcoming: 2 });

// Canceled and skipped entries appear only during their half-open time interval.
for (const flags of [{ canceled: true }, { skipped: true }, { canceled: true, skipped: true }]) {
  const item = { key: 'boundary', kind: 'single', room_id: 10, title: 'Boundary', starts: now, ends: now + 10, ...flags };
  for (const [time, visible] of [[now - 1, false], [now, true], [now + 9, true], [now + 10, false], [now + 11, false]]) {
    const result = filterAndPartitionBookings([item], { nowSec: time });
    assert.equal(result.canceledLive.length, Number(visible), `${JSON.stringify(flags)} at ${time - now}s`);
    assert.equal(result.inactive.length, 1);
    assert.equal(result.live.length + result.upcoming.length + result.past.length, 0);
  }
}

// Parent cancellation, occurrence cancellation, and skipping all retain inactive status.
const inactiveSeries = [
  { id: 200, canceled: true, occurrences: [{ original_starts: now - 30, starts: now - 20, ends: now + 20, room_id: 20, title: 'Parent canceled', organizer: 'Team' }] },
  { id: 201, canceled: false, occurrences: [{ original_starts: now - 30, starts: now - 20, ends: now + 20, room_id: 20, title: 'Occurrence canceled', organizer: 'Team', canceled: true }] },
  { id: 202, canceled: false, occurrences: [{ original_starts: now - 30, starts: now - 20, ends: now + 20, room_id: 20, title: 'Skipped', organizer: 'Team', skipped: true }] },
];
const inactiveItems = normalizeBookings([], inactiveSeries);
const inactiveResult = filterAndPartitionBookings(inactiveItems, { nowSec: now, activeAlertKeys: new Set(inactiveItems.map(i => `${i.seriesId}:${i.originalStarts}`)) });
assert.deepEqual(inactiveResult.canceledLive.map(i => i.key), inactiveItems.map(i => i.key));
assert.ok(inactiveResult.canceledLive.every(i => i.status === 'inactive'));
assert.deepEqual(countScheduleStatus([], inactiveSeries, now), { live: 0, upcoming: 0 });

// Filtering applies equally to canceled entries, including room-name search.
assert.equal(filterAndPartitionBookings(inactiveItems, { nowSec: now, roomId: '10' }).canceledLive.length, 0);
assert.equal(filterAndPartitionBookings(inactiveItems, { nowSec: now, roomId: '20', query: '  PARENT  ' }).canceledLive.length, 1);
assert.equal(filterAndPartitionBookings(inactiveItems, { nowSec: now, query: 'team' }).canceledLive.length, 3);
assert.equal(filterAndPartitionBookings(inactiveItems, { nowSec: now, query: 'huddle', roomNamesById: new Map([[20, 'Huddle Beta']]) }).canceledLive.length, 3);
assert.equal(filterAndPartitionBookings(inactiveItems, { nowSec: now, query: 'missing' }).inactive.length, 0);

// Canceled entries sort by end, then start, then key, without mutating input order.
const ordered = [
  { key: 'z', starts: now - 5, ends: now + 20 },
  { key: 'b', starts: now - 5, ends: now + 10 },
  { key: 'a', starts: now - 5, ends: now + 10 },
  { key: 'early', starts: now - 10, ends: now + 10 },
].map(item => ({ ...item, kind: 'single', canceled: true }));
assert.deepEqual(filterAndPartitionBookings(ordered, { nowSec: now }).canceledLive.map(i => i.key), ['early', 'a', 'b', 'z']);
assert.deepEqual(ordered.map(i => i.key), ['z', 'b', 'a', 'early']);
assert.deepEqual(filterAndPartitionBookings([], { nowSec: now }), { live: [], canceledLive: [], upcoming: [], past: [], inactive: [] });

// Next occurrence skips past & canceled occurrences
const nextOcc = nextSeriesOccurrence(series[0], now);
assert.equal(nextOcc.original_starts, now - 300); // ends > now so includes ongoing or upcoming
assert.equal(nextSeriesOccurrence(series[1], now), null);

// Recurrence natural-language summary
assert.equal(
  formatRecurrenceSummary({ frequency: 2, interval: 1, weekdays: [3, 1], endMode: 'count', count: 5 }, 'vi'),
  'Hàng tuần (T2, T4) · 5 buổi'
);
assert.equal(
  formatRecurrenceSummary({ frequency: 1, interval: 2, endMode: 'until', until: '2026-12-31' }, 'en'),
  'Every 2 days · through 2026-12-31'
);
assert.equal(
  formatRecurrenceSummary({ frequency: 3, interval: 1, monthMode: 'nth', nth: -1, nthWeekday: 5, endMode: 'infinite' }, 'zh-CN'),
  '每月 (最后一个 周五) · 无结束日期'
);

// Room availability & quickRange
const tzDate = '2026-11-30';
const t0905 = instant(`${tzDate}T09:05`, zone);
const t0900 = instant(`${tzDate}T09:00`, zone);
const t0930 = instant(`${tzDate}T09:30`, zone);
const t0935 = instant(`${tzDate}T09:35`, zone);
const t0950 = instant(`${tzDate}T09:50`, zone);
const t1000 = instant(`${tzDate}T10:00`, zone);
const t1015 = instant(`${tzDate}T10:15`, zone);
const t1025 = instant(`${tzDate}T10:25`, zone);
const t1100 = instant(`${tzDate}T11:00`, zone);

const availRooms = [
  { id: 1, name: 'Boardroom', active: true },
  { id: 2, name: 'Focus Room', active: true },
  { id: 3, name: 'Small Pod', active: true },
  { id: 4, name: 'Archived', active: false },
];
const availItems = normalizeBookings(
  [
    // Room 1: busy 09:00-09:30, then 09:35-09:50 (only 5m gap after 09:30, so quickRange skips 09:30..09:35 and suggests 09:50-10:20)
    { id: 11, room_id: 1, title: 'Standup', organizer: 'An', private: false, starts: t0900, ends: t0930, canceled: false, version: 1 },
    { id: 12, room_id: 1, title: 'Sync', organizer: 'Binh', private: false, starts: t0935, ends: t0950, canceled: false, version: 1 },
    // Room 2: free at 09:05 (next 15m = 09:15), next booking at 09:35 -> 20m gap -> shrinks quickRange to 09:15-09:35
    { id: 13, room_id: 2, title: 'Review', organizer: 'Chi', private: false, starts: t0935, ends: t1000, canceled: false, version: 1 },
    // Room 3: free at 09:05 (next 15m = 09:15), booking at 09:25-10:15 (10m gap < 15m -> skips and suggests 10:15-10:45), plus canceled booking at 10:25-11:00 ignored
    { id: 14, room_id: 3, title: 'Short Block', organizer: 'Dung', private: false, starts: instant(`${tzDate}T09:25`, zone), ends: t1015, canceled: false, version: 1 },
    { id: 15, room_id: 3, title: 'Canceled Later', organizer: 'Eva', private: false, starts: t1025, ends: t1100, canceled: true, version: 1 },
  ],
  []
);

const avail = computeRoomAvailability(availRooms, availItems, t0905, zone);
assert.equal(avail.length, 3); // Archived inactive room excluded
assert.equal(avail[0].room.id, 1);
assert.equal(avail[0].status, 'busy');
assert.equal(avail[0].current.id, 11);
assert.equal(avail[0].quickRange.startTime, '09:50');
assert.equal(avail[0].quickRange.endTime, '10:20');
assert.equal(avail[0].quickRange.durationMinutes, 30);

assert.equal(avail[1].room.id, 2);
assert.equal(avail[1].status, 'free');
assert.equal(avail[1].freeUntil, t0935);
assert.equal(avail[1].quickRange.startTime, '09:15');
assert.equal(avail[1].quickRange.endTime, '09:35');
assert.equal(avail[1].quickRange.durationMinutes, 20);

assert.equal(avail[2].room.id, 3);
assert.equal(avail[2].status, 'free');
assert.equal(avail[2].quickRange.startTime, '10:15');
assert.equal(avail[2].quickRange.endTime, '10:45');
assert.equal(avail[2].quickRange.durationMinutes, 30);

// Timeline model: clamping overnight, hour expansion, overlap lanes
const prevNight = instant('2026-11-29T22:00', zone);
const morningEnd = instant(`${tzDate}T06:30`, zone);
const lateStart = instant(`${tzDate}T19:30`, zone);
const lateEnd = instant(`${tzDate}T21:30`, zone);
const tlItems = normalizeBookings(
  [
    // Overnight into 06:30 -> expands startHour to 0 (clamped at 00:00)
    { id: 21, room_id: 1, title: 'Maintenance', organizer: 'Ops', private: false, starts: prevNight, ends: morningEnd, canceled: false, version: 1 },
    // Overlapping pair in Room 2: 09:00-10:00 and 09:30-10:30 -> 2 lanes
    { id: 22, room_id: 2, title: 'Design A', organizer: 'An', private: false, starts: t0900, ends: t1000, canceled: false, version: 1 },
    { id: 23, room_id: 2, title: 'Design B', organizer: 'Binh', private: false, starts: t0930, ends: instant(`${tzDate}T10:30`, zone), canceled: false, version: 1 },
    // Non-overlapping later in Room 2: 19:30-21:30 -> 1 lane, expands endHour to 22
    { id: 24, room_id: 2, title: 'Evening', organizer: 'Chi', private: false, starts: lateStart, ends: lateEnd, canceled: false, version: 1 },
    // Canceled excluded
    { id: 25, room_id: 2, title: 'Canceled', organizer: 'Dung', private: false, starts: t0900, ends: t1000, canceled: true, version: 1 },
  ],
  []
);

const tlDefault = buildTimelineModel(availRooms, tlItems.filter(i => i.id !== 21 && i.id !== 24), tzDate, zone);
assert.equal(tlDefault.startHour, 7);
assert.equal(tlDefault.endHour, 20);
assert.equal(tlDefault.rows.length, 3);
const room2Default = tlDefault.rows.find(r => r.room.id === 2);
assert.equal(room2Default.items.length, 2);
assert.equal(room2Default.laneCount, 2);
assert.equal(room2Default.items[0].lane, 0);
assert.equal(room2Default.items[1].lane, 1);

const tlExpanded = buildTimelineModel(availRooms, tlItems, tzDate, zone);
assert.equal(tlExpanded.startHour, 0);
assert.equal(tlExpanded.endHour, 22);
const room1Expanded = tlExpanded.rows.find(r => r.room.id === 1);
assert.equal(room1Expanded.items.length, 1);
assert.equal(room1Expanded.items[0].startMin, 0);
assert.equal(room1Expanded.items[0].endMin, 390);
assert.equal(room1Expanded.items[0].clippedStart, true);
assert.equal(room1Expanded.items[0].clippedEnd, false);
const room2Expanded = tlExpanded.rows.find(r => r.room.id === 2);
const eveningBlock = room2Expanded.items.find(i => i.item.id === 24);
assert.equal(eveningBlock.lane, 0);
assert.equal(eveningBlock.laneCount, 1);

const creatorItems = normalizeBookings(
  [{ id: 30, room_id: 1, title: 'Guest Talk', organizer: 'Speaker X', created_by_username: 'jdoe', created_by_display_name: 'Jane Doe', private: false, starts: t0930, ends: t1000, canceled: false, version: 1 }],
  [{ id: 31, room_id: 1, canceled: false, created_by_username: 'asmith', created_by_display_name: 'Alice Smith', occurrences: [{ original_starts: t1015, starts: t1015, ends: t1100, canceled: false, skipped: false, room_id: 1, title: 'Series Talk', organizer: 'Speaker Y', private: false }] }]
);
assert.equal(creatorItems[0].created_by_display_name, 'Jane Doe');
assert.equal(creatorItems[1].created_by_username, 'asmith');
assert.equal(filterAndPartitionBookings(creatorItems, { nowSec: t0900, query: 'jane doe' }).upcoming.length, 1);
assert.equal(filterAndPartitionBookings(creatorItems, { nowSec: t0900, query: 'asmith' }).upcoming.length, 1);

