import React, { useState } from 'react';
import {
  Activity,
  Bell,
  Brain,
  CalendarDays,
  ChevronDown,
  ChevronUp,
  Compass,
  FolderArchive,
  FolderOpen,
  Globe,
  Home,
  Mail,
  Plug,
  Settings,
  ShieldCheck,
  Sparkles,
  Sun,
  X,
} from 'lucide-react';
import { Me2Emblem } from '../ui/Me2Emblem';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { HelperId } from '../../types/agent';
import type { NavRoute } from '../../types/navigation';

interface SidebarNavProps {
  onCloseMobile?: () => void;
}

export const SidebarNav: React.FC<SidebarNavProps> = ({ onCloseMobile }) => {
  const {
    activeRoute,
    setActiveRoute,
    createNewChat,
    setSelectedHelper,
    setHistoryMode,
    historyMode,
    pendingApprovalCount,
    unreadNotificationCount,
    config,
    setConfigTab,
  } = useWorkspace();

  const [helpersOpen, setHelpersOpen] = useState(true);

  const badgeCount = pendingApprovalCount + unreadNotificationCount;
  const initials = config.userName
    .split(/\s+/)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('');

  const handleNavClick = (route: NavRoute) => {
    if (historyMode === 'expanded') {
      setHistoryMode('compact');
    }
    if (route === 'home') {
      createNewChat();
    } else {
      setActiveRoute(route);
    }
    onCloseMobile?.();
  };

  const handleQuickHelper = (helperId: HelperId) => {
    setSelectedHelper(helperId);
    if (historyMode === 'expanded') {
      setHistoryMode('compact');
    }
    setActiveRoute('home');
    onCloseMobile?.();
  };

  const navItems: {
    id: NavRoute;
    label: string;
    icon: React.ComponentType<{ className?: string }>;
    badge?: number;
  }[] = [
    { id: 'home', label: 'Home', icon: Home },
    { id: 'daily', label: 'Daily Hub', icon: Sun },
    { id: 'schedule', label: 'Schedule & Courses', icon: CalendarDays },
    { id: 'artifacts', label: 'Artifacts & Files', icon: FolderArchive },
    {
      id: 'approvals',
      label: 'Notifications',
      icon: Bell,
      badge: badgeCount > 0 ? badgeCount : undefined,
    },
    { id: 'memory', label: 'Memory Vault', icon: Brain },
    { id: 'integrations', label: 'Connections', icon: Plug },
    { id: 'evals', label: 'Evals', icon: Activity },
    { id: 'config', label: 'Config', icon: Settings },
  ];

  const quickHelpers: {
    id: HelperId;
    label: string;
    icon: React.ComponentType<{ className?: string }>;
  }[] = [
    { id: 'productivity', label: 'Inbox & Schedule', icon: Mail },
    { id: 'system', label: 'Files & Desktop', icon: FolderOpen },
    { id: 'research', label: 'Web & Research', icon: Compass },
    { id: 'browser', label: 'Web Errands', icon: Globe },
  ];

  return (
    <aside className="flex h-full w-[240px] lg:w-[224px] xl:w-[244px] shrink-0 flex-col justify-between border-r border-[#E5E8EE] bg-[#F7F8FA] px-3 py-4">
      <div className="min-h-0 flex-1 overflow-y-auto me2-scroll">
        {/* Brand Header */}
        <div className="flex items-center justify-between px-2 pb-4">
          <button
            type="button"
            onClick={() => handleNavClick('home')}
            className="flex items-center gap-2.5 text-left cursor-pointer"
          >
            <Me2Emblem variant="mark" className="h-7 w-7" />
            <span className="text-[17px] font-bold tracking-tight text-[#12151C]">
              Me2
            </span>
          </button>

          {onCloseMobile && (
            <button
              type="button"
              onClick={onCloseMobile}
              aria-label="Close navigation"
              className="rounded-lg p-1 text-[#545B68] hover:bg-[#E5E8EE] lg:hidden cursor-pointer"
            >
              <X className="h-4 w-4" />
            </button>
          )}
        </div>

        {/* Primary Navigation */}
        <nav aria-label="Primary navigation" className="space-y-0.5">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = activeRoute === item.id && historyMode !== 'expanded';
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => handleNavClick(item.id)}
                className={`flex w-full items-center justify-between rounded-xl px-3 py-2 text-[13.5px] transition-colors cursor-pointer ${
                  active
                    ? 'border border-[#E5E8EE] bg-white font-semibold text-[#12151C] shadow-[0_1px_2px_rgba(18,21,28,0.05)]'
                    : 'border border-transparent font-medium text-[#545B68] hover:bg-[#EFF1F5] hover:text-[#12151C]'
                }`}
              >
                <span className="flex items-center gap-2.5 truncate">
                  <Icon
                    className={`h-4 w-4 shrink-0 ${
                      active ? 'text-[#12151C]' : 'text-[#6A7180]'
                    }`}
                    aria-hidden="true"
                  />
                  <span className="truncate">{item.label}</span>
                </span>

                {item.badge !== undefined && (
                  <span className="ml-1.5 inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full bg-[#14171F] px-1.5 text-[11px] font-semibold tabular-nums text-white">
                    {item.badge}
                  </span>
                )}
              </button>
            );
          })}
        </nav>

        {/* Collapsible Helpers Group */}
        <div className="mt-5 border-t border-[#E5E8EE] pt-3.5">
          <button
            type="button"
            onClick={() => setHelpersOpen((prev) => !prev)}
            className="flex w-full items-center justify-between px-3 py-1.5 text-xs font-semibold text-[#12151C] hover:text-[#4B42B2] cursor-pointer"
          >
            <span>Quick helpers</span>
            {helpersOpen ? (
              <ChevronUp className="h-3.5 w-3.5 text-[#545B68]" />
            ) : (
              <ChevronDown className="h-3.5 w-3.5 text-[#545B68]" />
            )}
          </button>

          {helpersOpen && (
            <div className="me2-animate-view mt-1 space-y-0.5">
              {quickHelpers.map((helper) => {
                const Icon = helper.icon;
                return (
                  <button
                    key={helper.id}
                    type="button"
                    onClick={() => handleQuickHelper(helper.id)}
                    className="flex w-full items-center gap-2.5 rounded-xl px-3 py-1.5 text-[13px] font-medium text-[#545B68] transition-colors hover:bg-[#EFF1F5] hover:text-[#12151C] cursor-pointer"
                  >
                    <Icon className="h-4 w-4 shrink-0 text-[#6A7180]" aria-hidden="true" />
                    <span className="truncate">{helper.label}</span>
                  </button>
                );
              })}
              <button
                type="button"
                onClick={() => handleNavClick('helpers')}
                className={`flex w-full items-center gap-2.5 rounded-xl px-3 py-1.5 text-[13px] transition-colors cursor-pointer ${
                  activeRoute === 'helpers'
                    ? 'bg-white font-semibold text-[#12151C]'
                    : 'font-medium text-[#545B68] hover:bg-[#EFF1F5] hover:text-[#12151C]'
                }`}
              >
                <Sparkles className="h-4 w-4 shrink-0 text-[#6A7180]" aria-hidden="true" />
                <span className="truncate">All helpers</span>
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Bottom Profile & Safety Card */}
      <div className="mt-3 rounded-2xl border border-[#D4DAE3] bg-[#DFE4EC] p-3">
        <div className="flex items-center gap-2.5">
          <div className="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#14171F] text-xs font-semibold text-white">
            {initials || 'ME'}
            <span
              className="absolute right-0 bottom-0 h-2.5 w-2.5 rounded-full border-2 border-[#DFE4EC] bg-[#1D9A64]"
              aria-hidden="true"
            />
          </div>
          <div className="min-w-0">
            <div className="truncate text-[13px] font-semibold text-[#12151C]">
              {config.userName}
            </div>
            <div className="truncate text-[11px] text-[#4A515E]">
              {config.useLocalOllama ? 'Local Private Mode' : config.userHandle}
            </div>
          </div>
        </div>

        <button
          type="button"
          onClick={() => {
            setConfigTab('safety');
            handleNavClick('config');
          }}
          className="mt-2.5 flex w-full items-center gap-2 rounded-full bg-[#EEF1F6] px-2.5 py-1.5 text-xs font-semibold text-[#12151C] shadow-[0_1px_2px_rgba(18,21,28,0.06)] transition-colors hover:bg-white cursor-pointer"
        >
          <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[#14171F] text-white">
            <ShieldCheck className="h-3 w-3" aria-hidden="true" />
          </span>
          <span className="truncate">
            {config.safetyMode === 'supervised'
              ? 'Safety: Supervised'
              : config.safetyMode === 'read_only'
              ? 'Safety: Read-Only'
              : 'Safety: Auto-Safe'}
          </span>
        </button>
      </div>
    </aside>
  );
};
