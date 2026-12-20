import {
  type AgentSessionChildFailure,
  type SessionListEntry,
} from "@/features/agent/public/session";

export interface WorkSession extends SessionListEntry {
  version: string;
  historyId: string;
  lastRootId?: string;
  title: string;
  unreadOutcome?: { runId: string; kind: "result" | "failure" };
  childFailures?: readonly AgentSessionChildFailure[];
  pendingReviews?: number;
  favorite: boolean;
  projectId?: string;
  projectName?: string;
  workspaceId?: string;
  workspacePath: string;
  time: string;
}

export interface WorkFolder {
  id: string;
  path?: string;
  name: string;
  cwdMissing?: boolean;
}

export interface WorkGroup {
  folder: WorkFolder;
  sessions: WorkSession[];
}

export interface WorkProject {
  id: string;
  name: string;
  archived: boolean;
}

export interface WorkProjectGroup {
  project: WorkProject;
  sessions: WorkSession[];
}

export function sessionIsRunning(session: WorkSession): boolean {
  return session.status === "running";
}

export function sessionIsWaiting(session: WorkSession): boolean {
  return session.status === "waiting";
}

export function sessionNeedsAttention(session: WorkSession): boolean {
  return (
    sessionIsWaiting(session) ||
    session.unreadOutcome?.kind === "failure" ||
    Boolean(session.childFailures?.length || session.pendingReviews)
  );
}

export function workGroupPendingCount(group: { sessions: readonly WorkSession[] }): number {
  return group.sessions.filter(sessionNeedsAttention).length;
}

export function workGroupHasRunning(group: { sessions: readonly WorkSession[] }): boolean {
  return group.sessions.some(sessionIsRunning);
}

export interface WorkIndexContent {
  groups: WorkGroup[] | undefined;
  projects: WorkProjectGroup[] | undefined;
  recents: WorkSession[];
  hidden: WorkSession[];
}

export interface WorkIndex extends WorkIndexContent {
  activeSessionId: string;
  activeWorkspaceId: string | undefined;
  isLoading: boolean;
  error: unknown;
  retry: () => void;
}
