import React from 'react';
import { PanelRightOpen } from 'lucide-react';
import { ApprovalsView } from '../../features/approvals/ApprovalsView';
import { ArtifactsView } from '../../features/artifacts/ArtifactsView';
import { ConfigView } from '../../features/config/ConfigView';
import { DailyHubView } from '../../features/daily/DailyHubView';
import { EvalsView } from '../../features/evals/EvalsView';
import { HelpersView } from '../../features/helpers/HelpersView';
import { ExpandedHistoryView } from '../../features/history/ExpandedHistoryView';
import { IntegrationsView } from '../../features/integrations/IntegrationsView';
import { MemoryVaultView } from '../../features/memory/MemoryVaultView';
import { ScheduleView } from '../../features/schedule/ScheduleView';
import { MainStage } from '../../features/workspace/MainStage';
import { useWorkspace } from '../../state/WorkspaceContext';
import { MobileHeader } from './MobileHeader';
import { RightHistoryRail } from './RightHistoryRail';
import { SidebarNav } from './SidebarNav';

export const AppShell: React.FC = () => {
  const {
    activeRoute,
    historyMode,
    setHistoryMode,
    mobileNavOpen,
    setMobileNavOpen,
    mobileHistoryOpen,
    setMobileHistoryOpen,
  } = useWorkspace();

  const viewKey =
    historyMode === 'expanded' ? 'expanded-history' : activeRoute;

  const renderCenterSurface = () => {
    if (historyMode === 'expanded') {
      return <ExpandedHistoryView />;
    }

    switch (activeRoute) {
      case 'daily':
        return <DailyHubView />;
      case 'schedule':
        return <ScheduleView />;
      case 'artifacts':
        return <ArtifactsView />;
      case 'approvals':
        return <ApprovalsView />;
      case 'helpers':
        return <HelpersView />;
      case 'memory':
        return <MemoryVaultView />;
      case 'integrations':
        return <IntegrationsView />;
      case 'evals':
        return <EvalsView />;
      case 'config':
        return <ConfigView />;
      case 'home':
      default:
        return <MainStage />;
    }
  };

  return (
    <div className="flex h-dvh w-full flex-col overflow-hidden bg-white">
      <MobileHeader />

      <div className="flex min-h-0 flex-1">
        {/* Desktop Left Rail */}
        <div className="hidden lg:flex">
          <SidebarNav />
        </div>

        {/* Fluid Center Workspace */}
        <main className="relative flex min-w-0 flex-1 flex-col bg-[#F8F9FB]">
          {historyMode === 'collapsed' && activeRoute !== 'home' && (
            <div className="hidden lg:flex justify-end px-6 pt-4">
              <button
                type="button"
                onClick={() => setHistoryMode('compact')}
                className="inline-flex items-center gap-1.5 rounded-xl border border-[#E5E8EE] bg-white px-3 py-1.5 text-xs font-medium text-[#12151C] shadow-xs hover:bg-[#F8F9FB] cursor-pointer"
              >
                <PanelRightOpen className="h-3.5 w-3.5" aria-hidden="true" />
                Chat history
              </button>
            </div>
          )}
          <div key={viewKey} className="me2-animate-view flex min-h-0 flex-1 flex-col">
            {renderCenterSurface()}
          </div>
        </main>

        {/* Desktop Right Chat History Rail (Compact Mode) */}
        {historyMode === 'compact' && (
          <div className="me2-animate-drawer-right hidden lg:flex">
            <RightHistoryRail />
          </div>
        )}
      </div>

      {/* Mobile & Tablet Left Navigation Drawer */}
      {mobileNavOpen && (
        <div
          className="me2-animate-backdrop fixed inset-0 z-50 flex bg-[#12151C]/35 backdrop-blur-[1px] lg:hidden"
          onClick={() => setMobileNavOpen(false)}
        >
          <div
            className="me2-animate-drawer-left h-full"
            onClick={(e) => e.stopPropagation()}
          >
            <SidebarNav onCloseMobile={() => setMobileNavOpen(false)} />
          </div>
        </div>
      )}

      {/* Mobile & Tablet Right History Drawer */}
      {mobileHistoryOpen && (
        <div
          className="me2-animate-backdrop fixed inset-0 z-50 flex justify-end bg-[#12151C]/35 backdrop-blur-[1px] lg:hidden"
          onClick={() => setMobileHistoryOpen(false)}
        >
          <div
            className="me2-animate-drawer-right h-full"
            onClick={(e) => e.stopPropagation()}
          >
            <RightHistoryRail
              isMobileDrawer
              onCloseMobile={() => setMobileHistoryOpen(false)}
            />
          </div>
        </div>
      )}
    </div>
  );
};
