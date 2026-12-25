import {
  selectInputTarget,
  selectMessageUnderWay,
  selectRunOpening,
} from "../application/input/inputTarget";
import { withSessionPreviews } from "./sessionPreviews";
import { useMemo } from "react";
import { useShallow } from "zustand/react/shallow";
import { type Navigator } from "@/lib/navigation";
import { type AgentSessionView, type Message } from "@/features/agent/public/sessionView";
import { EMPTY_AGENT_SESSION_VIEW } from "@/features/agent/public/sessionView";
import {
  selectCurrentRootRun,
  selectRootNarrativeMessages,
  selectRootRollbackBoundary,
} from "@/features/agent/application/view/runTree";
import {
  selectUnknownOutcomes,
  type UnknownOutcome,
} from "@/features/agent/application/view/unknownOutcomes";
import { type DisplayedSessionProblem } from "@/features/agent/application/view/problemPresentation";
import { hasSettledSteerFeedback } from "@/features/agent/application/view/steerInputFeedback";
import {
  buildTranscriptRows,
  EMPTY_TRANSCRIPT_ROW_CACHE,
  type TranscriptRow,
  type TranscriptRowCache,
} from "@/features/agent/application/conversation/transcriptRows";
import {
  type AgentProjectionMaterial,
  type AgentSessionActions,
  type AgentSessionViewEntry,
} from "@/features/agent/application/session/sessionAccess";
import { type AgentStoreOwner } from "@/features/agent/adapters/agentStore";
import { type AgentOpeningCommand } from "@/features/agent/application/runtimeGateway";
const NO_OPENING_COMMANDS: readonly AgentOpeningCommand[] = [];

export function createAgentViewSelectors(
  useAgentStore: AgentStoreOwner["store"],
  navigation: Navigator,
) {
  function useAgentOpeningCommands(): readonly AgentOpeningCommand[] {
    const sessionId = navigation.use((location) => location.session);
    return useAgentStore(
      (state) => state.sessions[sessionId]?.openingCommands ?? NO_OPENING_COMMANDS,
    );
  }

  function useActiveAgentView<T>(select: (view: AgentSessionView) => T): T {
    const sessionId = navigation.use((location) => location.session);
    return useAgentStore((state) =>
      select(state.sessions[sessionId]?.view ?? EMPTY_AGENT_SESSION_VIEW),
    );
  }

  type AgentStoreState = ReturnType<typeof useAgentStore.getState>;

  class TranscriptRowsProjection {
    private cache: TranscriptRowCache = EMPTY_TRANSCRIPT_ROW_CACHE;
    private rows: readonly TranscriptRow[] = [];
    private previous?: AgentStoreState["sessions"][string];

    constructor(private readonly sessionId: string) {}

    select(state: AgentStoreState): readonly TranscriptRow[] {
      const entry = state.sessions[this.sessionId];
      // React can read the same external snapshot repeatedly. Project each
      // watch frame once so its transient messages keep their row identities.
      if (entry?.view === this.previous?.view && entry?.previews === this.previous?.previews)
        return this.rows;
      this.previous = entry;
      const view = entry?.view ?? EMPTY_AGENT_SESSION_VIEW;
      const built = buildTranscriptRows(
        entry ? withSessionPreviews(view, entry.previews) : view,
        this.cache,
      );
      this.cache = built.cache;
      if (
        built.rows.length === this.rows.length &&
        built.rows.every((row, index) => row === this.rows[index])
      ) {
        return this.rows;
      }
      this.rows = built.rows;
      return this.rows;
    }
  }

  function useCurrentRootRun() {
    return useActiveAgentView(selectCurrentRootRun);
  }

  function currentRootRunning(view: AgentSessionView): boolean {
    return selectCurrentRootRun(view)?.status === "running";
  }

  function useSupplementedRunId(): string | null {
    return useActiveAgentView((view) => {
      const run = selectCurrentRootRun(view);
      return run?.status === "running" && !run.stopping ? run.id : null;
    });
  }

  function useActiveEntry(select: (entry: AgentSessionViewEntry) => boolean): boolean {
    const sessionId = navigation.use((location) => location.session);
    return useAgentStore((state) => {
      const entry = state.sessions[sessionId];
      return entry !== undefined && select(entry);
    });
  }

  function useRunOpening(): boolean {
    return useActiveEntry(selectRunOpening);
  }

  function useMessageUnderWay(): boolean {
    return useActiveEntry(selectMessageUnderWay);
  }

  function subscribeAnySessionRunning(onChange: (running: boolean) => void): () => void {
    const anyRunning = (state: AgentStoreState) =>
      Object.values(state.sessions).some(({ view }) => currentRootRunning(view));
    let running = anyRunning(useAgentStore.getState());
    onChange(running);
    return useAgentStore.subscribe((state) => {
      const next = anyRunning(state);
      if (running === next) return;
      running = next;
      onChange(next);
    });
  }

  function useHasPrecedingRootRun(runId: string | null): boolean {
    return useActiveAgentView((view) =>
      Boolean(runId && selectRootRollbackBoundary(view.runsById.values(), runId)?.toRunId),
    );
  }

  function useSessionActions(): AgentSessionActions | null {
    const sessionId = navigation.use((location) => location.session);
    return useAgentStore((state) => state.sessions[sessionId]?.actions ?? null);
  }

  function useInputTarget() {
    const sessionId = navigation.use((location) => location.session);
    return useAgentStore(useShallow((state) => selectInputTarget(state.sessions[sessionId])));
  }

  function useRootNarrativeMessages(): Message[] {
    const view = useActiveAgentView((current) => current);
    return useMemo(() => selectRootNarrativeMessages(view), [view]);
  }

  function useUnknownOutcomes(): readonly UnknownOutcome[] {
    const view = useActiveAgentView((current) => current);
    return useMemo(() => selectUnknownOutcomes(view), [view]);
  }

  function useSteerInputs(): Message[] {
    const messages = useActiveAgentView((view) => view.messages);
    return useMemo(
      () =>
        messages.filter(
          (message) => message.steer && message.runId === null && !hasSettledSteerFeedback(message),
        ),
      [messages],
    );
  }

  function useTranscriptRows(): readonly TranscriptRow[] {
    const sessionId = navigation.use((location) => location.session);
    const selectRows = useMemo(() => {
      const projection = new TranscriptRowsProjection(sessionId);
      return (state: AgentStoreState): readonly TranscriptRow[] => projection.select(state);
    }, [sessionId]);
    return useAgentStore(selectRows);
  }

  function useAgentProblem(): DisplayedSessionProblem | null {
    const sessionId = navigation.use((location) => location.session);
    return useAgentStore(
      useShallow((state) => {
        const entry = state.sessions[sessionId];
        return entry?.problem.displayed(sessionId, entry.view) ?? null;
      }),
    );
  }

  function useAgentSharedMaterial<T = unknown>(path?: string): AgentProjectionMaterial<T> {
    const sessionId = navigation.use((location) => location.session);
    return useAgentStore(
      useShallow((state) => {
        const entry = state.sessions[sessionId];
        return {
          generation: entry?.viewEpoch ?? 0n,
          value: selectFromShared<T>(entry?.view.shared ?? EMPTY_AGENT_SESSION_VIEW.shared, path),
        };
      }),
    );
  }

  function getCurrentSessionView(): AgentSessionView {
    const sessionId = navigation.get().session;
    return useAgentStore.getState().sessions[sessionId]?.view ?? EMPTY_AGENT_SESSION_VIEW;
  }

  function selectFromShared<T>(
    shared: Record<string, unknown>,
    path: string | undefined,
  ): T | undefined {
    let current: unknown = shared;
    if (!path) return current as T;
    for (const segment of path.split(".")) {
      if (current == null || typeof current !== "object") return undefined;
      current = (current as Record<string, unknown>)[segment];
    }
    return current as T;
  }

  return {
    useAgentOpeningCommands,
    useCurrentRootRun,
    useToolCalls: () => useActiveAgentView((view) => view.toolCalls),
    usePlan: () => useActiveAgentView((view) => view.plan),
    useOpenSet: () => useActiveAgentView((view) => view.openSet),
    useSupplementedRunId,
    useRunOpening,
    useMessageUnderWay,
    subscribeAnySessionRunning,
    useHasPrecedingRootRun,
    useSessionActions,
    useInputTarget,
    useRootNarrativeMessages,
    useUnknownOutcomes,
    useSteerInputs,
    useTranscriptRows,
    useHistoryId: () => useActiveAgentView((view) => view.historyId),
    useEarlierHistoryCursor: () => useActiveAgentView((view) => view.beforeItems),
    useAgentProblem,
    useAgentSharedMaterial,
    getCurrentSessionView,
  };
}
