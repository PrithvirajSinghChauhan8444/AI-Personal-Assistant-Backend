import React from 'react';
import { Calendar, FileText, Folder, Globe, Mail } from 'lucide-react';
import { HelperAvatar } from '../../components/ui/HelperAvatar';
import { Me2Emblem } from '../../components/ui/Me2Emblem';
import { HELPER_MAP } from '../../data/helpers';
import type { ChatMessage, MessageAttachment } from '../../types/chat';
import { ApprovalCard } from './ApprovalCard';
import { PlanStepList } from './PlanStepList';

interface MessageBubbleProps {
  message: ChatMessage;
  onApprove: (approvalId: string) => void;
  onDecline: (approvalId: string) => void;
  onFollowUp: (prompt: string) => void;
}

const ATTACHMENT_ICONS: Record<
  MessageAttachment['kind'],
  React.ComponentType<{ className?: string }>
> = {
  email_draft: Mail,
  document: FileText,
  calendar: Calendar,
  web_snapshot: Globe,
  folder: Folder,
};

const ATTACHMENT_TONES: Record<MessageAttachment['kind'], string> = {
  email_draft: 'bg-[#E8EAF6] text-[#283593]',
  document: 'bg-[#E8EAF6] text-[#303F9F]',
  calendar: 'bg-[#E8EAF6] text-[#1A237E]',
  web_snapshot: 'bg-[#E8EAF6] text-[#3949AB]',
  folder: 'bg-[#E8EAF6] text-[#283593]',
};

export const MessageBubble: React.FC<MessageBubbleProps> = ({
  message,
  onApprove,
  onDecline,
  onFollowUp,
}) => {
  if (message.role === 'user') {
    return (
      <div className="me2-animate-message flex justify-end">
        <div className="max-w-[82%] rounded-2xl rounded-tr-md bg-[#1E3B2B] px-4 py-3 text-sm leading-relaxed text-white shadow-[0_2px_10px_rgba(30,59,43,0.16)] sm:max-w-[70%]">
          <p className="whitespace-pre-line">{message.content}</p>
          {message.attachments && message.attachments.length > 0 && (
            <div className="mt-2 flex flex-wrap gap-1.5">
              {message.attachments.map((att) => (
                <span
                  key={att.id}
                  className="inline-flex items-center gap-1 rounded-lg bg-white/15 px-2 py-0.5 text-xs text-white/95"
                >
                  <FileText className="h-3 w-3" aria-hidden="true" />
                  {att.name}
                </span>
              ))}
            </div>
          )}
          <div className="mt-1.5 text-right text-[11px] text-white/60">
            {message.timestamp}
          </div>
        </div>
      </div>
    );
  }

  const helper = message.helper ? HELPER_MAP[message.helper] : HELPER_MAP.auto;

  return (
    <div className="me2-animate-message flex items-start gap-3">
      <div className="mt-0.5 shrink-0">
        <Me2Emblem variant="mark" className="h-7 w-7" />
      </div>

      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm font-semibold text-[#12151C]">Me2</span>
          {message.helper && message.helper !== 'auto' && (
            <HelperAvatar helperId={message.helper} size="xs" showLabel />
          )}
          <span className="text-xs text-[#767D8A]">{message.timestamp}</span>
        </div>

        <div className="mt-1.5 max-w-[68ch] text-[14px] leading-relaxed text-[#1E2330] whitespace-pre-line">
          {message.content}
        </div>

        {message.planSteps && message.planSteps.length > 0 && (
          <PlanStepList steps={message.planSteps} />
        )}

        {message.approval && (
          <ApprovalCard
            approval={message.approval}
            onApprove={() => onApprove(message.approval!.id)}
            onDecline={() => onDecline(message.approval!.id)}
          />
        )}

        {message.attachments && message.attachments.length > 0 && (
          <div className="mt-3 flex flex-wrap gap-2">
            {message.attachments.map((att) => {
              const Icon = ATTACHMENT_ICONS[att.kind] ?? FileText;
              const tone = ATTACHMENT_TONES[att.kind] ?? 'bg-[#EEF0FA] text-[#4B42B2]';
              return (
                <div
                  key={att.id}
                  className="flex items-center gap-2.5 rounded-xl border border-indigo-100 bg-white px-3 py-2 text-xs shadow-[0_1px_3px_rgba(79,70,229,0.05)]"
                >
                  <span className={`flex h-7 w-7 items-center justify-center rounded-lg ${tone}`}>
                    <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                  </span>
                  <div className="min-w-0">
                    <div className="font-medium text-[#12151C]">{att.name}</div>
                    <div className="text-[11px] text-[#767D8A]">{att.meta}</div>
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {message.followUpSuggestions && message.followUpSuggestions.length > 0 && (
          <div className="mt-3 flex flex-wrap gap-1.5">
            {message.followUpSuggestions.map((suggestion) => (
              <button
                key={suggestion}
                type="button"
                onClick={() => onFollowUp(suggestion)}
                className="rounded-full border border-[#E5E8EE] bg-white px-3 py-1 text-xs font-medium text-[#545B68] transition-colors hover:border-[#CFD5E0] hover:bg-[#F8F9FB] hover:text-[#12151C] cursor-pointer"
              >
                {suggestion}
              </button>
            ))}
          </div>
        )}

        {helper && null}
      </div>
    </div>
  );
};
