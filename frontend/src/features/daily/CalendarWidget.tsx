import React, { useState } from 'react';
import { Clock, MapPin, Plus, Trash2, X } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { CalendarColorName } from '../../types/memory';

interface CalendarWidgetProps {
  maxItems?: number;
  showFullLink?: boolean;
}

const COLOR_DOT_CLASSES: Record<CalendarColorName, string> = {
  blue: 'bg-[#2E7AD1]',
  green: 'bg-[#1D9A64]',
  purple: 'bg-[#6D63E6]',
  orange: 'bg-[#D98816]',
  red: 'bg-[#C93B3B]',
};

export const CalendarWidget: React.FC<CalendarWidgetProps> = ({
  maxItems,
  showFullLink = false,
}) => {
  const {
    scheduleEvents,
    addScheduleEvent,
    deleteScheduleEvent,
    setActiveRoute,
  } = useWorkspace();

  const [showAdd, setShowAdd] = useState(false);
  const [title, setTitle] = useState('');
  const [dayLabel, setDayLabel] = useState('Today');
  const [timeRange, setTimeRange] = useState('03:00 PM – 03:30 PM');
  const [color, setColor] = useState<CalendarColorName>('blue');

  const visibleEvents = maxItems
    ? scheduleEvents.slice(0, maxItems)
    : scheduleEvents;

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
    <Card className="flex flex-col justify-between bg-white">
      <div>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <img
              src="/icons/calendar-widget.png"
              alt=""
              aria-hidden="true"
              className="h-5 w-5 object-contain"
            />
            <h2 className="text-sm font-semibold text-[#12151C]">
              Google Calendar
            </h2>
            <Badge tone="neutral">{scheduleEvents.length}</Badge>
          </div>

          <div className="flex items-center gap-1.5">
            {showFullLink && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setActiveRoute('schedule')}
              >
                Full view
              </Button>
            )}
            <Button
              variant="secondary"
              size="sm"
              onClick={() => setShowAdd((prev) => !prev)}
            >
              {showAdd ? (
                <X className="h-3.5 w-3.5" aria-hidden="true" />
              ) : (
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
              )}
              {showAdd ? 'Close' : 'Event'}
            </Button>
          </div>
        </div>

        {showAdd && (
          <form
            onSubmit={handleCreate}
            className="mt-3 space-y-2.5 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] p-3"
          >
            <input
              type="text"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Event title (e.g., Call insurance office)"
              className="h-8 w-full rounded-lg border border-[#E5E8EE] bg-white px-2.5 text-xs text-[#12151C] placeholder-[#767D8A] focus:border-[#B9C1D0] focus:outline-none"
            />
            <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
              <input
                type="text"
                value={dayLabel}
                onChange={(e) => setDayLabel(e.target.value)}
                placeholder="Day (e.g., Tomorrow)"
                aria-label="Event day"
                className="h-8 rounded-lg border border-[#E5E8EE] bg-white px-2.5 text-xs text-[#12151C] focus:border-[#B9C1D0] focus:outline-none"
              />
              <input
                type="text"
                value={timeRange}
                onChange={(e) => setTimeRange(e.target.value)}
                placeholder="Time window"
                aria-label="Event time"
                className="h-8 rounded-lg border border-[#E5E8EE] bg-white px-2.5 text-xs text-[#12151C] focus:border-[#B9C1D0] focus:outline-none"
              />
              <select
                value={color}
                onChange={(e) => setColor(e.target.value as CalendarColorName)}
                aria-label="Calendar event color"
                className="h-8 rounded-lg border border-[#E5E8EE] bg-white px-2 text-xs text-[#12151C] focus:border-[#B9C1D0] focus:outline-none"
              >
                <option value="blue">Blue</option>
                <option value="green">Green</option>
                <option value="purple">Purple</option>
                <option value="orange">Orange</option>
                <option value="red">Red</option>
              </select>
            </div>
            <div className="flex justify-end">
              <Button
                type="submit"
                variant="primary"
                size="sm"
                disabled={!title.trim()}
              >
                Add to Calendar
              </Button>
            </div>
          </form>
        )}

        <div className="mt-3.5 space-y-2">
          {visibleEvents.map((ev) => (
            <div
              key={ev.id}
              className="group flex items-start justify-between gap-2.5 rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] p-3 transition-colors hover:border-[#D3D8E2] hover:bg-white"
            >
              <div className="flex min-w-0 items-start gap-2.5">
                <span
                  className={`mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full ${
                    COLOR_DOT_CLASSES[ev.color ?? 'blue']
                  }`}
                  aria-hidden="true"
                />
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="text-xs font-semibold text-[#12151C]">
                      {ev.title}
                    </span>
                    <Badge tone="iris">{ev.dayLabel}</Badge>
                  </div>
                  <div className="mt-1 flex flex-wrap items-center gap-3 text-[11.5px] text-[#545B68]">
                    <span className="inline-flex items-center gap-1 tabular-nums">
                      <Clock className="h-3 w-3 text-[#767D8A]" aria-hidden="true" />
                      {ev.timeRange}
                    </span>
                    {ev.location && (
                      <span className="inline-flex items-center gap-1">
                        <MapPin className="h-3 w-3 text-[#767D8A]" aria-hidden="true" />
                        {ev.location}
                      </span>
                    )}
                  </div>
                </div>
              </div>

              <button
                type="button"
                onClick={() => deleteScheduleEvent(ev.id)}
                title="Remove event"
                aria-label={`Remove ${ev.title}`}
                className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-[#767D8A] opacity-70 transition-opacity hover:bg-[#FDECEB] hover:text-[#A62626] group-hover:opacity-100 cursor-pointer"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            </div>
          ))}
        </div>
      </div>
    </Card>
  );
};
