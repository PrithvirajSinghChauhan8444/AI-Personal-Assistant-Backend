import React from 'react';
import {
  ArrowRight,
  BookOpen,
  Clock,
  Mail,
  Play,
  RefreshCw,
  ShieldAlert,
} from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { DAILY_ROUTINES } from '../../data/mockRoutines';
import { useWorkspace } from '../../state/WorkspaceContext';
import { DailyCalendarPanel } from './DailyCalendarPanel';
import { TasksWidget } from './TasksWidget';
import { WeatherWidget } from './WeatherWidget';

const ROUTINE_TONES = [
  {
    card: 'bg-[#F0F5F0] hover:bg-[#E3EFE4]',
    play: 'bg-[#E3EFE4] text-[#1E3B2B] group-hover:bg-[#1E3B2B] group-hover:text-white',
    title: 'text-[#18231C]',
  },
  {
    card: 'bg-[#F2F7F4] hover:bg-[#E4EFE8]',
    play: 'bg-[#E4EFE8] text-[#2F5E44] group-hover:bg-[#2F5E44] group-hover:text-white',
    title: 'text-[#18231C]',
  },
  {
    card: 'bg-[#FAF5EB] hover:bg-[#F4EAD8]',
    play: 'bg-[#F4EAD8] text-[#8B5E24] group-hover:bg-[#8B5E24] group-hover:text-white',
    title: 'text-[#4A3212]',
  },
  {
    card: 'bg-[#F0F5F0] hover:bg-[#E3EFE4]',
    play: 'bg-[#E3EFE4] text-[#1E3B2B] group-hover:bg-[#1E3B2B] group-hover:text-white',
    title: 'text-[#18231C]',
  },
];

export const DailyHubView: React.FC = () => {
  const {
    submitPrompt,
    pendingApprovalCount,
    setActiveRoute,
    config,
    assignments,
    lastGoogleSyncLabel,
    syncGoogleWorkspace,
  } = useWorkspace();

  const firstName = config.userName.trim().split(' ')[0] || 'there';

  return (
    <section className="me2-scroll flex min-h-0 flex-1 flex-col overflow-y-auto bg-[#ECEEE9] px-4 py-3.5 sm:px-5 lg:overflow-hidden lg:bg-transparent lg:px-1 lg:py-1">
      <div className="mx-auto flex w-full max-w-[1360px] min-h-0 flex-1 flex-col gap-3.5">
        {/* Compact Header */}
        <header className="flex shrink-0 flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <h1 className="text-xl font-bold tracking-tight text-[#18231C] sm:text-2xl">
              Good afternoon, {firstName}
            </h1>
            <span className="hidden rounded-full bg-[#E3EFE4] px-2.5 py-0.5 text-[11px] font-semibold text-[#1E3B2B] sm:inline-flex">
              Sat, Dec 6
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button variant="secondary" size="sm" onClick={syncGoogleWorkspace}>
              <RefreshCw className="h-3.5 w-3.5 text-[#2F5E44]" aria-hidden="true" />
              <span className="tabular-nums">{lastGoogleSyncLabel}</span>
            </Button>
            {pendingApprovalCount > 0 && (
              <Button
                variant="primary"
                size="sm"
                onClick={() => setActiveRoute('approvals')}
              >
                <ShieldAlert className="h-3.5 w-3.5" aria-hidden="true" />
                <span className="tabular-nums">
                  {pendingApprovalCount} waiting for OK
                </span>
              </Button>
            )}
          </div>
        </header>

        {/* Full-Height Balanced Bento Grid */}
        <div className="grid grid-cols-1 gap-3.5 lg:min-h-0 lg:flex-1 lg:grid-cols-12">
          {/* Left Column (8 cols): Calendar (top) + Inbox & Deadlines Bento Row (bottom) */}
          <div className="flex flex-col gap-3.5 lg:min-h-0 lg:col-span-8">
            <DailyCalendarPanel />

            {/* Bottom Bento Row filling space cleanly */}
            <div className="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:min-h-0 lg:flex-1">
              {/* Inbox Highlights */}
              <Card
                padding="sm"
                className="flex flex-col justify-between bg-gradient-to-br from-[#FFFBF5] via-white to-white"
              >
                <div>
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2">
                      <span className="inline-flex h-6 w-6 items-center justify-center rounded-lg bg-[#FFF3E0] text-[#E65100]">
                        <Mail className="h-3.5 w-3.5" aria-hidden="true" />
                      </span>
                      <h2 className="text-sm font-bold text-[#7C2D12]">
                        Urgent Inbox
                      </h2>
                    </div>
                    <Badge tone="amber">2 urgent</Badge>
                  </div>

                  <div className="mt-2.5 space-y-1.5">
                    <div className="flex items-center justify-between gap-2 rounded-2xl bg-[#FFF7ED]/70 px-3 py-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-semibold text-[#141829]">
                          Prof. Miller · Final Submission
                        </div>
                        <div className="truncate text-[11px] text-[#6B728E]">
                          Confirmation reply draft ready
                        </div>
                      </div>
                      <Badge tone="iris">Draft</Badge>
                    </div>
                    <div className="flex items-center justify-between gap-2 rounded-2xl bg-[#FFF7ED]/70 px-3 py-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-semibold text-[#141829]">
                          City Power · Electricity Bill
                        </div>
                        <div className="truncate text-[11px] text-[#6B728E]">
                          $64.20 · Reminder added
                        </div>
                      </div>
                      <Badge tone="amber">Due Dec 3</Badge>
                    </div>
                  </div>
                </div>

                <button
                  type="button"
                  onClick={() =>
                    submitPrompt(
                      'Summarize my urgent emails today and show any pending reply drafts.',
                      'productivity'
                    )
                  }
                  className="mt-2 inline-flex items-center gap-1 text-xs font-semibold text-[#B45309] hover:text-[#7C2D12] cursor-pointer"
                >
                  <span>Triage inbox with Me2</span>
                  <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </Card>

              {/* Coursework & Deadlines */}
              <Card
                padding="sm"
                className="flex flex-col justify-between bg-gradient-to-br from-[#F4F8F4] via-white to-white"
              >
                <div>
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2">
                      <span className="inline-flex h-6 w-6 items-center justify-center rounded-lg bg-[#E3EFE4] text-[#1E3B2B]">
                        <BookOpen className="h-3.5 w-3.5" aria-hidden="true" />
                      </span>
                      <h2 className="text-sm font-bold text-[#18231C]">
                        Upcoming Deadlines
                      </h2>
                    </div>
                    <Badge tone="emerald">{assignments.length} items</Badge>
                  </div>

                  <div className="mt-2.5 space-y-1.5">
                    {assignments.slice(0, 2).map((item) => (
                      <div
                        key={item.id}
                        className="flex items-center justify-between gap-2 rounded-2xl bg-[#F3F6F2] px-3 py-2"
                      >
                        <div className="min-w-0">
                          <div className="truncate text-xs font-semibold text-[#18231C]">
                            {item.title}
                          </div>
                          <div className="truncate text-[11px] text-[#5B6860]">
                            {item.courseName} · {item.dueLabel}
                          </div>
                        </div>
                        <Badge
                          tone={
                            item.status === 'due_soon'
                              ? 'amber'
                              : item.status === 'submitted'
                              ? 'emerald'
                              : 'neutral'
                          }
                        >
                          {item.status === 'due_soon'
                            ? 'Due Soon'
                            : item.status === 'submitted'
                            ? 'Done'
                            : 'Upcoming'}
                        </Badge>
                      </div>
                    ))}
                  </div>
                </div>

                <button
                  type="button"
                  onClick={() => setActiveRoute('schedule')}
                  className="mt-2 inline-flex items-center gap-1 text-xs font-semibold text-[#1E3B2B] hover:text-[#2F5E44] cursor-pointer"
                >
                  <span>View all deadlines</span>
                  <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </Card>
            </div>
          </div>

          {/* Right Column (4 cols): Weather (Amber) + Tasks (Teal, flex-1) + Quick Routines (Triad) */}
          <div className="flex flex-col gap-3.5 lg:min-h-0 lg:col-span-4">
            <div className="shrink-0">
              <WeatherWidget />
            </div>

            <div className="lg:min-h-0 lg:flex-1">
              <TasksWidget showFullLink />
            </div>

            <Card
              padding="sm"
              className="shrink-0 bg-white"
            >
              <div className="mb-2 flex items-center justify-between">
                <h2 className="text-sm font-bold text-[#18231C]">
                  Quick Routines
                </h2>
                <span className="text-[11px] font-medium text-[#6E7B73]">
                  1-click run
                </span>
              </div>
              <div className="grid grid-cols-2 gap-2">
                {DAILY_ROUTINES.map((routine, idx) => {
                  const tone = ROUTINE_TONES[idx % ROUTINE_TONES.length];
                  return (
                    <button
                      key={routine.id}
                      type="button"
                      onClick={() => submitPrompt(routine.prompt, routine.helper)}
                      className={`group flex items-center justify-between gap-1.5 rounded-2xl px-2.5 py-2 text-left transition-colors cursor-pointer ${tone.card}`}
                    >
                      <div className="flex min-w-0 items-center gap-2">
                        <HelperAvatar helperId={routine.helper} size="xs" />
                        <div className="min-w-0">
                          <div
                            className={`line-clamp-2 text-[11px] font-semibold leading-tight ${tone.title}`}
                          >
                            {routine.title}
                          </div>
                          <div className="mt-0.5 flex items-center gap-1 text-[10px] tabular-nums text-[#545B68]">
                            <Clock className="h-2.5 w-2.5" aria-hidden="true" />
                            {routine.estimatedTime}
                          </div>
                        </div>
                      </div>
                      <span
                        className={`inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full transition-colors ${tone.play}`}
                      >
                        <Play className="h-2.5 w-2.5" aria-hidden="true" />
                      </span>
                    </button>
                  );
                })}
              </div>
            </Card>
          </div>
        </div>
      </div>
    </section>
  );
};
