import {
  asSessionId,
  compareRuntimeInstants,
  isErrorType,
  type FlameClient,
  type SessionCard,
  type SessionInfo,
  type Workspace,
  getWorkspace,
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
    const session = await client.sessions.get(asSessionId(sessionId), signal);
    return await runtimeSessionSummary(client, session, signal);
  } catch (error) {
    if (isErrorType(error, "not_found")) return null;
    throw error;
  }
}

export async function runtimeSessionSummary(
  client: FlameClient,
  { card, defaults }: SessionInfo,
  signal?: AbortSignal,
): Promise<AgentSessionSummary> {
  return { ...(await summary(client, card, undefined, signal)), defaults };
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
  const { session, activity, preferences, lastRootId, lastRootOutcome } = card;
  const workspace =
    known ??
    (session.workspaceId ? await getWorkspace(client, session.workspaceId, signal) : undefined);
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
    isolated: session.isolated,
    lastRootId,
    version: session.version,
    title: session.title,
    status: activity,
    preferences,
    ...(outcome && { lastRootOutcome: outcome }),
    ...(childFailures.length && { childFailures }),
    workspace: {
      id: session.workspaceId,
      kind: workspace?.kind,
      repositoryId: workspace?.repositoryId,
      path: workspace?.root.hostPath ?? "",
      availability:
        workspace?.state === "ready" && workspace.root.hostPath ? "available" : "unavailable",
    },
    ...(session.projectId && { projectId: session.projectId }),
    time: session.lastActivityAt,
  };
}
