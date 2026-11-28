import React from 'react';
import { RefreshCw, ShieldAlert } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { DAILY_ROUTINES } from '../../data/mockRoutines';
import { useWorkspace } from '../../state/WorkspaceContext';
import { CalendarWidget } from './CalendarWidget';
import { RoutineCard } from './RoutineCard';
import { TasksWidget } from './TasksWidget';

export const DailyHubView: React.FC = () => {
  const {
    submitPrompt,
    pendingApprovalCount,
    setActiveRoute,
    config,
    scheduleEvents,
    tasks,
    lastGoogleSyncLabel,
    syncGoogleWorkspace,
  } = useWorkspace();

  const firstName = config.userName.trim().split(' ')[0] || 'there';
  const openTasks = tasks.filter((t) => !t.completed).length;

  return (
    <section className="me2-scroll flex-1 overflow-y-auto bg-[#F8F9FB] px-4 py-5 sm:px-6 lg:px-8 lg:py-6">
      <div className="mx-auto max-w-5xl">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-xl font-semibold tracking-tight text-[#12151C] sm:text-2xl">
              Today for {firstName}
            </h1>
            <p className="mt-1 text-sm text-[#545B68]">
              Your Google Calendar, Tasks, inbox highlights, and one-click everyday routines.
            </p>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" size="sm" onClick={syncGoogleWorkspace}>
              <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
              <span className="tabular-nums">{lastGoogleSyncLabel}</span>
            </Button>
            {pendingApprovalCount > 0 && (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setActiveRoute('approvals')}
              >
                <ShieldAlert className="h-4 w-4 text-[#9A5D07]" aria-hidden="true" />
                <span className="tabular-nums">
                  {pendingApprovalCount} waiting for OK
                </span>
              </Button>
            )}
          </div>
        </header>

        {/* Active radar summary */}
        <div className="mt-5 grid grid-cols-1 gap-3.5 sm:grid-cols-3">
          <Card padding="sm" className="bg-white">
            <div className="flex items-center justify-between">
              <span className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-[#E8F3FF]">
                <img
                  src="/icons/starter-inbox.png"
                  alt=""
                  aria-hidden="true"
                  className="h-6 w-6 object-contain"
                />
              </span>
              <Badge tone="iris">Mail Watcher On</Badge>
            </div>
            <div className="mt-3 text-lg font-semibold tabular-nums text-[#12151C]">
              2 urgent emails
            </div>
            <p className="mt-0.5 text-xs text-[#545B68]">
              Prof. Miller submission thread & Dec 3 electricity bill
            </p>
          </Card>

          <Card padding="sm" className="bg-white">
            <div className="flex items-center justify-between">
              <span className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-[#E6F6EE]">
                <img
                  src="/icons/calendar-widget.png"
                  alt=""
                  aria-hidden="true"
                  className="h-6 w-6 object-contain"
                />
              </span>
              <Badge tone="emerald">Google Synced</Badge>
            </div>
            <div className="mt-3 text-lg font-semibold tabular-nums text-[#12151C]">
              {scheduleEvents.length} events · {openTasks} tasks
            </div>
            <p className="mt-0.5 text-xs text-[#545B68]">
              Morning focus blocks kept free per your Memory rule
            </p>
          </Card>

          <Card padding="sm" className="bg-white">
            <div className="flex items-center justify-between">
              <span className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-[#FEF3DC]">
                <img
                  src="/icons/shield-approval.png"
                  alt=""
                  aria-hidden="true"
                  className="h-6 w-6 object-contain"
                />
              </span>
              <Badge tone={pendingApprovalCount > 0 ? 'amber' : 'emerald'}>
                {pendingApprovalCount > 0 ? 'Action Ready' : 'All Clear'}
              </Badge>
            </div>
            <div className="mt-3 text-lg font-semibold tabular-nums text-[#12151C]">
              {pendingApprovalCount} pending checks
            </div>
            <p className="mt-0.5 text-xs text-[#545B68]">
              Drafts & file moves paused safely until you click Approve
            </p>
          </Card>
        </div>

        {/* Google Calendar & Google Tasks directly on Dashboard */}
        <div className="mt-6 grid grid-cols-1 gap-4 lg:grid-cols-2">
          <CalendarWidget maxItems={4} showFullLink />
          <TasksWidget maxItems={4} showFullLink />
        </div>

        <h2 className="mt-8 text-base font-semibold text-[#12151C]">
          One-click everyday routines
        </h2>
        <p className="mt-1 text-xs text-[#545B68]">
          Click any routine to launch it in the workspace with live step-by-step progress.
        </p>

        <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
          {DAILY_ROUTINES.map((routine) => (
            <RoutineCard
              key={routine.id}
              routine={routine}
              onRun={(item) => submitPrompt(item.prompt, item.helper)}
            />
          ))}
        </div>
      </div>
    </section>
  );
};
