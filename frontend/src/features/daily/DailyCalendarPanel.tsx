import React, { useMemo, useState } from 'react';
import {
  Calendar as CalendarIcon,
  ChevronLeft,
  ChevronRight,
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

interface WeekDayColumn {
  key: string;
  shortName: string;
  dateNum: number;
  isToday?: boolean;
}

const WEEK_COLUMNS: WeekDayColumn[] = [
  { key: 'mon', shortName: 'MON', dateNum: 1 },
  { key: 'tue', shortName: 'TUE', dateNum: 2 },
  { key: 'wed', shortName: 'WED', dateNum: 3 },
  { key: 'thu', shortName: 'THU', dateNum: 4 },
  { key: 'fri', shortName: 'FRI', dateNum: 5 },
  { key: 'sat', shortName: 'SAT', dateNum: 6, isToday: true },
  { key: 'sun', shortName: 'SUN', dateNum: 7 },
];

const HOURS = [8, 9, 10, 11, 12, 13, 14, 15, 16, 17];
const HOUR_HEIGHT = 48; // px per hour row — compact 480px grid for 8 AM–5 PM

interface PositionedEvent {
  id: string;
  title: string;
  timeRange: string;
  dayKey: string;
  startHour: number; // decimal hour e.g. 9.5
  durationHours: number;
  category: 'events' | 'meetings' | 'tasks';
  tone: 'indigo' | 'sky' | 'mint' | 'amber';
  location?: string;
  isUserEvent?: boolean;
}

const TONE_STYLES: Record<
  PositionedEvent['tone'],
  { card: string; header: string; title: string; time: string }
> = {
  indigo: {
    card: 'bg-[#F0F5F0]',
    header: 'bg-[#E3EFE4] text-[#1E3B2B]',
    title: 'text-[#18231C]',
    time: 'text-[#2F5E44]',
  },
  sky: {
    card: 'bg-[#EFF6F3]',
    header: 'bg-[#DFEDE7] text-[#1A4235]',
    title: 'text-[#153229]',
    time: 'text-[#2D6652]',
  },
  mint: {
    card: 'bg-[#F2F7F2]',
    header: 'bg-[#E2EFE2] text-[#1E4D33]',
    title: 'text-[#18231C]',
    time: 'text-[#2F5E44]',
  },
  amber: {
    card: 'bg-[#FAF4E8]',
    header: 'bg-[#F3E7D0] text-[#78501A]',
    title: 'text-[#4A3212]',
    time: 'text-[#8B5E24]',
  },
};

function formatHourLabel(hour: number): string {
  if (hour === 12) return '12 PM';
  if (hour > 12) return `${hour - 12} PM`;
  return `${hour} AM`;
}

function parseStartHour(timeRange: string): number {
  const match = timeRange.match(/(\d{1,2})(?::(\d{2}))?\s*(AM|PM)/i);
  if (!match) return 9;
  let hr = parseInt(match[1], 10);
  const min = match[2] ? parseInt(match[2], 10) : 0;
  const period = match[3].toUpperCase();
  if (period === 'PM' && hr !== 12) hr += 12;
  if (period === 'AM' && hr === 12) hr = 0;
  return Math.max(8, Math.min(16.75, hr + min / 60));
}

function mapDayLabelToKey(dayLabel: string): string {
  const lower = dayLabel.toLowerCase();
  if (lower.includes('mon')) return 'mon';
  if (lower.includes('tue') || lower.includes('dec 2')) return 'tue';
  if (lower.includes('wed')) return 'wed';
  if (lower.includes('thu')) return 'thu';
  if (lower.includes('fri')) return 'fri';
  if (lower.includes('sun')) return 'sun';
  return 'sat'; // Today (Sat Dec 6 / Dec 5)
}

function mapColorToTone(color?: CalendarColorName): PositionedEvent['tone'] {
  if (color === 'green') return 'mint';
  if (color === 'blue') return 'sky';
  if (color === 'orange' || color === 'red') return 'amber';
  return 'indigo';
}

const REFERENCE_WEEK_EVENTS: PositionedEvent[] = [
  {
    id: 'ref-1',
    title: 'Weekly Priority Planning',
    timeRange: '8 AM – 9 AM',
    dayKey: 'mon',
    startHour: 8,
    durationHours: 1,
    category: 'tasks',
    tone: 'indigo',
  },
  {
    id: 'ref-2',
    title: 'Design & Architecture Sync',
    timeRange: '9 AM – 10:30 AM',
    dayKey: 'mon',
    startHour: 9,
    durationHours: 1.5,
    category: 'meetings',
    tone: 'sky',
  },
  {
    id: 'ref-3',
    title: 'Team Stand-up Meeting',
    timeRange: '8:30 AM – 9:30 AM',
    dayKey: 'fri',
    startHour: 8.5,
    durationHours: 1,
    category: 'meetings',
    tone: 'sky',
  },
  {
    id: 'ref-4',
    title: 'CS 402 Project Review',
    timeRange: '10 AM – 11 AM',
    dayKey: 'wed',
    startHour: 10,
    durationHours: 1,
    category: 'meetings',
    tone: 'indigo',
  },
  {
    id: 'ref-5',
    title: 'Deep Focus: Thesis & Docs',
    timeRange: '9 AM – 10 AM',
    dayKey: 'thu',
    startHour: 9,
    durationHours: 1,
    category: 'events',
    tone: 'indigo',
  },
  {
    id: 'ref-6',
    title: 'Lunch & Errands Walk',
    timeRange: '12 PM – 1 PM',
    dayKey: 'wed',
    startHour: 12,
    durationHours: 1,
    category: 'events',
    tone: 'mint',
  },
  {
    id: 'ref-7',
    title: 'Industry Webinar / Workshop',
    timeRange: '1 PM – 2 PM',
    dayKey: 'fri',
    startHour: 13,
    durationHours: 1,
    category: 'events',
    tone: 'mint',
  },
  {
    id: 'ref-8',
    title: 'Weekly Review & Groceries',
    timeRange: '10 AM – 11 AM',
    dayKey: 'sun',
    startHour: 10,
    durationHours: 1,
    category: 'tasks',
    tone: 'mint',
  },
];

export const DailyCalendarPanel: React.FC = () => {
  const { scheduleEvents, addScheduleEvent, deleteScheduleEvent } = useWorkspace();

  const [filterTab, setFilterTab] = useState<CalendarFilterTab>('all');
  const [viewMode, setViewMode] = useState<CalendarViewMode>('week');
  const [searchQuery, setSearchQuery] = useState('');
  const [showAdd, setShowAdd] = useState(false);

  const [title, setTitle] = useState('');
  const [dayLabel, setDayLabel] = useState('Today');
  const [timeRange, setTimeRange] = useState('03:00 PM – 04:00 PM');
  const [color, setColor] = useState<CalendarColorName>('purple');

  const allEvents = useMemo<PositionedEvent[]>(() => {
    const userPositioned: PositionedEvent[] = scheduleEvents.map((ev: ScheduleEvent) => ({
      id: ev.id,
      title: ev.title,
      timeRange: ev.timeRange,
      dayKey: mapDayLabelToKey(ev.dayLabel),
      startHour: parseStartHour(ev.timeRange),
      durationHours: 1,
      category: ev.location?.toLowerCase().includes('meet') ? 'meetings' : 'events',
      tone: mapColorToTone(ev.color),
      location: ev.location,
      isUserEvent: true,
    }));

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

  const handleCreate = (e: React.FormEvent) => {
    e.preventDefault();
    if (!title.trim()) return;
    addScheduleEvent({
      title,
      dayLabel,
      timeRange,
      calendarName: 'Personal Schedule',
      color,
    });
    setTitle('');
    setShowAdd(false);
  };

  return (
    <Card padding="none" className="flex flex-col overflow-hidden bg-white">
      {/* Top Header: Title + Filter Tabs + Search + New */}
      <div className="px-4 pt-3.5">
        <div className="flex flex-wrap items-center justify-between gap-2.5">
          <div className="flex items-baseline gap-2.5">
            <h2 className="text-sm font-bold tracking-tight text-[#18231C]">
              Calendar
            </h2>
            <span className="text-[11.5px] text-[#6E7B73]">December 2026</span>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative">
              <Search
                className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-[#6B728E]"
                aria-hidden="true"
              />
              <input
                type="search"
                value={searchQuery}
                onChange={(e) => setSearchQuery(e.target.value)}
                placeholder="Search..."
                aria-label="Search calendar events"
                className="h-7.5 w-32 rounded-lg border border-[#E1E4F2] bg-[#F7F8FC] pr-2 pl-7.5 text-xs text-[#141829] placeholder-[#6B728E] focus:border-[#3F51B5] focus:bg-white focus:outline-none sm:w-40"
              />
            </div>

            <Button
              variant="primary"
              size="sm"
              onClick={() => setShowAdd((prev) => !prev)}
            >
              {showAdd ? (
                <X className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              )}
              {showAdd ? 'Close' : 'New'}
            </Button>
          </div>
        </div>

        {/* Filter Tabs + View Switcher in one compact bar */}
        <div className="mt-2.5 flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-4">
            {(
              [
                { id: 'all', label: 'All' },
                { id: 'events', label: 'Events' },
                { id: 'meetings', label: 'Meetings' },
                { id: 'tasks', label: 'Reminders' },
              ] as const
            ).map((tab) => {
              const active = filterTab === tab.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  onClick={() => setFilterTab(tab.id)}
                  className={`border-b-2 pb-2 text-xs font-semibold transition-colors cursor-pointer ${
                    active
                      ? 'border-[#1E3B2B] text-[#18231C]'
                      : 'border-transparent text-[#6E7B73] hover:text-[#18231C]'
                  }`}
                >
                  {tab.label}
                </button>
              );
            })}
          </div>

          <div className="mb-1.5 flex items-center gap-2">
            <div className="inline-flex rounded-lg border border-[#E1E4F2] bg-[#FAFBFD] p-0.5">
              {(['day', 'week', 'month'] as const).map((mode) => (
                <button
                  key={mode}
                  type="button"
                  onClick={() => setViewMode(mode)}
                  className={`rounded-md px-2 py-0.5 text-[11px] font-semibold capitalize transition-colors cursor-pointer ${
                    viewMode === mode
                      ? 'bg-[#E3EFE4] text-[#1E3B2B]'
                      : 'text-[#6E7B73] hover:text-[#18231C]'
                  }`}
                >
                  {mode}
                </button>
              ))}
            </div>

            <div className="hidden items-center gap-1 rounded-lg border border-[#E1E4F2] bg-white px-2 py-0.5 text-[11px] font-medium tabular-nums text-[#4A5068] sm:inline-flex">
              <ChevronLeft className="h-3 w-3 text-[#6B728E]" aria-hidden="true" />
              <CalendarIcon className="h-3 w-3 text-[#3F51B5]" aria-hidden="true" />
              <span>Dec 1–7</span>
              <ChevronRight className="h-3 w-3 text-[#6B728E]" aria-hidden="true" />
            </div>
          </div>
        </div>
      </div>

      {/* Inline Add Event Form */}
      {showAdd && (
        <form
          onSubmit={handleCreate}
          className="border-b border-[#E1E4F2] bg-[#F7F8FC] px-5 py-3.5"
        >
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-4">
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Event title (e.g., Coffee with Sam)"
              className="h-8.5 rounded-lg border border-[#C5CAE9] bg-white px-2.5 text-xs text-[#141829] placeholder-[#6B728E] focus:border-[#3F51B5] focus:outline-none sm:col-span-2"
            />
            <input
              type="text"
              value={dayLabel}
              onChange={(e) => setDayLabel(e.target.value)}
              placeholder="Day (e.g., Today, Mon, Wed)"
              aria-label="Event day"
              className="h-8.5 rounded-lg border border-[#C5CAE9] bg-white px-2.5 text-xs text-[#141829] focus:border-[#3F51B5] focus:outline-none"
            />
            <div className="flex items-center gap-2">
              <input
                type="text"
                value={timeRange}
                onChange={(e) => setTimeRange(e.target.value)}
                placeholder="Time window"
                aria-label="Event time"
                className="h-8.5 min-w-0 flex-1 rounded-lg border border-[#C5CAE9] bg-white px-2.5 text-xs text-[#141829] focus:border-[#3F51B5] focus:outline-none"
              />
              <select
                value={color}
                onChange={(e) => setColor(e.target.value as CalendarColorName)}
                aria-label="Event color"
                className="h-8.5 rounded-lg border border-[#C5CAE9] bg-white px-2 text-xs text-[#141829] focus:border-[#3F51B5] focus:outline-none"
              >
                <option value="purple">Indigo</option>
                <option value="blue">Sky</option>
                <option value="green">Mint</option>
                <option value="orange">Amber</option>
              </select>
              <Button
                type="submit"
                variant="primary"
                size="sm"
                disabled={!title.trim()}
              >
                Add
              </Button>
            </div>
          </div>
        </form>
      )}

      {/* Calendar Body */}
      {viewMode === 'week' && (
        <div className="me2-scroll h-[348px] overflow-auto">
          <div className="min-w-[540px]">
            {/* Day Column Headers */}
            <div className="grid grid-cols-[52px_repeat(7,minmax(0,1fr))] border-b border-[#F5F7FA] bg-white">
              <div className="border-r border-[#F5F7FA] py-2" />
              {WEEK_COLUMNS.map((col) => (
                <div
                  key={col.key}
                  className={`flex items-center justify-center gap-1 border-r border-[#F3F5F2] py-2 text-[10.5px] font-semibold tracking-wider last:border-r-0 ${
                    col.isToday
                      ? 'bg-[#F0F5F0] text-[#18231C]'
                      : 'text-[#6E7B73]'
                  }`}
                >
                  <span>{col.shortName}</span>
                  <span
                    className={`inline-flex h-4.5 w-4.5 items-center justify-center rounded-full tabular-nums ${
                      col.isToday
                        ? 'bg-[#1E3B2B] text-white'
                        : 'text-[#18231C]'
                    }`}
                  >
                    {col.dateNum}
                  </span>
                </div>
              ))}
            </div>

            {/* Time Grid */}
            <div
              className="relative grid grid-cols-[52px_repeat(7,minmax(0,1fr))]"
              style={{ height: `${HOURS.length * HOUR_HEIGHT}px` }}
            >
              {/* Left Time Axis */}
              <div className="border-r border-[#F5F7FA] bg-[#FAFBFD]">
                {HOURS.map((hr) => (
                  <div
                    key={hr}
                    className="flex items-start justify-end pr-2 pt-1 text-[10px] font-medium tabular-nums text-[#7C849B]"
                    style={{ height: `${HOUR_HEIGHT}px` }}
                  >
                    {formatHourLabel(hr)}
                  </div>
                ))}
              </div>

              {/* 7 Day Columns */}
              {WEEK_COLUMNS.map((col) => {
                const dayEvents = filteredEvents.filter((ev) => ev.dayKey === col.key);
                return (
                  <div
                    key={col.key}
                    className={`relative border-r border-[#F5F7FA] last:border-r-0 ${
                      col.isToday ? 'bg-[#F9FAFD]' : 'bg-white'
                    }`}
                  >
                    {/* Hour grid lines */}
                    {HOURS.map((hr) => (
                      <div
                        key={hr}
                        className="border-b border-[#F6F8FB] last:border-b-0"
                        style={{ height: `${HOUR_HEIGHT}px` }}
                      />
                    ))}

                    {/* Current time indicator on Today column */}
                    {col.isToday && (
                      <div
                        className="pointer-events-none absolute right-0 left-0 z-10 flex items-center"
                        style={{ top: `${(11.35 - 8) * HOUR_HEIGHT}px` }}
                      >
                        <span className="-ml-1 h-2 w-2 rounded-full bg-[#1E3B2B]" />
                        <div className="h-[1.5px] flex-1 bg-[#1E3B2B]/60" />
                      </div>
                    )}

                    {/* Positioned Event Blocks */}
                    {dayEvents.map((ev) => {
                      const topPx = (ev.startHour - 8) * HOUR_HEIGHT + 2;
                      const heightPx = Math.max(44, ev.durationHours * HOUR_HEIGHT - 4);
                      const tone = TONE_STYLES[ev.tone];

                      return (
                        <div
                          key={ev.id}
                          style={{
                            top: `${topPx}px`,
                            height: `${heightPx}px`,
                          }}
                          className={`group absolute right-1 left-1 z-10 flex flex-col overflow-hidden rounded-xl shadow-[0_2px_6px_rgba(15,23,42,0.04)] transition-shadow hover:z-20 hover:shadow-md ${tone.card}`}
                        >
                          <div
                            className={`flex shrink-0 items-center justify-between px-1.5 py-0.5 text-[9.5px] font-semibold tabular-nums leading-none ${tone.header}`}
                          >
                            <span className="truncate">{ev.timeRange}</span>
                            {ev.isUserEvent && (
                              <button
                                type="button"
                                onClick={() => deleteScheduleEvent(ev.id)}
                                aria-label={`Remove ${ev.title}`}
                                className="opacity-0 transition-opacity group-hover:opacity-100 hover:text-[#C62828] cursor-pointer"
                              >
                                <Trash2 className="h-2.5 w-2.5" />
                              </button>
                            )}
                          </div>
                          <div className="flex min-h-0 flex-1 items-start px-1.5 py-0.5">
                            <div
                              className={`line-clamp-2 text-[10.5px] font-semibold leading-[1.2] ${tone.title}`}
                            >
                              {ev.title}
                            </div>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                );
              })}
            </div>
          </div>
        </div>
      )}

      {viewMode === 'day' && (
        <div className="divide-y divide-[#EEF0F7] p-4">
          {filteredEvents
            .filter((ev) => ev.dayKey === 'sat')
            .map((ev) => {
              const tone = TONE_STYLES[ev.tone];
              return (
                <div
                  key={ev.id}
                  className={`mb-2.5 flex items-center justify-between rounded-xl border p-3 ${tone.card}`}
                >
                  <div>
                    <div className={`text-xs font-semibold tabular-nums ${tone.time}`}>
                      {ev.timeRange}
                    </div>
                    <div className={`mt-0.5 text-sm font-semibold ${tone.title}`}>
                      {ev.title}
                    </div>
                    {ev.location && (
                      <div className="mt-0.5 text-xs text-[#4A5068]">{ev.location}</div>
                    )}
                  </div>
                  {ev.isUserEvent && (
                    <button
                      type="button"
                      onClick={() => deleteScheduleEvent(ev.id)}
                      aria-label={`Remove ${ev.title}`}
                      className="rounded-lg p-1.5 text-[#6B728E] hover:bg-white/70 hover:text-[#C62828] cursor-pointer"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  )}
                </div>
              );
            })}
        </div>
      )}

      {viewMode === 'month' && (
        <div className="p-4">
          <div className="grid grid-cols-7 gap-1.5 text-center text-[11px] font-semibold uppercase tracking-wider text-[#6B728E]">
            {WEEK_COLUMNS.map((c) => (
              <div key={c.key} className="py-1">
                {c.shortName}
              </div>
            ))}
          </div>
          <div className="mt-1 grid grid-cols-7 gap-1.5">
            {Array.from({ length: 28 }, (_, idx) => {
              const dayNum = idx + 1;
              const isToday = dayNum === 6;
              const colKey = WEEK_COLUMNS[idx % 7].key;
              const hasEvents = dayNum <= 7 && filteredEvents.some((e) => e.dayKey === colKey);
              return (
                <div
                  key={dayNum}
                  className={`flex min-h-[64px] flex-col justify-between rounded-xl border p-2 text-xs ${
                    isToday
                      ? 'border-[#3F51B5] bg-[#E8EAF6] font-bold text-[#1A237E]'
                      : 'border-[#E1E4F2] bg-white text-[#141829]'
                  }`}
                >
                  <span className="tabular-nums">{dayNum}</span>
                  {hasEvents && (
                    <span className="h-1.5 w-6 rounded-full bg-[#3F51B5]" />
                  )}
                </div>
              );
            })}
          </div>
        </div>
      )}
    </Card>
  );
};
