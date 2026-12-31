import { useMemo, useState } from "react";
import { useComposer } from "@/features/composer/public/composer";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useProjects } from "@/features/projects/public/projects";
import {
  resolvedWorkspaceId,
  useActiveSessionWorkspace,
  useActiveSessionId,
  useRunOutcomeReads,
  useChildFailureReads,
  useHiddenSessions,
  useAgentSessions,
} from "@/features/agent/public/session";
import type { WorkIndex } from "@/features/navigation/domain/workIndex";
import { buildWorkIndex, shareUnchanged } from "./buildWorkIndex";
import { useSessionReviews } from "./sessionReviews";

export function useWorkIndex(): WorkIndex {
  const {
    data: folders,
    isError: isFoldersError,
    error: foldersError,
    refetch: refetchFolders,
  } = useWorkspaceFolders();
  const projects = useProjects();
  const sessions = useAgentSessions();
  const readOutcomes = useRunOutcomeReads();
  const childFailureReads = useChildFailureReads();
  const hiddenSessions = useHiddenSessions();
  const activeSessionId = useActiveSessionId();
  const workspace = useActiveSessionWorkspace();
  const isSessionShown = useWorkspace().navigation.useSessionShown();
  const reviews = useSessionReviews();
  const unsent = useComposer().useSessionsWithInput();

  const built = useMemo(() => {
    const pendingReviews = new Map<string, number>();
    for (const { sessionId } of reviews) {
      pendingReviews.set(sessionId, (pendingReviews.get(sessionId) ?? 0) + 1);
    }
    // Only their Sessions tell what a folder or a Project holds.
    const settled = !sessions.isPending;
    return buildWorkIndex({
      folders: settled ? folders : undefined,
      projects: settled ? projects.data : undefined,
      sessions: sessions.data,
      keptSessions: new Set([activeSessionId, ...unsent]),
      hiddenSessions,
      readOutcomes,
      childFailureReads,
      pendingReviews,
    });
  }, [
    folders,
    projects.data,
    sessions.data,
    sessions.isPending,
    activeSessionId,
    unsent,
    hiddenSessions,
    readOutcomes,
    childFailureReads,
    reviews,
  ]);

  const [shared, setShared] = useState({ built, content: built });
  if (shared.built !== built) {
    setShared({ built, content: shareUnchanged(shared.content, built) });
  }
  const { content } = shared;

  const shownSessionId = isSessionShown ? activeSessionId : "";
  const activeWorkspaceId = shownSessionId ? resolvedWorkspaceId(workspace) : undefined;
  const isUnread = content.groups === undefined;
  return {
    ...content,
    activeSessionId: shownSessionId,
    activeWorkspaceId,
    isLoading: isUnread && !isFoldersError,
    error: isUnread && isFoldersError ? foldersError : undefined,
    retry: () => void refetchFolders(),
  };
}
