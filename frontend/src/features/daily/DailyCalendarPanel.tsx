import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  CalendarDays,
  ChevronLeft,
  ChevronRight,
  MapPin,
  Plus,
  Search,
  Trash2,
  X,
} from 'lucide-react';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { CalendarColorName, ScheduleEvent } from '../../types/memory';

type CalendarFilterTab = 'all' | 'events' | 'meetings' | 'tasks';
type CalendarViewMode = 'day' | 'week' | 'month';
type EventTone = 'mint' | 'sky' | 'indigo' | 'amber' | 'rose';

interface PositionedEvent {
  id: string;
  title: string;
  timeRange: string;
  dateNum: number;
  startHour: number;
  durationHours: number;
  category: 'events' | 'meetings' | 'tasks';
  tone: EventTone;
  location?: string;
  isUserEvent?: boolean;
}

interface DayCell {
  num: number;
  weekdayShort: string;
  inMonth: boolean;
  isToday: boolean;
  isSelected: boolean;
  events: PositionedEvent[];
}

const TODAY_YEAR = 2026;
const TODAY_MONTH = 11; // December (0-based)
const TODAY_DATE = 6; // Mock calendar treats Saturday, Dec 6 as today
const DAYS_IN_MONTH = 31;
const MONTH_NAMES = [
  'January',
  'February',
  'March',
  'April',
  'May',
  'June',
  'July',
  'August',
  'September',
  'October',
  'November',
  'December',
];
const MONTH_SHORT = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'May',
  'Jun',
  'Jul',
  'Aug',
  'Sep',
  'Oct',
  'Nov',
  'Dec',
];
const HOURS = [8, 9, 10, 11, 12, 13, 14, 15, 16, 17];
const HOUR_HEIGHT = 44;
const FIRST_HOUR = HOURS[0];

const WEEKDAY_SHORT = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
const WEEKDAY_LONG = [
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
  'Sunday',
];

const DAY_KEY_TO_DATE: Record<string, number> = {
  mon: 1,
  tue: 2,
  wed: 3,
  thu: 4,
  fri: 5,
  sat: 6,
  sun: 7,
};

const TONE_STYLES: Record<
  EventTone,
  { surface: string; dot: string; ink: string }
> = {
  mint: {
    surface: 'bg-[#EAF2E6] hover:bg-[#E2EDDD]',
    dot: 'bg-[#4F7A5B]',
    ink: 'text-[#24422F]',
  },
  sky: {
    surface: 'bg-[#E9F1EF] hover:bg-[#E1ECE9]',
    dot: 'bg-[#4F7C71]',
    ink: 'text-[#23423C]',
  },
  indigo: {
    surface: 'bg-[#EFEDF7] hover:bg-[#E7E4F2]',
    dot: 'bg-[#6D63A8]',
    ink: 'text-[#3F3A5C]',
  },
  amber: {
    surface: 'bg-[#F7F0E1] hover:bg-[#F2E8D3]',
    dot: 'bg-[#B98535]',
    ink: 'text-[#6B4E1F]',
  },
  rose: {
    surface: 'bg-[#F9ECEA] hover:bg-[#F4E2DF]',
    dot: 'bg-[#B8605A]',
    ink: 'text-[#7C3A34]',
  },
};

const FILTER_TABS: { id: CalendarFilterTab; label: string }[] = [
  { id: 'all', label: 'All' },
  { id: 'events', label: 'Events' },
  { id: 'meetings', label: 'Meetings' },
  { id: 'tasks', label: 'Tasks' },
];

const COLOR_SWATCHES: {
  id: CalendarColorName;
  label: string;
  className: string;
}[] = [
  { id: 'green', label: 'Sage', className: 'bg-[#5C8466]' },
  { id: 'blue', label: 'Teal', className: 'bg-[#5E8A80]' },
  { id: 'purple', label: 'Iris', className: 'bg-[#7A74A8]' },
  { id: 'orange', label: 'Amber', className: 'bg-[#C28A3C]' },
  { id: 'red', label: 'Rose', className: 'bg-[#B8605A]' },
];

const REFERENCE_WEEK_EVENTS: PositionedEvent[] = [
  {
    id: 'ref-1',
    title: 'Weekly Priority Planning',
    timeRange: '8 AM – 9 AM',
    dateNum: 1,
    startHour: 8,
    durationHours: 1,
    category: 'tasks',
    tone: 'indigo',
  },
  {
    id: 'ref-2',
    title: 'Design & Architecture Sync',
    timeRange: '9 AM – 10:30 AM',
    dateNum: 1,
    startHour: 9,
    durationHours: 1.5,
    category: 'meetings',
    tone: 'sky',
  },
  {
    id: 'ref-3',
    title: 'CS 402 Project Review',
    timeRange: '10 AM – 11 AM',
    dateNum: 3,
    startHour: 10,
    durationHours: 1,
    category: 'meetings',
    tone: 'indigo',
  },
  {
    id: 'ref-4',
    title: 'Lunch & Errands Walk',
    timeRange: '12 PM – 1 PM',
    dateNum: 3,
    startHour: 12,
    durationHours: 1,
    category: 'events',
    tone: 'mint',
  },
  {
    id: 'ref-5',
    title: 'Deep Focus: Thesis & Docs',
    timeRange: '9 AM – 10 AM',
    dateNum: 4,
    startHour: 9,
    durationHours: 1,
    category: 'events',
    tone: 'indigo',
  },
  {
    id: 'ref-6',
    title: 'Team Stand-up Meeting',
    timeRange: '8:30 AM – 9:30 AM',
    dateNum: 5,
    startHour: 8.5,
    durationHours: 1,
    category: 'meetings',
    tone: 'sky',
  },
  {
    id: 'ref-7',
    title: 'Industry Webinar / Workshop',
    timeRange: '1 PM – 2 PM',
    dateNum: 5,
    startHour: 13,
    durationHours: 1,
    category: 'events',
    tone: 'mint',
  },
  {
    id: 'ref-8',
    title: 'Weekly Review & Groceries',
    timeRange: '10 AM – 11 AM',
    dateNum: 7,
    startHour: 10,
    durationHours: 1,
    category: 'tasks',
    tone: 'mint',
  },
];

function formatHourLabel(hour: number): string {
  if (hour === 12) return '12 PM';
  if (hour > 12) return `${hour - 12} PM`;
  return `${hour} AM`;
}

function clampDay(day: number): number {
  return Math.max(1, Math.min(DAYS_IN_MONTH, day));
}

function parseClockTime(value: string): number | null {
  const match = value.match(/(\d{1,2})(?::(\d{2}))?\s*(AM|PM)/i);
  if (!match) return null;
  let hr = parseInt(match[1], 10);
  const min = match[2] ? parseInt(match[2], 10) : 0;
  const period = match[3].toUpperCase();
  if (period === 'PM' && hr !== 12) hr += 12;
  if (period === 'AM' && hr === 12) hr = 0;
  return hr + min / 60;
}

function parseStartHour(timeRange: string): number {
  const parsed = parseClockTime(splitTimeRange(timeRange)[0]);
  if (parsed == null) return 9;
  return Math.max(FIRST_HOUR, Math.min(FIRST_HOUR + 8.75, parsed));
}

function parseDurationHours(timeRange: string): number {
  const [startLabel, endLabel] = splitTimeRange(timeRange);
  const start = parseClockTime(startLabel);
  const end = parseClockTime(endLabel);
  if (start == null || end == null) return 1;
  let duration = end - start;
  if (duration <= 0) duration += 24;
  return Math.max(0.25, Math.min(6, duration));
}

function resolveEventDate(dayLabel: string): number {
  const lower = dayLabel.toLowerCase();
  if (lower.includes('tomorrow')) return clampDay(TODAY_DATE + 1);
  if (lower.includes('today')) return TODAY_DATE;

  const explicit = lower.match(/dec[a-z]*\s*(\d{1,2})/);
  if (explicit) return clampDay(parseInt(explicit[1], 10));

  const bareNumber = lower.match(/\b(\d{1,2})\b/);
  if (bareNumber) return clampDay(parseInt(bareNumber[1], 10));

  const isNext = lower.includes('next');
  const key = Object.keys(DAY_KEY_TO_DATE).find((dayKey) =>
    lower.includes(dayKey)
  );
  if (key) return clampDay(DAY_KEY_TO_DATE[key] + (isNext ? 7 : 0));

  return TODAY_DATE;
}

function mapColorToTone(color?: CalendarColorName): EventTone {
  if (color === 'green') return 'mint';
  if (color === 'blue') return 'sky';
  if (color === 'purple') return 'indigo';
  if (color === 'red') return 'rose';
  return 'amber';
}

function splitTimeRange(timeRange: string): [string, string] {
  const parts = timeRange.split('–').map((part) => part.trim());
  return [parts[0] ?? timeRange, parts[1] ?? ''];
}

function compactStartTime(timeRange: string): string {
  return splitTimeRange(timeRange)[0].replace(':00', '');
}

function eventWord(count: number): string {
  return count === 1 ? 'event' : 'events';
}

export const DailyCalendarPanel: React.FC = () => {
  const { scheduleEvents, addScheduleEvent, deleteScheduleEvent } = useWorkspace();

  const [filterTab, setFilterTab] = useState<CalendarFilterTab>('all');
  const [viewMode, setViewMode] = useState<CalendarViewMode>('week');
  const [searchQuery, setSearchQuery] = useState('');
  const [showAdd, setShowAdd] = useState(false);
  const [visibleMonth, setVisibleMonth] = useState({
    year: TODAY_YEAR,
    month: TODAY_MONTH,
  });
  const [selectedDay, setSelectedDay] = useState(TODAY_DATE);
  const [revealHour, setRevealHour] = useState<number | null>(null);
  const weekScrollRef = useRef<HTMLDivElement | null>(null);

  const [title, setTitle] = useState('');
  const [dayLabel, setDayLabel] = useState('Today');
  const [timeRange, setTimeRange] = useState('03:00 PM – 04:00 PM');
  const [color, setColor] = useState<CalendarColorName>('green');

  const allEvents = useMemo<PositionedEvent[]>(() => {
    const userPositioned: PositionedEvent[] = scheduleEvents.map(
      (ev: ScheduleEvent) => ({
        id: ev.id,
        title: ev.title,
        timeRange: ev.timeRange,
        dateNum: resolveEventDate(ev.dayLabel),
        startHour: parseStartHour(ev.timeRange),
        durationHours: parseDurationHours(ev.timeRange),
        category: ev.location?.toLowerCase().includes('meet')
          ? 'meetings'
          : 'events',
        tone: mapColorToTone(ev.color),
        location: ev.location,
        isUserEvent: true,
      })
    );

    return [...userPositioned, ...REFERENCE_WEEK_EVENTS];
  }, [scheduleEvents]);

  const filteredEvents = useMemo(() => {
    return allEvents.filter((ev) => {
      if (filterTab !== 'all' && ev.category !== filterTab) return false;
      if (searchQuery.trim()) {
        const q = searchQuery.toLowerCase();
        return (
          ev.title.toLowerCase().includes(q) ||
          (ev.location?.toLowerCase().includes(q) ?? false)
        );
      }
      return true;
    });
  }, [allEvents, filterTab, searchQuery]);

  const visibleYear = visibleMonth.year;
  const visibleMonthIndex = visibleMonth.month;
  const daysInMonth = new Date(
    visibleYear,
    visibleMonthIndex + 1,
    0
  ).getDate();
  const monthName = MONTH_NAMES[visibleMonthIndex];
  const monthShort = MONTH_SHORT[visibleMonthIndex];
  const isReferenceMonth =
    visibleYear === TODAY_YEAR && visibleMonthIndex === TODAY_MONTH;
  const eventsForVisibleMonth = isReferenceMonth ? filteredEvents : [];

  const weekStart = Math.floor((selectedDay - 1) / 7) * 7 + 1;
  const weekEnd = Math.min(weekStart + 6, daysInMonth);
  const weekEvents = eventsForVisibleMonth.filter(
    (ev) => ev.dateNum >= weekStart && ev.dateNum <= weekEnd
  );
  const dayEvents = eventsForVisibleMonth
    .filter((ev) => ev.dateNum === selectedDay)
    .sort((a, b) => a.startHour - b.startHour);
  const monthEvents = eventsForVisibleMonth.filter(
    (ev) => ev.dateNum <= daysInMonth
  );

  const weekDays: DayCell[] = Array.from({ length: 7 }, (_, idx) => {
    const num = weekStart + idx;
    const inMonth = num <= daysInMonth;
    return {
      num,
      weekdayShort: WEEKDAY_SHORT[idx],
      inMonth,
      isToday: inMonth && isReferenceMonth && num === TODAY_DATE,
      isSelected: inMonth && num === selectedDay,
      events: inMonth
        ? eventsForVisibleMonth.filter((ev) => ev.dateNum === num)
        : [],
    };
  });

  const isSelectedToday = isReferenceMonth && selectedDay === TODAY_DATE;
  const selectedDayLabel = `${WEEKDAY_LONG[(selectedDay - 1) % 7]}, ${monthName} ${selectedDay}`;

  const summary =
    viewMode === 'day'
      ? `${isSelectedToday ? 'Today · ' : ''}${dayEvents.length} ${eventWord(
          dayEvents.length
        )}`
      : viewMode === 'month'
      ? `${monthName} · ${monthEvents.length} ${eventWord(monthEvents.length)}`
      : `${monthShort} ${weekStart} – ${weekEnd} · ${weekEvents.length} ${eventWord(
          weekEvents.length
        )}`;

  const visibleCount =
    viewMode === 'day'
      ? dayEvents.length
      : viewMode === 'month'
      ? monthEvents.length
      : weekEvents.length;
  const compactSummary = `${
    viewMode === 'day' && isSelectedToday ? 'Today · ' : ''
  }${visibleCount} ${eventWord(visibleCount)}`;

  const canGoPrev =
    viewMode === 'month'
      ? true
      : viewMode === 'day'
      ? selectedDay > 1
      : weekStart > 1;
  const canGoNext =
    viewMode === 'month'
      ? true
      : viewMode === 'day'
      ? selectedDay < daysInMonth
      : weekStart + 7 <= daysInMonth;

  const stepBack = () => {
    setSelectedDay((prev) =>
      Math.max(
        1,
        Math.min(daysInMonth, viewMode === 'day' ? prev - 1 : prev - 7)
      )
    );
  };

  const stepForward = () => {
    setSelectedDay((prev) =>
      Math.max(
        1,
        Math.min(daysInMonth, viewMode === 'day' ? prev + 1 : prev + 7)
      )
    );
  };

  const changeMonth = (delta: number) => {
    const next = new Date(visibleYear, visibleMonthIndex + delta, 1);
    const nextDays = new Date(
      next.getFullYear(),
      next.getMonth() + 1,
      0
    ).getDate();
    setVisibleMonth({ year: next.getFullYear(), month: next.getMonth() });
    setSelectedDay((day) => Math.min(day, nextDays));
  };

  const goPrev = () => {
    if (viewMode === 'month') {
      changeMonth(-1);
    } else {
      stepBack();
    }
  };

  const goNext = () => {
    if (viewMode === 'month') {
      changeMonth(1);
    } else {
      stepForward();
    }
  };

  const goToday = () => {
    setVisibleMonth({ year: TODAY_YEAR, month: TODAY_MONTH });
    setSelectedDay(TODAY_DATE);
  };

  const openAddForm = () => {
    setDayLabel(isSelectedToday ? 'Today' : `${monthShort} ${selectedDay}`);
    setShowAdd(true);
  };

  const handleToggleAdd = () => {
    if (showAdd) {
      setShowAdd(false);
    } else {
      openAddForm();
    }
  };

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    const targetDate = resolveEventDate(dayLabel);
    addScheduleEvent({
      title,
      dayLabel,
      timeRange,
      calendarName: 'Personal Schedule',
      color,
    });
    setSelectedDay(targetDate);
    setRevealHour(parseStartHour(timeRange));
    setTitle('');
    setShowAdd(false);
  };

  useEffect(() => {
    if (revealHour == null) return;
    if (viewMode !== 'week') {
      setRevealHour(null);
      return;
    }
    const scroller = weekScrollRef.current;
    if (!scroller) return;

    const stripHeight =
      (scroller.querySelector('[data-week-strip]') as HTMLElement | null)
        ?.offsetHeight ?? 0;
    const visibleHeight = scroller.clientHeight - stripHeight;
    const eventTop =
      stripHeight + (revealHour - FIRST_HOUR) * HOUR_HEIGHT;

    const alreadyVisible =
      eventTop >= scroller.scrollTop + stripHeight &&
      eventTop + 44 <= scroller.scrollTop + scroller.clientHeight;

    if (!alreadyVisible) {
      const target = Math.max(
        0,
        eventTop - stripHeight - visibleHeight * 0.4
      );
      scroller.scrollTo({ top: target, behavior: 'smooth' });
    }

    setRevealHour(null);
  }, [revealHour, viewMode]);

  const handleMonthDayClick = (dayNum: number) => {
    setSelectedDay(dayNum);
    setViewMode('day');
  };

  const renderFilterChips = () => (
    <div className="flex items-center gap-1">
      {FILTER_TABS.map((tab) => {
        const active = filterTab === tab.id;
        return (
          <button
            key={tab.id}
            type="button"
            onClick={() => setFilterTab(tab.id)}
            aria-pressed={active}
            className={`h-6 rounded-full px-2 text-[10.5px] font-semibold transition-colors duration-150 cursor-pointer sm:px-2.5 ${
              active
                ? 'bg-[#E3EFE4] text-[#1E3B2B]'
                : 'text-[#6B7A70] hover:bg-[#F1F4EE] hover:text-[#18231C]'
            }`}
          >
            {tab.label}
          </button>
        );
      })}
    </div>
  );

  const renderViewSwitch = () => (
    <div className="inline-flex shrink-0 rounded-[9px] border border-[#E5E9E0] bg-[#F5F6F2] p-0.5">
      {(['day', 'week', 'month'] as const).map((mode) => {
        const active = viewMode === mode;
        return (
          <button
            key={mode}
            type="button"
            onClick={() => setViewMode(mode)}
            aria-pressed={active}
            className={`h-6 rounded-[7px] px-2 text-[10px] font-semibold capitalize transition-all duration-150 cursor-pointer ${
              active
                ? 'bg-white text-[#18231C] shadow-[0_1px_3px_rgba(24,35,28,0.08)]'
                : 'text-[#6B7A70] hover:text-[#18231C]'
            }`}
          >
            {mode}
          </button>
        );
      })}
    </div>
  );

  const renderWeekStrip = () => (
    <div className="grid grid-cols-[44px_repeat(7,minmax(0,1fr))] border-y border-[#18231C]/[0.07] bg-[#FBFCF8]">
      <div className="border-r border-[#18231C]/[0.04]" />
      {weekDays.map((day, idx) => (
        <button
          key={day.num}
          type="button"
          disabled={!day.inMonth}
          onClick={() => setSelectedDay(day.num)}
          aria-label={`Select ${WEEKDAY_LONG[idx]}, ${monthName} ${day.num}`}
          aria-current={day.isToday ? 'date' : undefined}
          className={`group flex min-w-0 flex-col items-center justify-center gap-0.5 border-r border-[#18231C]/[0.04] py-1.5 transition-colors last:border-r-0 ${
            day.inMonth
              ? 'cursor-pointer hover:bg-white/70'
              : 'cursor-default opacity-40'
          }`}
        >
          <span className="text-[8.5px] font-semibold uppercase tracking-[0.08em] text-[#6B7A70]">
            {day.weekdayShort}
          </span>
          <span
            className={`flex h-7 w-7 items-center justify-center rounded-full text-[12px] font-semibold tabular-nums transition-colors ${
              day.isToday
                ? 'bg-[#1E3B2B] text-white shadow-[0_2px_6px_rgba(30,59,43,0.25)]'
                : day.isSelected
                ? 'bg-[#E3EFE4] text-[#1E3B2B]'
                : 'text-[#18231C] group-hover:bg-white'
            }`}
          >
            {day.num}
          </span>
          <span className="flex h-1.5 items-center justify-center gap-0.5">
            {day.events.slice(0, 3).map((ev) => (
              <span
                key={ev.id}
                className={`h-1 w-1 rounded-full ${TONE_STYLES[ev.tone].dot}`}
              />
            ))}
          </span>
        </button>
      ))}
    </div>
  );

  const renderWeekGrid = () => (
    <div
      ref={weekScrollRef}
      className="me2-scroll h-[350px] overflow-auto xl:h-[394px]"
      data-calendar-scroll
    >
      <div className="min-w-[460px]">
        <div className="sticky top-0 z-30" data-week-strip>
          {renderWeekStrip()}
        </div>
        <div
          className="relative grid grid-cols-[44px_repeat(7,minmax(0,1fr))]"
          style={{ height: `${HOURS.length * HOUR_HEIGHT}px` }}
        >
          {/* Time axis */}
          <div className="border-r border-[#F0F2EC] bg-[#FCFDFA]">
            {HOURS.map((hr) => (
              <div
                key={hr}
                className="flex items-start justify-end pr-1.5 pt-0.5 text-[9px] font-medium tabular-nums text-[#6B7A70]"
                style={{ height: `${HOUR_HEIGHT}px` }}
              >
                {formatHourLabel(hr)}
              </div>
            ))}
          </div>

          {/* Day columns */}
          {weekDays.map((day) => {
            const isToday = day.isToday;
            return (
              <div
                key={day.num}
                className={`relative border-r border-[#F1F3ED] last:border-r-0 ${
                  isToday ? 'bg-[#F8FAF4]' : 'bg-white'
                }`}
              >
                {HOURS.map((hr) => (
                  <div
                    key={hr}
                    className="border-b border-[#F3F5EF] last:border-b-0"
                    style={{ height: `${HOUR_HEIGHT}px` }}
                  />
                ))}

                {isToday && (
                  <div
                    className="pointer-events-none absolute right-0 left-0 z-20 flex items-center"
                    style={{
                      top: `${(11.4 - FIRST_HOUR) * HOUR_HEIGHT}px`,
                    }}
                  >
                    <span className="-ml-1 h-1.5 w-1.5 rounded-full bg-[#1E3B2B]" />
                    <div className="h-px flex-1 bg-[#1E3B2B]/35" />
                  </div>
                )}

                {day.events.map((ev) => {
                  const topPx = (ev.startHour - FIRST_HOUR) * HOUR_HEIGHT + 2;
                  const heightPx = Math.max(
                    30,
                    ev.durationHours * HOUR_HEIGHT - 4
                  );
                  const tone = TONE_STYLES[ev.tone];

                  return (
                    <div
                      key={ev.id}
                      style={{ top: `${topPx}px`, height: `${heightPx}px` }}
                      title={ev.title}
                      className={`group absolute right-[3px] left-[3px] z-10 flex flex-col overflow-hidden rounded-[9px] px-1.5 py-1 transition-all duration-150 hover:z-20 hover:shadow-[0_4px_12px_rgba(24,35,28,0.12)] ${tone.surface} ${tone.ink}`}
                    >
                      <div
                        className={`flex items-center gap-1 text-[8.5px] font-semibold leading-none ${
                          ev.isUserEvent ? 'pr-2.5' : ''
                        }`}
                      >
                        <span
                          className={`h-1 w-1 shrink-0 rounded-full ${tone.dot}`}
                          aria-hidden="true"
                        />
                        <span className="truncate tabular-nums">
                          {compactStartTime(ev.timeRange)}
                        </span>
                      </div>

                      <p
                        className={`mt-0.5 text-[10px] font-semibold leading-[1.15] ${
                          heightPx < 48 ? 'line-clamp-1' : 'line-clamp-2'
                        }`}
                      >
                        {ev.title}
                      </p>

                      {heightPx >= 64 && ev.location && (
                        <p className="mt-0.5 truncate text-[8.5px] font-medium opacity-75">
                          {ev.location}
                        </p>
                      )}

                      {ev.isUserEvent && (
                        <button
                          type="button"
                          onClick={() => deleteScheduleEvent(ev.id)}
                          aria-label={`Remove ${ev.title}`}
                          className="absolute top-0.5 right-0.5 inline-flex h-3.5 w-3.5 items-center justify-center rounded-[4px] text-current opacity-0 transition-opacity hover:bg-white/70 group-hover:opacity-100 cursor-pointer"
                        >
                          <Trash2 className="h-2.5 w-2.5" />
                        </button>
                      )}
                    </div>
                  );
                })}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );

  const renderDayView = () => (
    <div className="me2-scroll flex min-h-0 flex-1 flex-col overflow-y-auto px-4 py-3">
      <div className="flex items-end justify-between gap-2">
        <div>
          <h3 className="text-[14px] font-bold tracking-tight text-[#18231C]">
            {selectedDayLabel}
          </h3>
          <p className="mt-0.5 text-[10.5px] font-medium text-[#6B7A70]">
            {isSelectedToday ? 'Today · ' : ''}
            {dayEvents.length} {eventWord(dayEvents.length)} scheduled
          </p>
        </div>
        {isSelectedToday && (
          <span className="rounded-full bg-[#E3EFE4] px-2 py-0.5 text-[9.5px] font-semibold text-[#1E3B2B]">
            Today
          </span>
        )}
      </div>

      {dayEvents.length === 0 ? (
        <div className="mt-3 flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-[#DDE5D7] bg-[#FAFBF7] px-4 py-7 text-center">
          <CalendarDays
            className="h-5 w-5 text-[#8A968D]"
            aria-hidden="true"
          />
          <p className="mt-2 text-[12px] font-semibold text-[#18231C]">
            {searchQuery.trim()
              ? 'No events match your search'
              : 'Nothing scheduled yet'}
          </p>
          <p className="mt-0.5 text-[10.5px] text-[#6B7A70]">
            {searchQuery.trim()
              ? 'Try another title, place, or filter.'
              : 'Keep the day open or add a plan.'}
          </p>
          {!searchQuery.trim() && (
            <Button
              variant="secondary"
              size="sm"
              className="mt-3"
              onClick={openAddForm}
            >
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              Add event
            </Button>
          )}
        </div>
      ) : (
        <div className="mt-3 space-y-1.5">
          {dayEvents.map((ev) => {
            const tone = TONE_STYLES[ev.tone];
            const [start, end] = splitTimeRange(ev.timeRange);
            return (
              <div
                key={ev.id}
                className="grid grid-cols-[46px_1fr] items-start gap-2.5"
              >
                <div className="pt-1 text-right">
                  <div className="text-[10px] font-semibold tabular-nums text-[#3C4D42]">
                    {start}
                  </div>
                  {end && (
                    <div className="text-[9px] tabular-nums text-[#8A968D]">
                      {end}
                    </div>
                  )}
                </div>

                <div
                  className={`group relative rounded-[12px] px-2.5 py-2 transition-colors ${tone.surface} ${tone.ink}`}
                >
                  <div className="flex items-center gap-1.5 pr-5">
                    <span
                      className={`h-1.5 w-1.5 shrink-0 rounded-full ${tone.dot}`}
                      aria-hidden="true"
                    />
                    <span className="text-[10px] font-semibold uppercase tracking-[0.04em] opacity-80">
                      {ev.category === 'tasks'
                        ? 'Reminder'
                        : ev.category === 'meetings'
                        ? 'Meeting'
                        : 'Event'}
                    </span>
                  </div>
                  <p className="mt-1 text-[12px] font-semibold leading-snug">
                    {ev.title}
                  </p>
                  {ev.location && (
                    <p className="mt-1 flex items-center gap-1 text-[10px] font-medium opacity-75">
                      <MapPin className="h-2.5 w-2.5" aria-hidden="true" />
                      <span className="truncate">{ev.location}</span>
                    </p>
                  )}

                  {ev.isUserEvent && (
                    <button
                      type="button"
                      onClick={() => deleteScheduleEvent(ev.id)}
                      aria-label={`Remove ${ev.title}`}
                      className="absolute top-1.5 right-1.5 inline-flex h-5 w-5 items-center justify-center rounded-md text-current opacity-60 transition-opacity hover:bg-white/60 hover:opacity-100 cursor-pointer"
                    >
                      <Trash2 className="h-3 w-3" />
                    </button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );

  const renderMonthView = () => {
    const cells = Array.from({ length: 35 }, (_, idx) => {
      const dayNum = idx + 1;
      const inMonth = dayNum <= daysInMonth;
      return {
        num: inMonth ? dayNum : dayNum - daysInMonth,
        inMonth,
        isToday: inMonth && isReferenceMonth && dayNum === TODAY_DATE,
        events: inMonth
          ? eventsForVisibleMonth.filter((ev) => ev.dateNum === dayNum)
          : [],
      };
    });

    return (
      <div className="flex h-[350px] flex-col px-3 pt-2 pb-3 xl:h-[394px]">
        <div className="grid shrink-0 grid-cols-7 pb-1 text-center text-[8.5px] font-semibold uppercase tracking-[0.08em] text-[#8A968D]">
          {WEEKDAY_SHORT.map((day) => (
            <span key={day}>{day}</span>
          ))}
        </div>

        <div className="grid min-h-0 flex-1 auto-rows-fr grid-cols-7 gap-1">
          {cells.map((cell, idx) => {
            if (!cell.inMonth) {
              return (
                <div
                  key={`out-${idx}`}
                  className="min-h-[46px] rounded-[8px] px-1 py-1 opacity-35"
                >
                  <span className="flex h-4.5 w-4.5 items-center justify-center text-[10px] font-medium tabular-nums text-[#8A968D]">
                    {cell.num}
                  </span>
                </div>
              );
            }

            return (
              <button
                key={cell.num}
                type="button"
                onClick={() => handleMonthDayClick(cell.num)}
                aria-label={`Open ${WEEKDAY_LONG[(cell.num - 1) % 7]}, ${monthName} ${cell.num}`}
                aria-current={cell.isToday ? 'date' : undefined}
                className={`flex min-h-[46px] cursor-pointer flex-col overflow-hidden rounded-[8px] border p-1 text-left transition-colors duration-150 hover:border-[#CFDCCB] hover:bg-[#FAFBF7] ${
                  cell.isToday
                    ? 'border-[#BFD3BF] bg-[#F3F8EF]'
                    : 'border-[#ECEFE7] bg-white'
                }`}
              >
                <span
                  className={`flex h-4.5 w-4.5 shrink-0 items-center justify-center rounded-full text-[10px] font-semibold tabular-nums ${
                    cell.isToday
                      ? 'bg-[#1E3B2B] text-white'
                      : 'text-[#3C4D42]'
                  }`}
                >
                  {cell.num}
                </span>

                <div className="mt-0.5 min-w-0 space-y-0.5">
                  {cell.events.slice(0, 2).map((ev) => {
                    const tone = TONE_STYLES[ev.tone];
                    return (
                      <span
                        key={ev.id}
                        title={ev.title}
                        className={`block truncate rounded-[4px] px-1 py-[1px] text-[7.5px] font-semibold leading-[1.35] ${tone.surface} ${tone.ink}`}
                      >
                        {ev.title}
                      </span>
                    );
                  })}
                  {cell.events.length > 2 && (
                    <span className="block pl-1 text-[7.5px] font-semibold text-[#6B7A70]">
                      +{cell.events.length - 2} more
                    </span>
                  )}
                </div>
              </button>
            );
          })}
        </div>
      </div>
    );
  };

  return (
    <Card
      padding="none"
      className="relative flex flex-col overflow-hidden bg-white"
    >
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-2 px-4 pt-3.5 pb-2">
        <div className="flex min-w-0 items-center gap-2.5">
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[10px] bg-[#E7EFE4] text-[#1E3B2B] ring-1 ring-white/70">
            <CalendarDays className="h-4 w-4" aria-hidden="true" />
          </span>
          <div className="min-w-0">
            <div className="flex items-baseline gap-1.5">
              <h2 className="truncate text-[16px] font-bold tracking-tight text-[#18231C]">
                {monthName}
              </h2>
              <span className="text-[10.5px] font-semibold text-[#6B7A70]">
                {visibleYear}
              </span>
            </div>
            <p className="mt-0.5 truncate text-[10.5px] font-medium tabular-nums text-[#6B7A70]">
              <span className="hidden sm:inline">{summary}</span>
              <span className="sm:hidden">{compactSummary}</span>
            </p>
          </div>
        </div>

        <div className="flex shrink-0 items-center gap-1.5">
          <div className="flex items-center rounded-[10px] border border-[#E2E7DD] bg-white/85 p-0.5 shadow-[0_1px_2px_rgba(24,35,28,0.03)]">
            <button
              type="button"
              onClick={goPrev}
              disabled={!canGoPrev}
              aria-label={
                viewMode === 'month'
                  ? 'Previous month'
                  : viewMode === 'day'
                  ? 'Previous day'
                  : 'Previous week'
              }
              className="inline-flex h-6 w-6 items-center justify-center rounded-[7px] text-[#6B7A70] transition-colors hover:bg-[#F1F4EE] hover:text-[#18231C] disabled:cursor-not-allowed disabled:opacity-35 cursor-pointer"
            >
              <ChevronLeft className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
            <button
              type="button"
              onClick={goToday}
              className="h-6 rounded-[7px] px-2 text-[10px] font-semibold text-[#3C4D42] transition-colors hover:bg-[#F1F4EE] hover:text-[#18231C] cursor-pointer"
            >
              Today
            </button>
            <button
              type="button"
              onClick={goNext}
              disabled={!canGoNext}
              aria-label={
                viewMode === 'month'
                  ? 'Next month'
                  : viewMode === 'day'
                  ? 'Next day'
                  : 'Next week'
              }
              className="inline-flex h-6 w-6 items-center justify-center rounded-[7px] text-[#6B7A70] transition-colors hover:bg-[#F1F4EE] hover:text-[#18231C] disabled:cursor-not-allowed disabled:opacity-35 cursor-pointer"
            >
              <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
            </button>
          </div>

          <Button
            variant="primary"
            size="sm"
            onClick={handleToggleAdd}
            aria-expanded={showAdd}
            className="rounded-[9px]"
          >
            {showAdd ? (
              <X className="h-3.5 w-3.5" aria-hidden="true" />
            ) : (
              <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            )}
            <span className="hidden sm:inline">
              {showAdd ? 'Close' : 'New event'}
            </span>
            <span className="sm:hidden">{showAdd ? 'Close' : 'New'}</span>
          </Button>
        </div>
      </div>

      {/* Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-1.5 border-t border-[#18231C]/[0.06] px-3.5 py-2">
        {renderFilterChips()}

        <div className="flex items-center gap-1.5">
          <div className="relative hidden sm:block">
            <Search
              className="pointer-events-none absolute top-1/2 left-2.5 h-3 w-3 -translate-y-1/2 text-[#8A968D]"
              aria-hidden="true"
            />
            <input
              type="search"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Search"
              aria-label="Search calendar events"
              className="h-7 w-[96px] rounded-full border border-transparent bg-[#F3F5F0] pr-2.5 pl-7 text-[10.5px] text-[#18231C] placeholder:text-[#6B7A70] transition-all focus:w-[124px] focus:bg-white focus:ring-1 focus:ring-[#BFD3BF] focus:outline-none"
            />
          </div>
          {renderViewSwitch()}
        </div>
      </div>

      {/* Inline event composer */}
      {showAdd && (
        <form
          onSubmit={handleCreate}
          onKeyDown={(e) => {
            if (e.key === 'Escape') setShowAdd(false);
          }}
          aria-label="New event"
          className="me2-animate-popover absolute top-[54px] right-3 z-30 w-[min(320px,calc(100%-1.5rem))] rounded-2xl border border-[#E2E7DD] bg-white p-3 shadow-[0_16px_40px_-12px_rgba(24,35,28,0.28)]"
        >
          <div className="flex items-center justify-between pb-2">
            <h3 className="text-[12px] font-bold text-[#18231C]">
              New event
            </h3>
            <button
              type="button"
              onClick={() => setShowAdd(false)}
              aria-label="Close new event form"
              className="inline-flex h-5 w-5 items-center justify-center rounded-md text-[#6B7A70] transition-colors hover:bg-[#F1F4EE] hover:text-[#18231C] cursor-pointer"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          </div>

          <input
            type="text"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="Event title"
            aria-label="Event title"
            autoFocus
            className="h-8 w-full rounded-[9px] border border-[#E3E8DE] bg-[#FAFBF8] px-2.5 text-[11px] text-[#18231C] placeholder:text-[#6B7A70] focus:border-[#BFD3BF] focus:bg-white focus:outline-none"
          />

          <div className="mt-2 grid grid-cols-2 gap-2">
            <label className="block">
              <span className="mb-1 block text-[9.5px] font-medium text-[#6B7A70]">
                Day
              </span>
              <input
                type="text"
                value={dayLabel}
                onChange={(e) => setDayLabel(e.target.value)}
                placeholder="Today, Mon, Dec 8"
                className="h-8 w-full rounded-[9px] border border-[#E3E8DE] bg-[#FAFBF8] px-2.5 text-[11px] text-[#18231C] placeholder:text-[#6B7A70] focus:border-[#BFD3BF] focus:bg-white focus:outline-none"
              />
            </label>
            <label className="block">
              <span className="mb-1 block text-[9.5px] font-medium text-[#6B7A70]">
                Time
              </span>
              <input
                type="text"
                value={timeRange}
                onChange={(e) => setTimeRange(e.target.value)}
                placeholder="3:00 PM – 4:00 PM"
                className="h-8 w-full rounded-[9px] border border-[#E3E8DE] bg-[#FAFBF8] px-2.5 text-[10.5px] tabular-nums text-[#18231C] placeholder:text-[#6B7A70] focus:border-[#BFD3BF] focus:bg-white focus:outline-none"
              />
            </label>
          </div>

          <div className="mt-2.5 flex items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              <span className="text-[9.5px] font-medium text-[#6B7A70]">
                Color
              </span>
              {COLOR_SWATCHES.map((swatch) => {
                const active = color === swatch.id;
                return (
                  <button
                    key={swatch.id}
                    type="button"
                    onClick={() => setColor(swatch.id)}
                    aria-label={swatch.label}
                    aria-pressed={active}
                    title={swatch.label}
                    className={`inline-flex h-5 w-5 items-center justify-center rounded-full transition-all cursor-pointer ${
                      active
                        ? 'ring-2 ring-[#1E3B2B] ring-offset-1 ring-offset-white'
                        : 'hover:scale-110'
                    }`}
                  >
                    <span
                      className={`h-3.5 w-3.5 rounded-full ${swatch.className}`}
                    />
                  </button>
                );
              })}
            </div>

            <Button
              type="submit"
              variant="primary"
              size="sm"
              disabled={!title.trim()}
              className="rounded-[9px]"
            >
              Add event
            </Button>
          </div>
        </form>
      )}

      {viewMode === 'week' && renderWeekGrid()}
      {viewMode === 'day' && (
        <div className="flex h-[350px] flex-col xl:h-[394px]">
          {renderWeekStrip()}
          {renderDayView()}
        </div>
      )}
      {viewMode === 'month' && renderMonthView()}
    </Card>
  );
};
