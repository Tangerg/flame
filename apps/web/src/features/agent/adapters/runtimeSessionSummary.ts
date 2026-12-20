import {
  asSessionId,
  compareRuntimeInstants,
  isErrorType,
  type FlameClient,
  type SessionCard,
  type Workspace,
} from "@flame/runtime-client";
import {
  type AgentSessionSummary,
  type AgentSessionChildFailure,
} from "@/features/agent/application/session/sessionQueries";

export async function readRuntimeSessionSummaries(
  client: FlameClient,
  signal?: AbortSignal,
): Promise<AgentSessionSummary[]> {
  const cards = await client.sessions.list(undefined, signal).autoPagingToArray();
  if (!cards.length) return [];
  const catalog = await client.workspaces.list(undefined, signal).autoPagingToArray();
  const byId = new Map(catalog.map((value) => [value.id, value]));
  return Promise.all(
    cards.map((card) => summary(client, card, byId.get(card.session.workspaceId ?? ""), signal)),
  );
}

export async function readRuntimeSessionSummary(
  client: FlameClient,
  sessionId: string,
  signal?: AbortSignal,
): Promise<AgentSessionSummary | null> {
  try {
    const { card, defaults } = await client.sessions.get(asSessionId(sessionId), signal);
    return { ...(await summary(client, card, undefined, signal)), defaultModel: defaults.model };
  } catch (error) {
    if (isErrorType(error, "session_not_found")) return null;
    throw error;
  }
}

export async function sessionWorkspace(
  client: FlameClient,
  workspaceId: string,
  signal?: AbortSignal,
): Promise<Workspace> {
  const page = await client.workspaces.list({ workspaceId }, signal);
  const workspace = page.items[0];
  if (workspace?.id !== workspaceId) throw new Error("session workspace is unavailable");
  return workspace;
}

async function failedChildren(client: FlameClient, card: SessionCard, signal?: AbortSignal) {
  const failures: AgentSessionChildFailure[] = [];
  const { id, historyId, createdAt } = card.session;
  const root = card.activeRootId ?? card.lastRootId;
  for await (const child of client.runs.list(
    {
      sessionId: asSessionId(id),
      historyId,
      rootRunId: root,
      includeChildren: true,
      status: ["finished"],
    },
    signal,
  )) {
    if (
      !child.parentRunId ||
      child.rootRunId !== root ||
      !child.spawnedByItemId ||
      !child.finishedAt ||
      !child.outcome ||
      !child.rootRunId
    )
      continue;
    const type = child.outcome.kind;
    if (type !== "failed" && type !== "timedOut" && type !== "lost") continue;
    if (compareRuntimeInstants(child.finishedAt, createdAt) < 0) continue;
    const label = child.taskLabel;
    failures.push({
      runId: child.id,
      rootRunId: child.rootRunId,
      type,
      activityAt: child.finishedAt,
      ...(typeof label === "string" && { taskLabel: label }),
    });
  }
  return failures;
}

async function summary(
  client: FlameClient,
  card: SessionCard,
  known?: Workspace,
  signal?: AbortSignal,
): Promise<AgentSessionSummary> {
  const { session, activity, favorite, lastRootId, lastRootOutcome } = card;
  const workspace =
    known ??
    (session.workspaceId ? await sessionWorkspace(client, session.workspaceId, signal) : undefined);
  const childFailures = card.hasFailedChild ? await failedChildren(client, card, signal) : [];
  // A copied root precedes the new conversation. It cannot create unread work there.
  const outcome =
    activity === "idle" &&
    lastRootOutcome &&
    lastRootId &&
    compareRuntimeInstants(session.lastActivityAt, session.createdAt) > 0
      ? { runId: lastRootId, type: lastRootOutcome.kind, activityAt: session.lastActivityAt }
      : undefined;
  return {
    id: session.id,
    historyId: session.historyId,
    lastRootId,
    version: session.version,
    title: session.title,
    status: activity,
    favorite,
    ...(outcome && { lastRootOutcome: outcome }),
    ...(childFailures.length && { childFailures }),
    workspace: {
      path: workspace?.root.hostPath ?? "",
      availability:
        workspace?.state === "ready" && workspace.root.hostPath ? "available" : "unavailable",
    },
    ...(session.projectId && { projectId: session.projectId }),
    time: session.lastActivityAt,
  };
}
