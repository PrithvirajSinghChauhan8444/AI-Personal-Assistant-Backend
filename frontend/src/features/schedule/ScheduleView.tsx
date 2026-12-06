import React from 'react';
import { BookOpen, RefreshCw, Sparkles } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { useWorkspace } from '../../state/WorkspaceContext';
import { CalendarWidget } from '../daily/CalendarWidget';
import { TasksWidget } from '../daily/TasksWidget';
import { CourseWorkloadCard } from './CourseWorkloadCard';

export const ScheduleView: React.FC = () => {
  const {
    assignments,
    submitPrompt,
    lastGoogleSyncLabel,
    syncGoogleWorkspace,
  } = useWorkspace();

  return (
    <section className="me2-scroll flex-1 overflow-y-auto bg-[#F8F9FB] px-4 py-5 sm:px-6 lg:px-8 lg:py-6">
      <div className="mx-auto max-w-5xl">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-xl font-semibold tracking-tight text-[#12151C] sm:text-2xl">
              Schedule, Tasks & Courses
            </h1>
            <p className="mt-1 text-sm text-[#545B68]">
              Manage Google Calendar events, personal Tasks checklists, and Classroom deadlines in one calm view.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" size="sm" onClick={syncGoogleWorkspace}>
              <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
              <span className="tabular-nums">{lastGoogleSyncLabel}</span>
            </Button>
            <Button
              variant="primary"
              size="sm"
              onClick={() =>
                submitPrompt(
                  'Plan my week around my calendar events, open tasks, and upcoming Classroom deadlines.',
                  'productivity'
                )
              }
            >
              <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
              Plan my week
            </Button>
          </div>
        </header>

        <CourseWorkloadCard assignments={assignments} />

        <div className="mt-5 grid grid-cols-1 gap-5 lg:grid-cols-2">
          <CalendarWidget />
          <TasksWidget />
        </div>

        {/* Google Classroom Assignments */}
        <Card className="mt-5 bg-white">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <BookOpen className="h-4 w-4 text-[#4B42B2]" aria-hidden="true" />
              <h2 className="text-sm font-semibold text-[#12151C]">
                Google Classroom Coursework
              </h2>
            </div>
            <Badge tone="neutral">University Gmail synced</Badge>
          </div>

          <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-3">
            {assignments.map((item) => (
              <div
                key={item.id}
                className="flex flex-col justify-between rounded-xl border border-[#E5E8EE] bg-[#F8F9FB] p-3.5"
              >
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-[11px] font-medium text-[#545B68]">
                      {item.courseName}
                    </span>
                    <Badge
                      tone={
                        item.status === 'due_soon'
                          ? 'amber'
                          : item.status === 'submitted'
                          ? 'emerald'
                          : 'neutral'
                      }
                    >
                      {item.dueLabel}
                    </Badge>
                  </div>
                  <h3 className="mt-2 text-xs font-semibold leading-snug text-[#12151C]">
                    {item.title}
                  </h3>
                </div>

                {item.status !== 'submitted' && (
                  <Button
                    variant="secondary"
                    size="sm"
                    className="mt-3 w-full"
                    onClick={() =>
                      submitPrompt(
                        `Help me break down "${item.title}" for ${item.courseName} due ${item.dueLabel} and schedule prep time.`,
                        'productivity'
                      )
                    }
                  >
                    Prepare checklist
                  </Button>
                )}
              </div>
            ))}
          </div>
        </Card>
      </div>
    </section>
  );
};
