import type {
  CourseAssignment,
  ScheduleEvent,
  TodoTask,
} from '../types/memory';

export interface WeekActivityPoint {
  day: string;
  events: number;
  tasks: number;
  deadlines: number;
}

export const WEEK_DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

const WEEKDAY_INDEX: Record<string, number> = {
  mon: 0,
  tue: 1,
  wed: 2,
  thu: 3,
  fri: 4,
  sat: 5,
  sun: 6,
};

// The workspace mock treats December 6, 2026 as Saturday and December 1 as Monday.
const MOCK_TODAY_INDEX = 5;

function weekdayFromLabel(label: string): number | null {
  const normalized = label.toLowerCase();

  if (
    normalized.includes('completed') ||
    normalized.includes('turned in')
  ) {
    return null;
  }

  if (normalized.includes('today')) return MOCK_TODAY_INDEX;
  if (normalized.includes('tomorrow')) {
    return (MOCK_TODAY_INDEX + 1) % 7;
  }

  const weekdayMatch = normalized.match(/\b(mon|tue|wed|thu|fri|sat|sun)/);
  if (weekdayMatch) {
    return WEEKDAY_INDEX[weekdayMatch[1]] ?? null;
  }

  const dateMatch = normalized.match(/\bdec\s*(\d{1,2})/);
  if (dateMatch) {
    return (Number(dateMatch[1]) - 1) % 7;
  }

  return null;
}

interface WeekActivityInput {
  scheduleEvents: ScheduleEvent[];
  tasks: TodoTask[];
  assignments: CourseAssignment[];
}

export function buildWeekActivity({
  scheduleEvents,
  tasks,
  assignments,
}: WeekActivityInput): WeekActivityPoint[] {
  const points: WeekActivityPoint[] = WEEK_DAYS.map((day) => ({
    day,
    events: 0,
    tasks: 0,
    deadlines: 0,
  }));

  for (const event of scheduleEvents) {
    const index = weekdayFromLabel(event.dayLabel);
    if (index !== null) points[index].events += 1;
  }

  for (const task of tasks) {
    if (task.completed) continue;
    const index = weekdayFromLabel(task.dueLabel);
    if (index !== null) points[index].tasks += 1;
  }

  for (const assignment of assignments) {
    if (assignment.status === 'submitted') continue;
    const index = weekdayFromLabel(assignment.dueLabel);
    if (index !== null) points[index].deadlines += 1;
  }

  return points;
}
