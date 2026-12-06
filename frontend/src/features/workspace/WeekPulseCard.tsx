import React, { useMemo } from 'react';
import { ArrowUpRight } from 'lucide-react';
import {
  ChartLegend,
  StackedBarChart,
  type ChartSeries,
  type StackedDatum,
} from '../../components/charts/Charts';
import { Card } from '../../components/ui/Card';
import { buildWeekActivity } from '../../data/weekActivity';
import { useWorkspace } from '../../state/WorkspaceContext';

const WEEK_SERIES: ChartSeries[] = [
  { key: 'tasks', label: 'Tasks', color: '#2F5E44' },
  { key: 'events', label: 'Events', color: '#7A74A8' },
  { key: 'deadlines', label: 'Deadlines', color: '#C28A3C' },
];

export const WeekPulseCard: React.FC = () => {
  const { scheduleEvents, tasks, assignments, setActiveRoute } = useWorkspace();

  const data = useMemo<StackedDatum[]>(() => {
    const points = buildWeekActivity({ scheduleEvents, tasks, assignments });
    return points.map((point) => ({
      label: point.day,
      values: {
        tasks: point.tasks,
        events: point.events,
        deadlines: point.deadlines,
      },
    }));
  }, [assignments, scheduleEvents, tasks]);

  const totals = data.reduce<Record<string, number>>((acc, point) => {
    for (const series of WEEK_SERIES) {
      acc[series.key] = (acc[series.key] ?? 0) + (point.values[series.key] ?? 0);
    }
    return acc;
  }, {});

  const totalItems = WEEK_SERIES.reduce(
    (sum, series) => sum + (totals[series.key] ?? 0),
    0
  );
  const activeDays = data.filter((point) =>
    WEEK_SERIES.some((series) => (point.values[series.key] ?? 0) > 0)
  ).length;

  return (
    <Card
      padding="sm"
      className="mt-3 border border-[#E2E7DD] bg-white/85 text-left shadow-[0_8px_30px_rgba(24,35,28,0.05)]"
    >
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold text-[#18231C]">
            This week&apos;s load
          </h2>
          <p className="mt-0.5 text-[11px] text-[#6B7A70]">
            {totalItems} items across {activeDays}{' '}
            {activeDays === 1 ? 'day' : 'days'} of tasks, events and deadlines
          </p>
        </div>

        <button
          type="button"
          onClick={() => setActiveRoute('schedule')}
          className="inline-flex items-center gap-1 rounded-full border border-[#DFE6DA] bg-[#F7FAF5] px-2.5 py-1 text-[10.5px] font-semibold text-[#2F5E44] transition-colors hover:border-[#B7CDB9] hover:bg-[#EAF3E8] cursor-pointer"
        >
          Open schedule
          <ArrowUpRight className="h-3 w-3" aria-hidden="true" />
        </button>
      </div>

      <ChartLegend series={WEEK_SERIES} values={totals} className="mt-2" />

      <StackedBarChart
        data={data}
        series={WEEK_SERIES}
        height={96}
        className="mt-1.5"
        ariaLabel={`Weekly load: ${WEEK_SERIES.map(
          (series) => `${series.label} ${totals[series.key] ?? 0}`
        ).join(', ')}.`}
      />
    </Card>
  );
};
