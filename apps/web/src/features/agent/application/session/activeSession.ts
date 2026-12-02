import { useAgentDependencies } from "@/features/agent/application/agentContext";
import {
  type AgentSessionSummary,
  useAgentSessionSummary,
} from "@/features/agent/application/session/sessionQueries";

export type ActiveSessionWorkspaceSelection =
  { status: "ready"; cwd?: string } | { status: "resolving"; sessionId: string };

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

export function useObserveActiveSession(): void {
  useAgentDependencies().useObserveActiveSession();
}

export function useActiveSession(): AgentSessionSummary | undefined {
  return useAgentSessionSummary(useActiveSessionId() || undefined).data ?? undefined;
}

export function useActiveSessionWorkspace(): ActiveSessionWorkspaceSelection {
  const sessionId = useActiveSessionId();
  const { data: session } = useAgentSessionSummary(sessionId || undefined);
  if (!sessionId) return { status: "ready" };
  return session
    ? { status: "ready", cwd: session.workspace.path }
    : { status: "resolving", sessionId };
}
