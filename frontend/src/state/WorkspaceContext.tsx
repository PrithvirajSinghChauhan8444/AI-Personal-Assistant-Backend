import React, { createContext, useContext, useMemo, useState } from 'react';
import { INITIAL_ARTIFACTS } from '../data/mockArtifacts';
import { INITIAL_APP_CONFIG } from '../data/mockConfig';
import { INITIAL_EVAL_SUITES } from '../data/mockEvals';
import {
  INITIAL_MCP_PLUGINS,
  INITIAL_SPEECH_SETTINGS,
} from '../data/mockIntegrations';
import {
  INITIAL_CURIOSITY_QUESTIONS,
  INITIAL_MEMORIES,
  INITIAL_VAULT_DOCS,
} from '../data/mockMemories';
import { INITIAL_NOTIFICATIONS } from '../data/mockNotifications';
import { buildSimulatedAssistantTurn } from '../data/mockResponder';
import {
  INITIAL_ASSIGNMENTS,
  INITIAL_SCHEDULE_EVENTS,
  INITIAL_TASKS,
} from '../data/mockSchedule';
import { INITIAL_SESSIONS } from '../data/mockSessions';
import type {
  AgentAppearanceSettings,
  HelperId,
  HelperVisualConfig,
} from '../types/agent';
import type { ChatSession, PlanStepStatus, SessionFilterTab } from '../types/chat';
import type { AppConfig, SafetyMode } from '../types/config';
import type { EvalSuite } from '../types/evals';
import type {
  ArtifactItem,
  CalendarColorName,
  CourseAssignment,
  CuriosityQuestion,
  McpPlugin,
  MemoryEntry,
  MemoryTier,
  NotificationItem,
  ScheduleEvent,
  SpeechSettings,
  TodoTask,
  VaultDocument,
} from '../types/memory';
import type {
  ConfigTab,
  HistoryPanelMode,
  MemoryTab,
  NavRoute,
} from '../types/navigation';

interface WorkspaceContextValue {
  activeRoute: NavRoute;
  setActiveRoute: (route: NavRoute) => void;
  configTab: ConfigTab;
  setConfigTab: (tab: ConfigTab) => void;
  memoryTab: MemoryTab;
  setMemoryTab: (tab: MemoryTab) => void;
  historyMode: HistoryPanelMode;
  setHistoryMode: (mode: HistoryPanelMode) => void;
  mobileNavOpen: boolean;
  setMobileNavOpen: (open: boolean) => void;
  mobileHistoryOpen: boolean;
  setMobileHistoryOpen: (open: boolean) => void;

  sessions: ChatSession[];
  activeSessionId: string | null;
  activeSession: ChatSession | null;
  selectSession: (sessionId: string) => void;
  createNewChat: () => void;
  clearActiveSession: () => void;
  submitPrompt: (prompt: string, helper?: HelperId, attachments?: string[]) => void;

  selectedHelper: HelperId;
  setSelectedHelper: (helper: HelperId) => void;
  helperFilter: HelperId | 'all';
  setHelperFilter: (helper: HelperId | 'all') => void;

  historySearch: string;
  setHistorySearch: (q: string) => void;
  historyFilterTab: SessionFilterTab;
  setHistoryFilterTab: (tab: SessionFilterTab) => void;
  checkedSessionIds: string[];
  toggleSessionChecked: (id: string) => void;
  clearCheckedSessions: () => void;
  archiveSessions: (ids: string[]) => void;
  deleteSessions: (ids: string[]) => void;
  togglePinSession: (id: string) => void;

  resolveApproval: (
    sessionId: string,
    approvalId: string,
    decision: 'approved' | 'declined'
  ) => void;
  pendingApprovalCount: number;

  memories: MemoryEntry[];
  addMemory: (tier: MemoryTier, title: string, detail: string) => void;
  deleteMemory: (id: string) => void;

  vaultDocs: VaultDocument[];
  updateVaultDoc: (id: string, content: string) => void;
  curiosityQuestions: CuriosityQuestion[];
  answerCuriosityQuestion: (id: string, answer: string) => void;

  scheduleEvents: ScheduleEvent[];
  addScheduleEvent: (input: {
    title: string;
    timeRange: string;
    dayLabel: string;
    calendarName: string;
    color?: CalendarColorName;
    location?: string;
  }) => void;
  deleteScheduleEvent: (id: string) => void;
  tasks: TodoTask[];
  addTask: (title: string, dueLabel: string, listName: string) => void;
  toggleTask: (id: string) => void;
  assignments: CourseAssignment[];
  lastGoogleSyncLabel: string;
  syncGoogleWorkspace: () => void;

  evalSuites: EvalSuite[];
  runEvalSuite: (suiteId: string) => void;

  artifacts: ArtifactItem[];
  shareArtifactToTelegram: (id: string) => void;

  mcpPlugins: McpPlugin[];
  toggleMcpPlugin: (id: string) => void;
  speechSettings: SpeechSettings;
  updateSpeechSettings: (patch: Partial<SpeechSettings>) => void;

  notifications: NotificationItem[];
  unreadNotificationCount: number;
  markAllNotificationsRead: () => void;
  markNotificationRead: (id: string) => void;

  config: AppConfig;
  updateConfig: (patch: Partial<AppConfig>) => void;
  setSafetyMode: (mode: SafetyMode) => void;
  toggleSafetyRule: (ruleId: string) => void;
  setHelperModel: (helperId: HelperId, model: string) => void;
  updateAgentAppearance: (patch: Partial<AgentAppearanceSettings>) => void;
  updateHelperVisual: (helperId: HelperId, patch: Partial<HelperVisualConfig>) => void;
  resetAgentAppearance: () => void;
}

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

export const WorkspaceProvider: React.FC<{ children: React.ReactNode }> = ({
  children,
}) => {
  const [activeRoute, setActiveRoute] = useState<NavRoute>('daily');
  const [configTab, setConfigTab] = useState<ConfigTab>('general');
  const [memoryTab, setMemoryTab] = useState<MemoryTab>('entries');
  const [historyMode, setHistoryMode] = useState<HistoryPanelMode>('compact');
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [mobileHistoryOpen, setMobileHistoryOpen] = useState(false);

  const [sessions, setSessions] = useState<ChatSession[]>(INITIAL_SESSIONS);
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);
  const [selectedHelper, setSelectedHelper] = useState<HelperId>('auto');
  const [helperFilter, setHelperFilter] = useState<HelperId | 'all'>('all');

  const [historySearch, setHistorySearch] = useState('');
  const [historyFilterTab, setHistoryFilterTab] = useState<SessionFilterTab>('all');
  const [checkedSessionIds, setCheckedSessionIds] = useState<string[]>([]);

  const [memories, setMemories] = useState<MemoryEntry[]>(INITIAL_MEMORIES);
  const [vaultDocs, setVaultDocs] = useState<VaultDocument[]>(INITIAL_VAULT_DOCS);
  const [curiosityQuestions, setCuriosityQuestions] = useState<CuriosityQuestion[]>(
    INITIAL_CURIOSITY_QUESTIONS
  );

  const [scheduleEvents, setScheduleEvents] = useState<ScheduleEvent[]>(
    INITIAL_SCHEDULE_EVENTS
  );
  const [tasks, setTasks] = useState<TodoTask[]>(INITIAL_TASKS);
  const [assignments] = useState<CourseAssignment[]>(INITIAL_ASSIGNMENTS);
  const [lastGoogleSyncLabel, setLastGoogleSyncLabel] = useState('Synced 4m ago');
  const [evalSuites, setEvalSuites] = useState<EvalSuite[]>(INITIAL_EVAL_SUITES);

  const [artifacts, setArtifacts] = useState<ArtifactItem[]>(INITIAL_ARTIFACTS);
  const [mcpPlugins, setMcpPlugins] = useState<McpPlugin[]>(INITIAL_MCP_PLUGINS);
  const [speechSettings, setSpeechSettings] = useState<SpeechSettings>(
    INITIAL_SPEECH_SETTINGS
  );

  const [notifications, setNotifications] =
    useState<NotificationItem[]>(INITIAL_NOTIFICATIONS);
  const [config, setConfig] = useState<AppConfig>(INITIAL_APP_CONFIG);

  const activeSession = useMemo(
    () => sessions.find((s) => s.id === activeSessionId) ?? null,
    [sessions, activeSessionId]
  );

  const pendingApprovalCount = useMemo(() => {
    let count = 0;
    for (const session of sessions) {
      for (const msg of session.messages) {
        if (msg.approval?.status === 'pending') {
          count += 1;
        }
      }
    }
    return count;
  }, [sessions]);

  const unreadNotificationCount = useMemo(
    () => notifications.filter((n) => n.unread).length,
    [notifications]
  );

  const selectSession = (sessionId: string) => {
    setActiveSessionId(sessionId);
    setActiveRoute('home');
    setMobileHistoryOpen(false);
    if (historyMode === 'expanded') {
      setHistoryMode('compact');
    }
  };

  const createNewChat = () => {
    setActiveSessionId(null);
    setActiveRoute('home');
    setMobileHistoryOpen(false);
    if (historyMode === 'expanded') {
      setHistoryMode('compact');
    }
  };

  const clearActiveSession = () => {
    setActiveSessionId(null);
  };

  const submitPrompt = (
    prompt: string,
    helperOverride?: HelperId,
    attachments?: string[]
  ) => {
    const trimmed = prompt.trim();
    if (!trimmed) return;

    const chosenHelper = helperOverride ?? selectedHelper;
    const targetSessionId = activeSessionId ?? `session-${Date.now()}`;
    const userMsgId = `msg-${Date.now()}-u`;

    const userMessage = {
      id: userMsgId,
      role: 'user' as const,
      content: trimmed,
      timestamp: 'Just now',
      attachments: attachments?.map((name, idx) => ({
        id: `u-att-${Date.now()}-${idx}`,
        name,
        kind: 'document' as const,
        meta: 'Attached file',
      })),
    };

    const assistantMessage = buildSimulatedAssistantTurn(
      trimmed,
      chosenHelper,
      targetSessionId
    );
    const needsApproval = assistantMessage.approval?.status === 'pending';

    if (activeSessionId) {
      setSessions((prev) =>
        prev.map((s) =>
          s.id === activeSessionId
            ? {
                ...s,
                preview: assistantMessage.content,
                updatedAtLabel: 'Just now',
                updatedAtIso: new Date().toISOString(),
                status: needsApproval ? 'needs_approval' : 'active',
                helpers: Array.from(
                  new Set([
                    ...s.helpers,
                    chosenHelper === 'auto' ? 'productivity' : chosenHelper,
                  ])
                ),
                messages: [...s.messages, userMessage, assistantMessage],
              }
            : s
        )
      );
    } else {
      const titleWords = trimmed.split(/\s+/).slice(0, 5).join(' ');
      const title = titleWords.length < trimmed.length ? `${titleWords}…` : titleWords;
      const newSession: ChatSession = {
        id: targetSessionId,
        title,
        preview: assistantMessage.content,
        updatedAtLabel: 'Just now',
        updatedAtIso: new Date().toISOString(),
        status: needsApproval ? 'needs_approval' : 'active',
        helpers: [chosenHelper === 'auto' ? 'productivity' : chosenHelper],
        messages: [userMessage, assistantMessage],
      };
      setSessions((prev) => [newSession, ...prev]);
      setActiveSessionId(targetSessionId);
    }
  };

  const toggleSessionChecked = (id: string) => {
    setCheckedSessionIds((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]
    );
  };

  const clearCheckedSessions = () => setCheckedSessionIds([]);

  const archiveSessions = (ids: string[]) => {
    const idSet = new Set(ids);
    setSessions((prev) =>
      prev.map((s) => (idSet.has(s.id) ? { ...s, status: 'archived' } : s))
    );
    setCheckedSessionIds((prev) => prev.filter((id) => !idSet.has(id)));
  };

  const deleteSessions = (ids: string[]) => {
    const idSet = new Set(ids);
    setSessions((prev) => prev.filter((s) => !idSet.has(s.id)));
    if (activeSessionId && idSet.has(activeSessionId)) {
      setActiveSessionId(null);
    }
    setCheckedSessionIds((prev) => prev.filter((id) => !idSet.has(id)));
  };

  const togglePinSession = (id: string) => {
    setSessions((prev) =>
      prev.map((s) => (s.id === id ? { ...s, pinned: !s.pinned } : s))
    );
  };

  const resolveApproval = (
    sessionId: string,
    approvalId: string,
    decision: 'approved' | 'declined'
  ) => {
    setSessions((prev) =>
      prev.map((session) => {
        if (session.id !== sessionId) return session;
        const updatedMessages = session.messages.map((msg) => {
          if (msg.approval?.id !== approvalId) return msg;
          return {
            ...msg,
            approval: { ...msg.approval, status: decision },
            planSteps: msg.planSteps?.map((step) => {
              if (step.status !== 'waiting_approval') return step;
              const nextStatus: PlanStepStatus =
                decision === 'approved' ? 'done' : 'declined';
              return { ...step, status: nextStatus };
            }),
          };
        });

        const followUpMsg = {
          id: `msg-${Date.now()}-res`,
          role: 'assistant' as const,
          helper: 'summarizer' as HelperId,
          timestamp: 'Just now',
          content:
            decision === 'approved'
              ? 'Confirmed — action completed safely. Everything is updated and recorded in your session log.'
              : 'No problem — I cancelled that step without making any changes. Let me know if you want a different approach.',
        };

        const stillPending = updatedMessages.some(
          (m) => m.approval?.status === 'pending'
        );

        return {
          ...session,
          status: stillPending ? 'needs_approval' : 'completed',
          updatedAtLabel: 'Just now',
          messages: [...updatedMessages, followUpMsg],
        };
      })
    );
  };

  const addMemory = (tier: MemoryTier, title: string, detail: string) => {
    const newEntry: MemoryEntry = {
      id: `mem-${Date.now()}`,
      tier,
      title: title.trim(),
      detail: detail.trim(),
      source: 'Added manually',
      updatedAt: 'Just now',
    };
    setMemories((prev) => [newEntry, ...prev]);
  };

  const deleteMemory = (id: string) => {
    setMemories((prev) => prev.filter((m) => m.id !== id));
  };

  const updateVaultDoc = (id: string, content: string) => {
    setVaultDocs((prev) =>
      prev.map((doc) =>
        doc.id === id ? { ...doc, content, updatedAt: 'Saved just now' } : doc
      )
    );
  };

  const answerCuriosityQuestion = (id: string, answer: string) => {
    const target = curiosityQuestions.find((q) => q.id === id);
    setCuriosityQuestions((prev) =>
      prev.map((q) => (q.id === id ? { ...q, answeredValue: answer } : q))
    );
    if (target) {
      addMemory('preference', target.question, `Saved preference: ${answer}`);
    }
  };

  const addScheduleEvent = (input: {
    title: string;
    timeRange: string;
    dayLabel: string;
    calendarName: string;
    color?: CalendarColorName;
    location?: string;
  }) => {
    const newEvent: ScheduleEvent = {
      id: `ev-${Date.now()}`,
      title: input.title.trim(),
      timeRange: input.timeRange.trim() || '12:00 PM – 12:30 PM',
      dayLabel: input.dayLabel.trim() || 'Today',
      calendarName: input.calendarName,
      color: input.color ?? 'blue',
      location: input.location?.trim() || undefined,
    };
    setScheduleEvents((prev) => [newEvent, ...prev]);
  };

  const deleteScheduleEvent = (id: string) => {
    setScheduleEvents((prev) => prev.filter((ev) => ev.id !== id));
  };

  const addTask = (title: string, dueLabel: string, listName: string) => {
    const newTask: TodoTask = {
      id: `task-${Date.now()}`,
      title: title.trim(),
      dueLabel: dueLabel.trim() || 'Today',
      listName: listName.trim() || 'Personal',
      completed: false,
    };
    setTasks((prev) => [newTask, ...prev]);
  };

  const toggleTask = (id: string) => {
    setTasks((prev) =>
      prev.map((task) =>
        task.id === id ? { ...task, completed: !task.completed } : task
      )
    );
  };

  const syncGoogleWorkspace = () => {
    setLastGoogleSyncLabel('Synced just now');
  };

  const runEvalSuite = (suiteId: string) => {
    setEvalSuites((prev) =>
      prev.map((s) =>
        s.id === suiteId
          ? {
              ...s,
              lastRunLabel: 'Ran just now',
              passedCases: s.totalCases,
              warningCases: 0,
              cases: s.cases.map((c) => ({ ...c, status: 'passed' })),
            }
          : s
      )
    );
  };

  const shareArtifactToTelegram = (id: string) => {
    setArtifacts((prev) =>
      prev.map((art) =>
        art.id === id ? { ...art, sharedToTelegram: true } : art
      )
    );
  };

  const toggleMcpPlugin = (id: string) => {
    setMcpPlugins((prev) =>
      prev.map((plugin) =>
        plugin.id === id ? { ...plugin, enabled: !plugin.enabled } : plugin
      )
    );
  };

  const updateSpeechSettings = (patch: Partial<SpeechSettings>) => {
    setSpeechSettings((prev) => ({ ...prev, ...patch }));
  };

  const markAllNotificationsRead = () => {
    setNotifications((prev) => prev.map((n) => ({ ...n, unread: false })));
  };

  const markNotificationRead = (id: string) => {
    setNotifications((prev) =>
      prev.map((n) => (n.id === id ? { ...n, unread: false } : n))
    );
  };

  const updateConfig = (patch: Partial<AppConfig>) => {
    setConfig((prev) => ({ ...prev, ...patch }));
  };

  const setSafetyMode = (mode: SafetyMode) => {
    setConfig((prev) => ({ ...prev, safetyMode: mode }));
  };

  const toggleSafetyRule = (ruleId: string) => {
    setConfig((prev) => ({
      ...prev,
      safetyRules: prev.safetyRules.map((rule) =>
        rule.id === ruleId
          ? { ...rule, requireApproval: !rule.requireApproval }
          : rule
      ),
    }));
  };

  const setHelperModel = (helperId: HelperId, model: string) => {
    setConfig((prev) => ({
      ...prev,
      helperModels: { ...prev.helperModels, [helperId]: model },
    }));
  };

  const updateAgentAppearance = (patch: Partial<AgentAppearanceSettings>) => {
    setConfig((prev) => ({
      ...prev,
      agentAppearance: { ...prev.agentAppearance, ...patch },
    }));
  };

  const updateHelperVisual = (
    helperId: HelperId,
    patch: Partial<HelperVisualConfig>
  ) => {
    setConfig((prev) => ({
      ...prev,
      agentAppearance: {
        ...prev.agentAppearance,
        perHelper: {
          ...prev.agentAppearance.perHelper,
          [helperId]: {
            ...prev.agentAppearance.perHelper[helperId],
            ...patch,
          },
        },
      },
    }));
  };

  const resetAgentAppearance = () => {
    setConfig((prev) => ({
      ...prev,
      agentAppearance: INITIAL_APP_CONFIG.agentAppearance,
    }));
  };

  return (
    <WorkspaceContext.Provider
      value={{
        activeRoute,
        setActiveRoute,
        configTab,
        setConfigTab,
        memoryTab,
        setMemoryTab,
        historyMode,
        setHistoryMode,
        mobileNavOpen,
        setMobileNavOpen,
        mobileHistoryOpen,
        setMobileHistoryOpen,
        sessions,
        activeSessionId,
        activeSession,
        selectSession,
        createNewChat,
        clearActiveSession,
        submitPrompt,
        selectedHelper,
        setSelectedHelper,
        helperFilter,
        setHelperFilter,
        historySearch,
        setHistorySearch,
        historyFilterTab,
        setHistoryFilterTab,
        checkedSessionIds,
        toggleSessionChecked,
        clearCheckedSessions,
        archiveSessions,
        deleteSessions,
        togglePinSession,
        resolveApproval,
        pendingApprovalCount,
        memories,
        addMemory,
        deleteMemory,
        vaultDocs,
        updateVaultDoc,
        curiosityQuestions,
        answerCuriosityQuestion,
        scheduleEvents,
        addScheduleEvent,
        deleteScheduleEvent,
        tasks,
        addTask,
        toggleTask,
        assignments,
        lastGoogleSyncLabel,
        syncGoogleWorkspace,
        evalSuites,
        runEvalSuite,
        artifacts,
        shareArtifactToTelegram,
        mcpPlugins,
        toggleMcpPlugin,
        speechSettings,
        updateSpeechSettings,
        notifications,
        unreadNotificationCount,
        markAllNotificationsRead,
        markNotificationRead,
        config,
        updateConfig,
        setSafetyMode,
        toggleSafetyRule,
        setHelperModel,
        updateAgentAppearance,
        updateHelperVisual,
        resetAgentAppearance,
      }}
    >
      {children}
    </WorkspaceContext.Provider>
  );
};

export function useWorkspace(): WorkspaceContextValue {
  const ctx = useContext(WorkspaceContext);
  if (!ctx) {
    throw new Error('useWorkspace must be used inside WorkspaceProvider');
  }
  return ctx;
}
