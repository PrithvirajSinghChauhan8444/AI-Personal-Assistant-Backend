import React from 'react';
import { ArrowUpRight, Check, X } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import type { ApprovalRequest } from '../../types/chat';

interface ApprovalQueueItemProps {
  sessionTitle: string;
  approval: ApprovalRequest;
  onApprove: () => void;
  onDecline: () => void;
  onOpenSession: () => void;
}

export const ApprovalQueueItem: React.FC<ApprovalQueueItemProps> = ({
  sessionTitle,
  approval,
  onApprove,
  onDecline,
  onOpenSession,
}) => {
  return (
    <Card className="border-[#F0CE89] bg-[#FFFDF8]">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2.5">
          <span className="mt-0.5 flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#FEF3DC]">
            <img
              src="/icons/shield-approval.png"
              alt=""
              aria-hidden="true"
              className="h-6 w-6 object-contain"
            />
          </span>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-sm font-semibold text-[#12151C]">
                {approval.actionTitle}
              </h3>
              <HelperAvatar helperId={approval.helper} size="xs" showLabel />
              <Badge tone={approval.risk === 'HIGH' ? 'rose' : 'amber'}>
                {approval.risk} impact
              </Badge>
            </div>
            <p className="mt-1 text-xs text-[#545B68]">
              From <span className="font-medium text-[#12151C]">{sessionTitle}</span> ·{' '}
              {approval.createdAt}
            </p>
          </div>
        </div>

        <Button variant="ghost" size="sm" onClick={onOpenSession}>
          View chat
          <ArrowUpRight className="h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      </div>

      <p className="mt-3 text-[13px] leading-relaxed text-[#545B68]">
        {approval.summary}
      </p>

      <div className="mt-3 grid grid-cols-1 gap-2 rounded-xl border border-[#E5E8EE] bg-white p-3 text-xs sm:grid-cols-2">
        {approval.details.map((row) => (
          <div key={row.label} className="min-w-0">
            <div className="text-[11px] text-[#767D8A]">{row.label}</div>
            <div className="truncate font-medium text-[#12151C]">{row.value}</div>
          </div>
        ))}
      </div>

      <div className="mt-4 flex flex-wrap justify-end gap-2">
        <Button variant="secondary" size="sm" onClick={onDecline}>
          <X className="h-3.5 w-3.5" aria-hidden="true" />
          Decline
        </Button>
        <Button variant="primary" size="sm" onClick={onApprove}>
          <Check className="h-3.5 w-3.5" aria-hidden="true" />
          Approve & Run
        </Button>
      </div>
    </Card>
  );
};
