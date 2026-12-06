import React from 'react';
import { BookOpen } from 'lucide-react';
import { DonutChart } from '../../components/charts/Charts';
import { Badge } from '../../components/ui/Badge';
import { Card } from '../../components/ui/Card';
import type { CourseAssignment } from '../../types/memory';

interface CourseWorkloadCardProps {
  assignments: CourseAssignment[];
}

export const CourseWorkloadCard: React.FC<CourseWorkloadCardProps> = ({
  assignments,
}) => {
  const dueSoon = assignments.filter((item) => item.status === 'due_soon').length;
  const upcoming = assignments.filter((item) => item.status === 'upcoming').length;
  const submitted = assignments.filter((item) => item.status === 'submitted').length;

  const segments = [
    { label: 'Due soon', value: dueSoon, color: '#C28A3C' },
    { label: 'Upcoming', value: upcoming, color: '#7A74A8' },
    { label: 'Turned in', value: submitted, color: '#2F5E44' },
  ];

  return (
    <Card className="mt-5 bg-white">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-2">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-xl bg-[#E3EFE4] text-[#1E3B2B]">
            <BookOpen className="h-4 w-4" aria-hidden="true" />
          </span>
          <div>
            <h2 className="text-sm font-semibold text-[#18231C]">
              Course workload
            </h2>
            <p className="mt-0.5 text-[11px] text-[#6B7A70]">
              {assignments.length} assignments · {dueSoon} due soon
            </p>
          </div>
        </div>
        <Badge tone={dueSoon > 0 ? 'amber' : 'emerald'}>
          {dueSoon > 0 ? `${dueSoon} needs prep` : 'All clear'}
        </Badge>
      </div>

      <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-[auto_1fr] sm:items-center">
        <DonutChart
          segments={segments}
          centerValue={String(assignments.length)}
          centerLabel="courses"
          size="md"
          showLegend={false}
          ariaLabel={`Course workload: ${dueSoon} due soon, ${upcoming} upcoming, ${submitted} turned in.`}
        />

        <div className="space-y-2">
          {segments.map((segment) => (
            <div
              key={segment.label}
              className="flex items-center justify-between gap-3 rounded-xl bg-[#F7FAF5] px-3 py-2"
            >
              <span className="inline-flex items-center gap-2 text-[11px] font-medium text-[#5B6860]">
                <span
                  className="h-2 w-2 rounded-[3px]"
                  style={{ backgroundColor: segment.color }}
                  aria-hidden="true"
                />
                {segment.label}
              </span>
              <span className="tabular-nums text-[11px] font-semibold text-[#18231C]">
                {segment.value}
              </span>
            </div>
          ))}
        </div>
      </div>
    </Card>
  );
};
