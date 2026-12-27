export {
  useActivePlace,
  useActiveSession,
  useActiveSessionWorkspace,
  useActiveSessionId,
  useConversationKey,
  useDraftOpening,
  useDraftPlace,
  useObserveActiveSession,
  resolvedWorkspaceCwd,
  resolvedWorkspaceId,
  isWorkspaceResolving,
  type ActiveSessionWorkspaceSelection,
} from "@/features/agent/application/session/activeSession";
export type { SessionForkReview } from "@/features/agent/application/runtimeGateway";
export { type AgentSessionLifecycle } from "@/features/agent/application/session/sessionSelectionModel";
export {
  useHiddenSessions,
  useReconcilePersistedAgentSessions,
  useSetSessionHidden,
} from "@/features/agent/application/session/sessionList";
export {
  sessionPlace,
  type SessionFolder,
  type SessionPlace,
} from "@/features/agent/application/session/sessionPlace";
export {
  isBlankSession,
  isSessionHidden,
  type HiddenSessions,
  type SessionListEntry,
} from "@/features/agent/application/session/sessionListVisibility";
export {
  AGENT_SESSIONS_KEY,
  AGENT_SESSION_SUMMARY_KEY,
  fetchAgentSessionSummary,
  invalidateAgentSessions,
  useAgentSessions,
  useAgentSessionSummary,
  type AgentSessionSummary,
  type AgentSessionRootOutcome,
  type AgentSessionChildFailure,
} from "@/features/agent/application/session/sessionQueries";
export {
  isRunOutcomeRead,
  unreadChildFailures,
  type ChildFailureReads,
  type RunOutcomeReads,
} from "@/features/agent/application/session/outcomeReads";
export {
  useMarkRunOutcomeRead,
  useRunOutcomeReads,
  useChildFailureReads,
  useMarkChildFailureRead,
} from "@/features/agent/application/session/useOutcomeReads";
export { sessionDisplayTitle } from "@/features/agent/presentation/sessionTitle";
export { useDeleteSession } from "@/features/agent/application/session/deleteSession";
export { useToggleFavorite } from "@/features/agent/application/session/favoriteSession";
export {
  useAcknowledgeEffects,
  useUnknownOutcomes,
} from "@/features/agent/application/session/unknownOutcomes";
export {
  useSetSessionModel,
  useSessionFork,
} from "@/features/agent/application/session/useSessionCommands";

export type { RollbackScope } from "@/features/agent/application/runtimeGateway";
