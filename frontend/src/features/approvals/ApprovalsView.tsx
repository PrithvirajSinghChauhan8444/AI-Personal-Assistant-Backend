import React from 'react';
import { Bell, Calendar, CheckCheck, Mail, ShieldCheck } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { ApprovalRequest } from '../../types/chat';
import { ApprovalQueueItem } from './ApprovalQueueItem';

interface PendingItem {
  sessionId: string;
  sessionTitle: string;
  approval: ApprovalRequest;
}

export const ApprovalsView: React.FC = () => {
  const {
    sessions,
    resolveApproval,
    selectSession,
    notifications,
    unreadNotificationCount,
    markAllNotificationsRead,
    markNotificationRead,
    submitPrompt,
  } = useWorkspace();

  const pendingItems: PendingItem[] = [];
  for (const session of sessions) {
    for (const msg of session.messages) {
      if (msg.approval && msg.approval.status === 'pending') {
        pendingItems.push({
          sessionId: session.id,
          sessionTitle: session.title,
          approval: msg.approval,
        });
      }
    }
  }

  return (
    <section className="me2-scroll flex-1 overflow-y-auto bg-[#F8F9FB] px-5 py-6 sm:px-8">
      <div className="mx-auto max-w-4xl">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight text-[#12151C]">
              Notifications & Approvals
            </h1>
            <p className="mt-1 text-sm text-[#545B68]">
              Review paused actions before Me2 makes changes, plus proactive inbox alerts.
            </p>
          </div>
          {unreadNotificationCount > 0 && (
            <Button variant="secondary" size="sm" onClick={markAllNotificationsRead}>
              <CheckCheck className="h-3.5 w-3.5" aria-hidden="true" />
              Mark all read
            </Button>
          )}
        </header>

        <div className="mt-6">
          <div className="flex items-center gap-2">
            <h2 className="text-base font-semibold text-[#12151C]">
              Waiting for your 1-click OK
            </h2>
            <Badge tone={pendingItems.length > 0 ? 'amber' : 'emerald'}>
              {pendingItems.length} pending
            </Badge>
          </div>

          <div className="mt-3 space-y-3">
            {pendingItems.length === 0 ? (
              <Card className="flex items-center gap-3 bg-white">
                <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-[#E6F6EE] text-[#116B45]">
                  <ShieldCheck className="h-4.5 w-4.5" aria-hidden="true" />
                </span>
                <div>
                  <div className="text-sm font-semibold text-[#12151C]">
                    No actions waiting right now
                  </div>
                  <p className="text-xs text-[#545B68]">
                    Whenever Me2 stages an email, file move, or form submission, it appears here for one-click sign-off.
                  </p>
                </div>
              </Card>
            ) : (
              pendingItems.map((item) => (
                <ApprovalQueueItem
                  key={item.approval.id}
                  sessionTitle={item.sessionTitle}
                  approval={item.approval}
                  onApprove={() =>
                    resolveApproval(item.sessionId, item.approval.id, 'approved')
                  }
                  onDecline={() =>
                    resolveApproval(item.sessionId, item.approval.id, 'declined')
                  }
                  onOpenSession={() => selectSession(item.sessionId)}
                />
              ))
            )}
          </div>
        </div>

        <div className="mt-8">
          <h2 className="text-base font-semibold text-[#12151C]">
            Proactive activity feed
          </h2>
          <div className="mt-3 space-y-2.5">
            {notifications.map((notif) => (
              <Card
                key={notif.id}
                padding="sm"
                className={`flex flex-wrap items-center justify-between gap-3 ${
                  notif.unread ? 'border-[#CFD5E0] bg-white' : 'bg-[#FAFBFD]'
                }`}
              >
                <div className="flex items-start gap-3 min-w-0">
                  <span
                    className={`mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-xl ${
                      notif.kind === 'inbox'
                        ? 'bg-[#E8F3FF] text-[#1D5BA3]'
                        : notif.kind === 'calendar'
                        ? 'bg-[#E6F6EE] text-[#116B45]'
                        : 'bg-[#FEF3DC] text-[#9A5D07]'
                    }`}
                  >
                    {notif.kind === 'inbox' ? (
                      <Mail className="h-4 w-4" />
                    ) : notif.kind === 'calendar' ? (
                      <Calendar className="h-4 w-4" />
                    ) : (
                      <Bell className="h-4 w-4" />
                    )}
                  </span>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="text-sm font-medium text-[#12151C]">
                        {notif.title}
                      </span>
                      {notif.unread && (
                        <span
                          className="h-2 w-2 rounded-full bg-[#6D63E6]"
                          aria-label="Unread"
                        />
                      )}
                    </div>
                    <p className="mt-0.5 text-xs text-[#545B68]">
                      {notif.description}
                    </p>
                  </div>
                </div>

                <div className="flex items-center gap-2 shrink-0">
                  <span className="text-[11px] tabular-nums text-[#767D8A]">
                    {notif.timeAgo}
                  </span>
                  {notif.sessionId ? (
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        markNotificationRead(notif.id);
                        selectSession(notif.sessionId!);
                      }}
                    >
                      Open
                    </Button>
                  ) : (
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => {
                        markNotificationRead(notif.id);
                        submitPrompt(
                          'Add a calendar reminder for the $64.20 electricity bill due Dec 3.',
                          'productivity'
                        );
                      }}
                    >
                      Handle in chat
                    </Button>
                  )}
                </div>
              </Card>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
};
