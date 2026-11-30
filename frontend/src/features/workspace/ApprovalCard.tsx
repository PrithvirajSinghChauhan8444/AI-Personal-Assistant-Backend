import React from 'react';
import { Check, X } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { HELPER_MAP } from '../../data/helpers';
import type { ApprovalRequest } from '../../types/chat';

interface ApprovalCardProps {
  approval: ApprovalRequest;
  onApprove: () => void;
  onDecline: () => void;
}

export const ApprovalCard: React.FC<ApprovalCardProps> = ({
  approval,
  onApprove,
  onDecline,
}) => {
  const helper = HELPER_MAP[approval.helper] ?? HELPER_MAP.auto;
  const isPending = approval.status === 'pending';

  return (
    <div
      className={`mt-3 rounded-2xl border p-4 transition-all duration-200 ${
        isPending
          ? 'border-[#F0CE89] bg-[#FFFDF7]'
          : approval.status === 'approved'
          ? 'border-[#CBEAD9] bg-[#F7FCF9]'
          : 'border-[#E5E8EE] bg-[#F8F9FB]'
      }`}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <img
            src="/icons/shield-approval.png"
            alt=""
            aria-hidden="true"
            className="h-6 w-6 shrink-0 object-contain"
          />
          <span className="text-sm font-semibold text-[#12151C]">
            {approval.actionTitle}
          </span>
        </div>

        <div className="flex items-center gap-1.5">
          <HelperAvatar
            helperId={approval.helper}
            size="xs"
            showLabel
            motion={isPending ? 'alert' : 'static'}
          />
          {isPending ? (
            <Badge tone={approval.risk === 'HIGH' ? 'rose' : 'amber'}>
              {approval.risk === 'HIGH' ? 'Needs OK · High Impact' : 'Needs 1-Click OK'}
            </Badge>
          ) : approval.status === 'approved' ? (
            <Badge tone="emerald">Approved</Badge>
          ) : (
            <Badge tone="neutral">Cancelled</Badge>
          )}
        </div>
      </div>

      <p className="mt-2 text-[13px] leading-relaxed text-[#545B68]">
        {approval.summary}
      </p>

      <dl className="mt-3 grid grid-cols-1 gap-1.5 rounded-xl border border-[#E5E8EE] bg-white px-3 py-2.5 text-xs sm:grid-cols-2">
        {approval.details.map((row) => (
          <div key={row.label} className="min-w-0">
            <dt className="text-[11px] font-medium text-[#767D8A]">{row.label}</dt>
            <dd className="truncate font-medium text-[#12151C]" title={row.value}>
              {row.value}
            </dd>
          </div>
        ))}
      </dl>

      {isPending && (
        <div className="mt-3.5 flex flex-wrap items-center justify-between gap-2">
          <span className="text-[11.5px] text-[#767D8A]">
            Safe check via {helper.name} · Nothing runs without your click
          </span>
          <div className="flex items-center gap-2">
            <Button variant="secondary" size="sm" onClick={onDecline}>
              <X className="h-3.5 w-3.5" aria-hidden="true" />
              Decline
            </Button>
            <Button variant="primary" size="sm" onClick={onApprove}>
              <Check className="h-3.5 w-3.5" aria-hidden="true" />
              Approve & Run
            </Button>
          </div>
        </div>
      )}
    </div>
  );
};
