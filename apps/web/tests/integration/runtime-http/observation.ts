import { expect, onTestFinished } from "vitest";
import { type CatalogEvent, type FlameClient, type SessionId } from "@flame/runtime-client";
import {
  type WatchStart,
  type SessionInfo,
  type GoalStatus,
  type MCPServerTarget,
  type ModelCall,
  type GetRunRequest,
  type Started,
  type Run,
  type SessionKey,
  type AnswerSet,
  type RespondRunRequest,
  type Answer,
  type Invalidation,
  type TopicName,
  type WatchRuntimeRequest,
} from "@flame/runtime-client/wire";

const runtimeNotReadyStatus = 503;

const readinessPollMilliseconds = 100;

export const defaultTestDeadlineMilliseconds = 5_000;

// A spawned process (the Runtime, its runner, a package backend) starts while
// every first-party backend starts beside it, so its readiness gets the
// startup budget rather than the in-process event deadline.
export const processStartupMilliseconds = 20_000;

function testDeadline(
  detail: string,
  timeoutMilliseconds = defaultTestDeadlineMilliseconds,
): { promise: Promise<never>; release: () => void } {
  const { promise, reject } = Promise.withResolvers<never>();
  const timer = setTimeout(
    () => reject(new Error(`timed out waiting for ${detail}`)),
    timeoutMilliseconds,
  );
  return { promise, release: () => clearTimeout(timer) };
}

export async function within<T>(
  promise: Promise<T>,
  detail: string,
  timeoutMilliseconds = defaultTestDeadlineMilliseconds,
): Promise<T> {
  const deadline = testDeadline(detail, timeoutMilliseconds);
  try {
    return await Promise.race([promise, deadline.promise]);
  } finally {
    deadline.release();
  }
}

export async function waitUntilReady(
  baseUrl: string,
  processError: () => string,
  readyBefore = Date.now() + processStartupMilliseconds,
): Promise<void> {
  const signal = AbortSignal.timeout(Math.max(0, readyBefore - Date.now()));
  while (Date.now() < readyBefore) {
    try {
      const response = await fetch(`${baseUrl}/health/ready`, { signal });
      await response.arrayBuffer();
      if (response.ok) return;
      if (response.status !== runtimeNotReadyStatus)
        throw new Error(`unexpected runtime readiness status ${response.status}`);
    } catch (cause) {
      if (signal.aborted)
        throw new Error(`runtime did not become ready: ${processError()}`, { cause });
      if (!(
        cause instanceof TypeError &&
        cause.cause instanceof Error &&
        "code" in cause.cause &&
        cause.cause.code === "ECONNREFUSED"
      ))
        throw cause;
    }
    await new Promise((resolve) => setTimeout(resolve, readinessPollMilliseconds));
  }
  throw new Error(`runtime did not become ready: ${processError()}`);
}

export async function observeInvalidation<T>(
  iterator: AsyncIterator<CatalogEvent>,
  detail: string,
  observe: (event: Invalidation) => T | undefined | Promise<T | undefined>,
  timeoutMilliseconds = defaultTestDeadlineMilliseconds,
): Promise<T> {
  const deadline = testDeadline(detail, timeoutMilliseconds);
  try {
    while (true) {
      const result = await Promise.race([iterator.next(), deadline.promise]);
      if (result.done) throw new Error(`runtime event stream ended before ${detail}`);
      if (!result.value.invalidate)
        throw new Error(
          `unexpected catalog resync before ${detail}: ${result.value.resync.reason}`,
        );
      const observation = await Promise.race([observe(result.value.invalidate), deadline.promise]);
      if (observation !== undefined) return observation;
    }
  } finally {
    deadline.release();
  }
}

export function nextInvalidation(iterator: AsyncIterator<CatalogEvent>, type: TopicName) {
  return observeInvalidation(iterator, type, (event) =>
    event.topic.name === type ? event : undefined,
  );
}

function affectsSession(event: Invalidation, sessionId: string) {
  return (
    event.topic.sessionId === sessionId ||
    (event.ref?.type === "Session" && event.ref.id === sessionId)
  );
}

// A committed session change marks the end of earlier catalog writes on the same stream.
export function catalogBeforeSessionChange(
  iterator: AsyncIterator<CatalogEvent>,
  sessionId: string,
) {
  const topics: TopicName[] = [];
  return observeInvalidation(iterator, `session marker for ${sessionId}`, (event) => {
    if (event.topic.name === "sessions" && affectsSession(event, sessionId)) return topics;
    topics.push(event.topic.name);
  });
}

export function nextSingleSessionChange(
  iterator: AsyncIterator<CatalogEvent>,
  type: TopicName,
  sessionId: string,
) {
  return observeInvalidation(iterator, `${type} for ${sessionId}`, (event) => {
    if (event.topic.name !== type || !affectsSession(event, sessionId)) return;
    if (!event.topic.sessionId) expect(event.ref).toEqual({ type: "Session", id: sessionId });
    return event;
  });
}

export async function collectSessionChanges(
  iterator: AsyncIterator<CatalogEvent>,
  types: readonly TopicName[],
  sessionId: string,
): Promise<Invalidation[]> {
  const pending = new Set(types);
  const collected: Invalidation[] = [];
  if (pending.size === 0) return collected;
  return observeInvalidation(iterator, `changes for ${sessionId}: ${types.join(", ")}`, (event) => {
    if (!affectsSession(event, sessionId) || !pending.delete(event.topic.name)) return;
    collected.push(event);
    if (pending.size === 0) return collected;
  });
}

/** The caller closes the subscription. Within a test, `watchCatalog` does it. */
export async function openCatalog(client: FlameClient, request: WatchRuntimeRequest) {
  const controller = new AbortController();
  const subscription = await client.runtime.watch(request, controller.signal);
  const events = subscription.events[Symbol.asyncIterator]();
  const close = async () => {
    controller.abort();
    await events.return?.();
  };
  return { events, close };
}

export async function watchCatalog(client: FlameClient, request: WatchRuntimeRequest) {
  const catalog = await openCatalog(client, request);
  onTestFinished(catalog.close);
  return catalog;
}

// Installed backends start beside Runtime. One that arrives later would join the
// changes a test observes.
export async function installedBackendsSettled(client: FlameClient) {
  const { events, close } = await watchCatalog(client, { topics: [{ name: "mcp" }] });
  const ready = async () => {
    const servers = await client.mcp.servers({ origin: "installation" }).autoPagingToArray();
    return servers.every(({ state }) => state !== "connecting") || undefined;
  };
  if (!(await ready()))
    await observeInvalidation(events, "installed backends", ready, processStartupMilliseconds);
  await close();
}

export async function watchGoal(client: FlameClient, sessionId: SessionId) {
  const { historyId } = (await client.sessions.get(sessionId)).card.session;
  const { events } = await watchCatalog(client, { topics: [{ name: "goals", sessionId }] });
  return (status?: GoalStatus | null) => {
    const detail = `Goal ${sessionId} change (${status === null ? "cleared" : (status ?? "any status")})`;
    return observeInvalidation(events, detail, async (event) => {
      if (event.topic.name !== "goals" || !affectsSession(event, sessionId)) return;
      const { current: goal } = await client.goals.get({ sessionId, historyId });
      if (status === undefined || (goal?.status ?? null) === status) return goal;
    });
  };
}

// Managed owners and other servers publish on the same topic, so a test waits
// for the change that names its own user server.
export function nextUserMCPChange(events: AsyncIterator<CatalogEvent>, server: string) {
  return observeInvalidation(events, `MCP ${server} change`, (event) =>
    event.topic.name === "mcp" && event.ref?.type === "Server" && event.ref.id === server
      ? event
      : undefined,
  );
}

export async function readMCPServerTarget(
  client: FlameClient,
  name: string,
): Promise<MCPServerTarget> {
  const items = await client.mcp.servers({ origin: "user" }).autoPagingToArray();
  const server = items.find((entry) => entry.name === name);
  if (!server) throw new Error(`No MCP server ${name}`);
  return { serverId: server.id, version: server.version };
}

export async function deleteUserMCPServers(client: FlameClient, ...names: string[]) {
  const servers = await client.mcp.servers({ origin: "user" }).autoPagingToArray();
  for (const server of servers) {
    if (names.includes(server.name))
      await client.mcp.delete({ serverId: server.id, version: server.version });
  }
}

export function waitForUserMCPConnection(
  client: FlameClient,
  events: AsyncIterator<CatalogEvent>,
  serverId: string,
) {
  return observeInvalidation(events, `MCP ${serverId} connection`, async (event) => {
    if (event.topic.name !== "mcp" || event.ref?.type !== "Server" || event.ref.id !== serverId)
      return;
    const { items } = await client.mcp.servers({ serverId });
    return items.find((server) => server.id === serverId && server.state === "ready");
  });
}

export function sessionKey({ sessionId, historyId }: SessionKey): SessionKey {
  return { sessionId, historyId };
}

export function runKey({ sessionId, historyId, runId }: GetRunRequest): GetRunRequest {
  return { sessionId, historyId, runId };
}

/** What Runtime recorded about the model calls of a Run, in the order they started. */
export async function modelCalls(client: FlameClient, run: GetRunRequest): Promise<ModelCall[]> {
  const traces = await client.trajectory
    .list({ ...runKey(run), kind: "modelCall" })
    .autoPagingToArray();
  return Promise.all(
    traces.map(({ callId }) => client.modelCalls.get({ ...sessionKey(run), callId: callId! })),
  );
}

export function initialView(start: WatchStart) {
  if (start.kind !== "snapshot") throw new Error("missing initial session snapshot");
  return start.view;
}

// Watch registers before its first read, so a change is visible even if it
// outraced the command that caused it.
export async function awaitSession<T>(
  client: FlameClient,
  sessionId: string,
  detail: string,
  observe: (info: SessionInfo | undefined, signal: AbortSignal) => Promise<T | undefined>,
): Promise<T> {
  const signal = AbortSignal.timeout(processStartupMilliseconds);
  const { result, events } = await client.sessions.watch({ sessionId, previews: false }, signal);
  const iterator = events[Symbol.asyncIterator]();
  try {
    let info: SessionInfo | undefined = initialView(result).info;
    for (;;) {
      const observation = await observe(info, signal);
      if (observation !== undefined) return observation;
      const next = await iterator.next();
      if (next.done || next.value.reset) throw new Error(`watch ended before ${detail}`);
      info = next.value.change?.info;
    }
  } finally {
    await iterator.return?.();
  }
}

export function awaitRun(
  client: FlameClient,
  target: GetRunRequest,
  status: "finished" | "waiting" = "finished",
): Promise<Run> {
  const detail = `${target.runId} reached ${status}`;
  return awaitSession(client, target.sessionId, detail, async (info, signal) => {
    const current = info?.current;
    const run =
      current?.active?.id === target.runId
        ? current.active
        : current?.latest?.id === target.runId
          ? current.latest
          : (await client.runs.get(runKey(target), signal)).run;
    if (run.historyId !== target.historyId) throw new Error("run appeared in a different history");
    if (run.status === status) return run;
    if (run.status === "finished")
      throw new Error(`expected ${status}, run finished with ${JSON.stringify(run.outcome)}`);
    return undefined;
  });
}

export async function waitingSet(client: FlameClient, started: Started) {
  await awaitRun(client, started, "waiting");
  const set = await client.requests.openSet({ ...sessionKey(started), rootRunId: started.runId });
  expect(set.requiredCount).toBe(set.requests.length);
  if (!set.condition || !set.requiredCount) throw new Error("expected an answerable request set");
  return { ...set, condition: set.condition };
}

export function response(
  set: AnswerSet & { condition: string },
  ...answers: Answer[]
): RespondRunRequest {
  return { ...sessionKey(set), rootRunId: set.rootRunId, condition: set.condition, answers };
}

export function answerText(set: AnswerSet & { condition: string }, text: string) {
  const [question] = set.requests;
  if (set.requests.length !== 1 || question?.kind !== "question")
    throw new Error("expected one question");
  const [field] = question.options.fields;
  if (question.options.fields.length !== 1 || field?.kind !== "text")
    throw new Error("expected one text field");
  return response(set, {
    requestId: question.id,
    decision: "answer",
    values: [{ text }],
  });
}

export function onlyApproval(set: AnswerSet) {
  const [request] = set.requests;
  if (set.requests.length !== 1 || request?.kind !== "approval")
    throw new Error("expected a single approval");
  return request;
}

export async function providerTarget(client: FlameClient, provider: string) {
  const { items, next } = await client.providers.list({ provider });
  if (items.length !== 1 || items[0]?.id !== provider || next)
    throw new Error("missing or ambiguous provider " + provider);
  return { provider, version: items[0].version };
}

export async function managedSkillTarget(client: FlameClient, name: string) {
  const found = (await client.skills.library().autoPagingToArray()).find(
    (skill) => skill.name === name,
  );
  if (!found) throw new Error(`No managed Skill ${name}`);
  return { skillId: found.id, version: found.version };
}
