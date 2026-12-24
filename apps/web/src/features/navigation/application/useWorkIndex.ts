import { useMemo } from "react";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";
import {
  useActiveWorkspaceViewId,
  useWorkspaceDock,
} from "@/features/workspace/public/navigation";
import { useProjects } from "@/features/projects/public/projects";
import {
  resolvedWorkspaceId,
  useActiveSessionWorkspace,
  useActiveSessionId,
  useRunOutcomeReads,
  useChildFailureReads,
  useHiddenSessions,
} from "@/features/agent/public/session";
import { useAgentSessions } from "@/features/agent/public/session";
import { type AgentSessionSummary } from "@/features/agent/public/session";
import { type WorkIndex } from "@/features/navigation/domain/workIndex";
import { buildWorkIndex } from "@/features/navigation/application/buildWorkIndex";
import { useSessionReviews } from "@/features/navigation/application/sessionReviews";
const EMPTY_SESSIONS: AgentSessionSummary[] = [];

export function useWorkIndex(): WorkIndex {
  const folders = useWorkspaceFolders();
  const projects = useProjects();
  const { data: sessions = EMPTY_SESSIONS } = useAgentSessions();
  const readOutcomes = useRunOutcomeReads();
  const childFailureReads = useChildFailureReads();
  const hiddenSessions = useHiddenSessions();
  const activeSessionId = useActiveSessionId();
  const workspace = useActiveSessionWorkspace();
  const dock = useWorkspaceDock();
  // A Session's own Dock can fill the workspace without leaving the Session.
  const inSession = useActiveWorkspaceViewId() === null || dock.filling;
  const reviews = useSessionReviews();
  const unsent = useComposer().useSessionsWithInput();

  const content = useMemo(() => {
    const pendingReviews = new Map<string, number>();
    for (const { sessionId } of reviews)
      pendingReviews.set(sessionId, (pendingReviews.get(sessionId) ?? 0) + 1);
    return buildWorkIndex({
      folders: folders.data,
      projects: projects.data,
      sessions,
      keptSessions: new Set([activeSessionId, ...unsent]),
      hiddenSessions,
      readOutcomes,
      childFailureReads,
      pendingReviews,
    });
  }, [
    folders.data,
    projects.data,
    sessions,
    activeSessionId,
    unsent,
    hiddenSessions,
    readOutcomes,
    childFailureReads,
    reviews,
  ]);
  const { groups } = content;

  return {
    ...content,
    activeSessionId: inSession ? activeSessionId : "",
    activeWorkspaceId: inSession && activeSessionId ? resolvedWorkspaceId(workspace) : undefined,
    isLoading: folders.isPending && groups === undefined,
    error: folders.isError && groups === undefined ? folders.error : undefined,
    retry: () => void folders.refetch(),
  };
}
