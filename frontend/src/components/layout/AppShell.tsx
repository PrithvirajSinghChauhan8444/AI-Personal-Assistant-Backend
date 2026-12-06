import React from 'react';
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
import { RightChatPanel } from '../../features/workspace/RightChatPanel';
import { useWorkspace } from '../../state/WorkspaceContext';
import { MobileHeader } from './MobileHeader';
import { SidebarNav } from './SidebarNav';

export const AppShell: React.FC = () => {
  const {
    activeRoute,
    historyMode,
    mobileNavOpen,
    setMobileNavOpen,
  } = useWorkspace();

  const viewKey =
    historyMode === 'expanded' ? 'expanded-history' : activeRoute;

  const showRightChatPanel =
    activeRoute !== 'home' || historyMode === 'expanded';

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
    <div className="me2-colorful-canvas flex h-dvh w-full flex-col overflow-hidden">
      <MobileHeader />

      <div className="flex min-h-0 flex-1">
        {/* Desktop Left Rail */}
        <div className="hidden lg:flex">
          <SidebarNav />
        </div>

        {/* Fluid Center Workspace */}
        <main
          className={`relative flex min-w-0 flex-1 flex-col overflow-hidden backdrop-blur-xl lg:my-3 lg:mr-3 lg:rounded-[30px] lg:shadow-[0_12px_40px_rgba(24,35,28,0.08)] ${
            showRightChatPanel ? 'bg-[#ECEEE9]/95' : 'bg-[#F5F6F2]/95'
          }`}
        >
          <div
            className={`flex min-h-0 flex-1 ${
              showRightChatPanel
                ? 'lg:gap-4 lg:px-5 lg:pt-4 lg:pb-4'
                : 'lg:pt-1'
            }`}
          >
            <div
              key={viewKey}
              className={`me2-animate-view flex min-w-0 flex-1 flex-col ${
                showRightChatPanel ? 'overflow-hidden lg:rounded-[24px]' : ''
              }`}
            >
              {renderCenterSurface()}
            </div>
            {showRightChatPanel && <RightChatPanel />}
          </div>
        </main>
      </div>

      {/* Mobile & Tablet Left Navigation Drawer */}
      {mobileNavOpen && (
        <div
          className="me2-animate-backdrop fixed inset-0 z-50 flex bg-[#12151C]/45 backdrop-blur-[3px] lg:hidden"
          onClick={() => setMobileNavOpen(false)}
        >
          <div
            className="me2-animate-drawer-left h-full"
            onClick={(e) => e.stopPropagation()}
          >
            <SidebarNav
              variant="drawer"
              onCloseMobile={() => setMobileNavOpen(false)}
            />
          </div>
        </div>
      )}
    </div>
  );
};
