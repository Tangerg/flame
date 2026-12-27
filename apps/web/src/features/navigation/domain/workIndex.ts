import type { ObservedSession } from "@/features/agent/public/sessionView";
import {
  type AgentSessionChildFailure,
  type AgentSessionSummary,
  type SessionListEntry,
} from "@/features/agent/public/session";

export interface WorkSession extends SessionListEntry, ObservedSession {
  lastRootId?: string;
  title: string;
  unreadOutcome?: { runId: string; kind: "result" | "failure" };
  childFailures?: readonly AgentSessionChildFailure[];
  pendingReviews?: number;
  preferences: AgentSessionSummary["preferences"];
  projectName?: string;
  worktreeName?: string;
  workspace: AgentSessionSummary["workspace"];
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

// Most pressing first: a group reports only the strongest signal among its sessions.
const SIGNALS = ["waiting", "failure", "childFailure", "review", "running", "result"] as const;

export type WorkSignal = (typeof SIGNALS)[number];

export function sessionSignal(session: WorkSession): WorkSignal | undefined {
  if (sessionIsWaiting(session)) return "waiting";
  if (session.unreadOutcome?.kind === "failure") return "failure";
  if (session.childFailures?.length) return "childFailure";
  if (session.pendingReviews) return "review";
  if (sessionIsRunning(session)) return "running";
  if (session.unreadOutcome) return "result";
  return undefined;
}

export function groupSignal(group: { sessions: readonly WorkSession[] }): WorkSignal | undefined {
  const present = new Set(group.sessions.map(sessionSignal));
  return SIGNALS.find((signal) => present.has(signal));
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
