import { useSyncExternalStore } from "react";
import { type HistoryRewrite } from "@/features/agent/application/agentCommandOwner";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import { sessionPlace, type SessionPlace } from "@/features/agent/application/session/sessionPlace";
import {
  type AgentSessionSummary,
  useAgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";

export type ActiveSessionWorkspaceSelection =
  | { status: "ready"; workspaceId?: string; cwd?: string }
  | { status: "resolving"; sessionId: string };

export function resolvedWorkspaceId(
  selection: ActiveSessionWorkspaceSelection,
): string | undefined {
  return selection.status === "ready" ? selection.workspaceId : undefined;
}

export function resolvedWorkspaceCwd(
  selection: ActiveSessionWorkspaceSelection,
): string | undefined {
  return selection.status === "ready" ? selection.cwd : undefined;
}

export function isWorkspaceResolving(selection: ActiveSessionWorkspaceSelection): boolean {
  return selection.status === "resolving";
}

export function useActiveSessionId(): string {
  const agentAccess = useAgentDependencies();

  return agentAccess.state.useActiveSessionId();
}

/** Where the next Session will work. Null until the first Session catalog suggests a place. */
export function useDraftPlace(): SessionPlace | null {
  return useAgentDependencies().state.useDraftPlace();
}

/** True while the first message opens its Session behind the draft. */
export function useDraftOpening(): boolean {
  return useAgentDependencies().state.useDraftOpening();
}

/** Stays the same when the first message turns a draft into its Session. */
export function useConversationKey(): string {
  const { state } = useAgentDependencies();
  return state.conversationKey(state.useActiveSessionId());
}

/** What this window is doing to the active Session's history. */
export function useHistoryRewrite(): HistoryRewrite | null {
  const { commands } = useAgentDependencies();
  const sessionId = useActiveSessionId();
  return useSyncExternalStore(commands.subscribe, () => commands.historyRewrite(sessionId));
}

export function useObserveActiveSession(): void {
  useAgentDependencies().useObserveActiveSession();
}

export function useActiveSession(): AgentSessionSummary | undefined {
  return useAgentSessionSummary(useActiveSessionId() || undefined).data ?? undefined;
}

/** Where the page can work: in the active Session's place, or in the draft's. */
export function useActivePlace(): SessionPlace | undefined {
  const sessionId = useActiveSessionId();
  const session = useActiveSession();
  const draft = useDraftPlace();
  if (sessionId) return session && sessionPlace(session);
  return draft ?? undefined;
}

/** The folder on the page: the active Session's, or the one the draft will work in. */
export function useActiveSessionWorkspace(): ActiveSessionWorkspaceSelection {
  const sessionId = useActiveSessionId();
  const { data: session } = useAgentSessionSummary(sessionId || undefined);
  const folder = useDraftPlace()?.folder;
  if (!sessionId) return { status: "ready", workspaceId: folder?.workspaceId, cwd: folder?.path };
  return session
    ? { status: "ready", workspaceId: session.workspace.id, cwd: session.workspace.path }
    : { status: "resolving", sessionId };
}
