import React from 'react';
import { Calendar, FolderOpen, Mail, Send } from 'lucide-react';
import { Badge } from '../../components/ui/Badge';
import { Button } from '../../components/ui/Button';
import { Card } from '../../components/ui/Card';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { ConnectedAccount } from '../../types/config';

const PROVIDER_ICON: Record<
  ConnectedAccount['provider'],
  React.ComponentType<{ className?: string }>
> = {
  Gmail: Mail,
  'Google Calendar': Calendar,
  'Google Classroom': Calendar,
  Telegram: Send,
  'Local Workspace': FolderOpen,
};

export const AccountsPanel: React.FC = () => {
  const { config, updateConfig } = useWorkspace();

  const toggleAccountStatus = (id: string) => {
    updateConfig({
      connectedAccounts: config.connectedAccounts.map((acc) =>
        acc.id === id
          ? {
              ...acc,
              status: acc.status === 'connected' ? 'paused' : 'connected',
              lastSync: acc.status === 'connected' ? 'Paused' : 'Ready (mock)',
            }
          : acc
      ),
    });
  };

  return (
    <Card className="bg-white">
      <h3 className="text-sm font-semibold text-[#12151C]">
        Connected Accounts & Channels
      </h3>
      <p className="mt-1 text-xs text-[#545B68]">
        Accounts and local folders Me2 can check when helping with your day (wireframe preview state).
      </p>

      <div className="mt-4 divide-y divide-[#F0F2F5]">
        {config.connectedAccounts.map((acc) => {
          const Icon = PROVIDER_ICON[acc.provider] ?? Mail;
          return (
            <div
              key={acc.id}
              className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
            >
              <div className="flex items-center gap-3 min-w-0">
                <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-[#F0F2F5] text-[#12151C]">
                  <Icon className="h-4 w-4" aria-hidden="true" />
                </span>
                <div className="min-w-0">
                  <div className="flex items-center gap-2">
                    <span className="text-xs font-semibold text-[#12151C]">
                      {acc.label}
                    </span>
                    <Badge tone={acc.status === 'connected' ? 'emerald' : 'neutral'}>
                      {acc.status === 'connected' ? 'Connected' : 'Paused'}
                    </Badge>
                  </div>
                  <div className="truncate text-[11.5px] text-[#767D8A]">
                    {acc.identifier} · {acc.lastSync}
                  </div>
                </div>
              </div>

              <Button
                variant="secondary"
                size="sm"
                onClick={() => toggleAccountStatus(acc.id)}
              >
                {acc.status === 'connected' ? 'Pause' : 'Enable'}
              </Button>
            </div>
          );
        })}
      </div>
    </Card>
  );
};
