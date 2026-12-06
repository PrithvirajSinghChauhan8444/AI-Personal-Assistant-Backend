import React, { useState } from 'react';
import {
  Activity,
  Bell,
  Brain,
  CalendarDays,
  ChevronDown,
  ChevronRight,
  ChevronsUpDown,
  FolderArchive,
  Home,
  Maximize2,
  Pin,
  Plug,
  Plus,
  Search,
  Settings,
  Sparkles,
  Sun,
  X,
} from 'lucide-react';
import { HelperAvatar } from '../ui/HelperAvatar';
import { Me2Emblem } from '../ui/Me2Emblem';
import { useWorkspace } from '../../state/WorkspaceContext';
import type { HelperId } from '../../types/agent';
import type { NavRoute } from '../../types/navigation';

interface SidebarNavProps {
  onCloseMobile?: () => void;
  variant?: 'desktop' | 'drawer';
}

const SIDEBAR_SURFACE = {
  desktop:
    'border-white/75 bg-[linear-gradient(158deg,rgba(255,255,255,0.52)_0%,rgba(244,249,240,0.36)_46%,rgba(219,232,219,0.44)_100%)] shadow-[0_24px_60px_-18px_rgba(24,35,28,0.34),inset_0_1px_0_rgba(255,255,255,0.82)]',
  drawer:
    'border-white/80 bg-[linear-gradient(158deg,rgba(252,252,247,0.92)_0%,rgba(240,247,236,0.88)_46%,rgba(225,237,225,0.92)_100%)] shadow-[0_24px_60px_-18px_rgba(24,35,28,0.34),inset_0_1px_0_rgba(255,255,255,0.82)]',
} as const;

interface NavItemConfig {
  id: NavRoute;
  label: string;
  icon: React.ComponentType<{ className?: string; strokeWidth?: number }>;
  badge?: number;
}

interface QuickHelperConfig {
  id: HelperId;
  label: string;
  meta: string;
}

export const SidebarNav: React.FC<SidebarNavProps> = ({
  onCloseMobile,
  variant = 'desktop',
}) => {
  const {
    activeRoute,
    setActiveRoute,
    createNewChat,
    setSelectedHelper,
    setHistoryMode,
    historyMode,
    pendingApprovalCount,
    unreadNotificationCount,
    sessions,
    activeSessionId,
    selectSession,
    historySearch,
    setHistorySearch,
    config,
    setConfigTab,
  } = useWorkspace();

  const [workspaceOpen, setWorkspaceOpen] = useState(true);
  const [systemOpen, setSystemOpen] = useState(false);
  const [helpersOpen, setHelpersOpen] = useState(true);

  const badgeCount = pendingApprovalCount + unreadNotificationCount;

  const safetyLabel =
    config.safetyMode === 'supervised'
      ? 'Supervised'
      : config.safetyMode === 'read_only'
      ? 'Read-Only'
      : 'Auto-Safe';

  const initials =
    config.userName
      .split(/\s+/)
      .slice(0, 2)
      .map((part) => part[0]?.toUpperCase() ?? '')
      .join('') || 'ME';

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

  const handleSelectHistorySession = (sessionId: string) => {
    selectSession(sessionId);
    onCloseMobile?.();
  };

  const handleOpenProfile = () => {
    if (historyMode === 'expanded') {
      setHistoryMode('compact');
    }
    setConfigTab('safety');
    setActiveRoute('config');
    onCloseMobile?.();
  };

  const workspaceItems: NavItemConfig[] = [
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
  ];

  const systemItems: NavItemConfig[] = [
    { id: 'memory', label: 'Memory Vault', icon: Brain },
    { id: 'helpers', label: 'All Helpers', icon: Sparkles },
    { id: 'integrations', label: 'Connections', icon: Plug },
    { id: 'evals', label: 'Evals', icon: Activity },
    { id: 'config', label: 'Settings', icon: Settings },
  ];

  const quickHelpers: QuickHelperConfig[] = [
    {
      id: 'productivity',
      label: 'Inbox & Schedule',
      meta: 'Mail · Calendar',
    },
    {
      id: 'system',
      label: 'Files & Desktop',
      meta: 'Local · Folders',
    },
    {
      id: 'research',
      label: 'Web & Research',
      meta: 'Search · Summaries',
    },
    {
      id: 'browser',
      label: 'Web Errands',
      meta: 'Forms · Checkout',
    },
  ];

  const visibleSessions = sessions.filter((s) => {
    if (s.status === 'archived') return false;
    if (!historySearch.trim()) return true;
    const q = historySearch.toLowerCase();
    return (
      s.title.toLowerCase().includes(q) || s.preview.toLowerCase().includes(q)
    );
  });

  const renderCollapsibleHeader = (
    label: string,
    open: boolean,
    onToggle: () => void
  ) => (
    <button
      type="button"
      onClick={onToggle}
      aria-expanded={open}
      className="group/header flex w-full items-center justify-between rounded-lg px-2.5 pt-1.5 pb-1 text-left cursor-pointer"
    >
      <span className="text-[11.5px] font-medium tracking-[0.01em] text-[#78857B] transition-colors group-hover/header:text-[#3C4D42]">
        {label}
      </span>
      {open ? (
        <ChevronDown
          className="h-3 w-3 text-[#8A968D] transition-colors group-hover/header:text-[#3C4D42]"
          aria-hidden="true"
        />
      ) : (
        <ChevronRight
          className="h-3 w-3 text-[#8A968D] transition-colors group-hover/header:text-[#3C4D42]"
          aria-hidden="true"
        />
      )}
    </button>
  );

  const renderStaticHeader = (label: string, trailing?: React.ReactNode) => (
    <div className="flex items-center justify-between px-2.5 pt-1.5 pb-1">
      <span className="text-[11.5px] font-medium tracking-[0.01em] text-[#78857B]">
        {label}
      </span>
      {trailing}
    </div>
  );

  const renderNavButton = (item: NavItemConfig) => {
    const Icon = item.icon;
    const active = activeRoute === item.id && historyMode !== 'expanded';
    return (
      <button
        key={item.id}
        type="button"
        onClick={() => handleNavClick(item.id)}
        aria-current={active ? 'page' : undefined}
        className={`flex w-full items-center gap-2.5 rounded-[12px] px-2.5 py-2 text-[14px] transition-all duration-150 cursor-pointer ${
          active
            ? 'bg-white/95 font-semibold text-[#18231C] shadow-[0_3px_12px_rgba(24,35,28,0.07)]'
            : 'font-medium text-[#46564C] hover:bg-white/45 hover:text-[#18231C]'
        }`}
      >
        <Icon
          className={`h-[17px] w-[17px] shrink-0 ${
            active ? 'text-[#1E3B2B]' : 'text-[#6B7A70]'
          }`}
          strokeWidth={1.8}
          aria-hidden="true"
        />
        <span className="flex-1 truncate text-left">{item.label}</span>

        {item.badge !== undefined && (
          <span className="ml-1 inline-flex h-[18px] min-w-[18px] shrink-0 items-center justify-center rounded-full bg-[#1E3B2B] px-1.5 text-[10px] font-semibold tabular-nums text-white shadow-[0_1px_3px_rgba(30,59,43,0.25)]">
            {item.badge}
          </span>
        )}
      </button>
    );
  };

  return (
    <aside
      className={`relative m-3 flex h-[calc(100%-1.5rem)] w-[268px] max-w-[calc(100vw-1.5rem)] shrink-0 flex-col overflow-hidden rounded-[30px] border p-3 backdrop-blur-[30px] backdrop-brightness-[1.03] backdrop-saturate-[1.45] ${SIDEBAR_SURFACE[variant]} lg:w-[252px] xl:w-[272px]`}
    >
      {/* Soft top light, echoing the frosted pane in the reference */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-0 h-32 bg-gradient-to-b from-white/70 via-white/25 to-transparent"
      />
      {/* A faint specular bloom keeps the glass reading even over the soft canvas */}
      <div
        aria-hidden="true"
        className={`pointer-events-none absolute -top-20 -left-16 h-44 w-44 rounded-full blur-3xl ${variant === 'drawer' ? 'bg-white/20' : 'bg-white/30'}`}
      />

      {/* Brand Header */}
      <div className="relative flex items-center justify-between px-2 pt-1 pb-3">
        <button
          type="button"
          onClick={() => handleNavClick('home')}
          className="flex items-center gap-2.5 text-left cursor-pointer"
        >
          <Me2Emblem variant="mark" className="h-8 w-8" />
          <span className="text-[19px] font-bold tracking-[-0.02em] text-[#18231C]">
            Me2
          </span>
        </button>

        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={() => {
              if (historyMode === 'expanded') {
                setHistoryMode('compact');
              }
              createNewChat();
              onCloseMobile?.();
            }}
            title="New chat"
            aria-label="New chat"
            className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-[#1E3B2B] text-white shadow-[0_3px_10px_rgba(30,59,43,0.24)] transition-all hover:bg-[#162C20] active:scale-95 cursor-pointer"
          >
            <Plus className="h-4 w-4" aria-hidden="true" />
          </button>

          {onCloseMobile && (
            <button
              type="button"
              onClick={onCloseMobile}
              aria-label="Close navigation"
              className="inline-flex h-8 w-8 items-center justify-center rounded-full text-[#4E5B53] transition-colors hover:bg-white/60 lg:hidden cursor-pointer"
            >
              <X className="h-4 w-4" />
            </button>
          )}
        </div>
      </div>

      {/* Scrollable navigation + history */}
      <div className="me2-scroll me2-sidebar-scroll relative min-h-0 flex-1 overflow-y-auto pr-0.5">
        {/* Workspace */}
        <div className="pb-2">
          {renderCollapsibleHeader('Workspace', workspaceOpen, () =>
            setWorkspaceOpen((prev) => !prev)
          )}

          {workspaceOpen && (
            <nav
              aria-label="Workspace navigation"
              className="mt-0.5 space-y-0.5"
            >
              {workspaceItems.map(renderNavButton)}
            </nav>
          )}
        </div>

        {/* Quick Helpers — estate-style cards with icon tiles */}
        <div className="border-t border-[#18231C]/[0.07] pt-1 pb-2">
          {renderCollapsibleHeader('Quick Helpers', helpersOpen, () =>
            setHelpersOpen((prev) => !prev)
          )}

          {helpersOpen && (
            <div className="mt-0.5 space-y-0.5">
              {quickHelpers.map((helper) => (
                <button
                  key={helper.id}
                  type="button"
                  onClick={() => handleQuickHelper(helper.id)}
                  className="group flex w-full items-center gap-2.5 rounded-[14px] px-2 py-1.5 text-left transition-colors duration-150 hover:bg-white/45 cursor-pointer"
                >
                  <span className="flex h-10 w-10 shrink-0 items-center justify-center overflow-hidden rounded-[12px] border border-white/70 bg-white/80 shadow-[0_2px_6px_rgba(24,35,28,0.06)] transition-colors group-hover:bg-white">
                    <HelperAvatar helperId={helper.id} size="md" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[13px] font-semibold leading-tight text-[#223227]">
                      {helper.label}
                    </span>
                    <span className="mt-0.5 block truncate text-[11px] font-medium leading-tight text-[#78857B]">
                      {helper.meta}
                    </span>
                  </span>
                </button>
              ))}
            </div>
          )}
        </div>

        {/* AI & System */}
        <div className="border-t border-[#18231C]/[0.07] pt-1 pb-2">
          {renderCollapsibleHeader('AI & System', systemOpen, () =>
            setSystemOpen((prev) => !prev)
          )}

          {systemOpen && (
            <nav
              aria-label="AI and system navigation"
              className="mt-0.5 space-y-0.5"
            >
              {systemItems.map(renderNavButton)}
            </nav>
          )}
        </div>

        {/* Recents / Chat History */}
        <div className="border-t border-[#18231C]/[0.07] pt-1 pb-4">
          {renderStaticHeader(
            'Recents',
            <div className="flex items-center gap-1">
              <span className="rounded-full bg-white/70 px-1.5 py-0.5 text-[10px] font-semibold tabular-nums text-[#415246]">
                {visibleSessions.length}
              </span>
              <button
                type="button"
                onClick={() => {
                  setHistoryMode(
                    historyMode === 'expanded' ? 'compact' : 'expanded'
                  );
                  onCloseMobile?.();
                }}
                title="Expand chat history"
                aria-label="Expand chat history"
                className="inline-flex h-6 w-6 items-center justify-center rounded-lg text-[#78857B] transition-colors hover:bg-white/65 hover:text-[#18231C] cursor-pointer"
              >
                <Maximize2 className="h-3 w-3" />
              </button>
            </div>
          )}

          <div className="relative mb-2 px-1">
            <Search
              className="pointer-events-none absolute top-1/2 left-3.5 h-3.5 w-3.5 -translate-y-1/2 text-[#78857B]"
              aria-hidden="true"
            />
            <input
              type="search"
              value={historySearch}
              onChange={(e) => setHistorySearch(e.target.value)}
              placeholder="Search chats"
              aria-label="Search chat history"
              className="h-8 w-full rounded-[11px] border border-white/60 bg-white/55 pr-2.5 pl-8 text-[12px] text-[#18231C] placeholder:text-[#78857B] backdrop-blur-sm transition-colors focus:bg-white/95 focus:outline-none focus:ring-1 focus:ring-[#AFC3B2]"
            />
          </div>

          <div className="space-y-0.5 pb-1">
            {visibleSessions.length === 0 ? (
              <div className="rounded-2xl px-3 py-4 text-center text-[11.5px] text-[#78857B]">
                No matching chats.
              </div>
            ) : (
              visibleSessions.map((session) => {
                const isActive =
                  activeSessionId === session.id &&
                  activeRoute === 'home' &&
                  historyMode !== 'expanded';
                return (
                  <button
                    key={session.id}
                    type="button"
                    onClick={() => handleSelectHistorySession(session.id)}
                    className={`group flex w-full flex-col rounded-[12px] px-2.5 py-2 text-left transition-all duration-150 cursor-pointer ${
                      isActive
                        ? 'bg-white/95 shadow-[0_3px_12px_rgba(24,35,28,0.06)]'
                        : 'hover:bg-white/45'
                    }`}
                  >
                    <div className="flex w-full items-center justify-between gap-1.5">
                      <span className="truncate text-[13px] font-semibold text-[#18231C]">
                        {session.title}
                      </span>
                      <div className="flex shrink-0 items-center gap-1">
                        {session.status === 'needs_approval' && (
                          <span
                            className="h-1.5 w-1.5 rounded-full bg-[#D9820B]"
                            title="Needs 1-click approval"
                          />
                        )}
                        {session.pinned && (
                          <Pin
                            className="h-3 w-3 text-[#78857B]"
                            aria-hidden="true"
                          />
                        )}
                      </div>
                    </div>
                    <p className="mt-0.5 w-full truncate text-[11px] text-[#78857B]">
                      {session.preview}
                    </p>
                  </button>
                );
              })
            )}
          </div>
        </div>
      </div>

      {/* Account / profile — pinned to the bottom like the reference */}
      <div className="relative mt-1 border-t border-[#18231C]/[0.07] pt-2.5">
        <button
          type="button"
          onClick={handleOpenProfile}
          title={`${config.userName} · ${safetyLabel}`}
          className="group flex w-full items-center gap-2.5 rounded-[16px] border border-white/65 bg-white/80 p-2 pr-2.5 text-left shadow-[0_2px_10px_rgba(24,35,28,0.05)] backdrop-blur-md transition-all hover:bg-white cursor-pointer"
        >
          <span className="relative flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-[#D8EAD9] text-[11.5px] font-bold text-[#1E3B2B]">
            {initials}
            <span
              className="absolute right-0 bottom-0 h-2.5 w-2.5 rounded-full border-2 border-white bg-[#2E7D32]"
              aria-hidden="true"
            />
          </span>

          <span className="min-w-0 flex-1">
            <span className="block truncate text-[13px] font-semibold leading-tight text-[#18231C]">
              {config.userName}
            </span>
            <span className="mt-0.5 block truncate text-[10.5px] leading-tight text-[#78857B]">
              {safetyLabel} · {config.userHandle}
            </span>
          </span>

          <ChevronsUpDown
            className="h-4 w-4 shrink-0 text-[#78857B] transition-colors group-hover:text-[#18231C]"
            aria-hidden="true"
          />
        </button>
      </div>
    </aside>
  );
};
