import { expect, onTestFinished } from "vitest";
import { type FlameClient, type SessionId } from "@flame/runtime-client";
import {
  type GoalStatus,
  type MCPDirectoryTarget,
  type MCPServerID,
  type RunEvent,
  type RuntimeEvent,
  type RuntimeSubscribeRequest,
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

export async function observeRuntimeEvent<T>(
  iterator: AsyncIterator<RuntimeEvent>,
  detail: string,
  observe: (event: RuntimeEvent) => T | undefined | Promise<T | undefined>,
): Promise<T> {
  const deadline = testDeadline(detail);
  try {
    while (true) {
      const result = await Promise.race([iterator.next(), deadline.promise]);
      if (result.done) throw new Error(`runtime event stream ended before ${detail}`);
      const observation = await Promise.race([observe(result.value), deadline.promise]);
      if (observation !== undefined) return observation;
    }
  } finally {
    deadline.release();
  }
}

export function nextRuntimeEvent(
  iterator: AsyncIterator<RuntimeEvent>,
  type: RuntimeEvent["type"],
) {
  return observeRuntimeEvent(iterator, type, (event) => (event.type === type ? event : undefined));
}

function affectsSession(event: RuntimeEvent, sessionId: string) {
  return "sessionIds" in event && event.sessionIds?.includes(sessionId);
}

export function nextSingleSessionChange(
  iterator: AsyncIterator<RuntimeEvent>,
  type: RuntimeEvent["type"],
  sessionId: string,
) {
  return observeRuntimeEvent(iterator, `${type} for ${sessionId}`, (event) => {
    if (event.type !== type || !affectsSession(event, sessionId)) return;
    expect(event).toMatchObject({ sessionIds: [sessionId] });
    return event;
  });
}

export async function collectSessionRuntimeEvents(
  iterator: AsyncIterator<RuntimeEvent>,
  types: readonly RuntimeEvent["type"][],
  sessionId: string,
): Promise<RuntimeEvent[]> {
  const pending = new Set(types);
  const collected: RuntimeEvent[] = [];
  if (pending.size === 0) return collected;
  return observeRuntimeEvent(iterator, `changes for ${sessionId}: ${types.join(", ")}`, (event) => {
    if (!affectsSession(event, sessionId) || !pending.delete(event.type)) return;
    collected.push(event);
    if (pending.size === 0) return collected;
  });
}

export async function watchRuntimeEvents(client: FlameClient, request: RuntimeSubscribeRequest) {
  const controller = new AbortController();
  const subscription = await client.runtimeEvents.subscribe(request, controller.signal);
  const events = subscription.events[Symbol.asyncIterator]();
  const close = async () => {
    controller.abort();
    await events.return?.();
  };
  onTestFinished(close);
  return { events, close };
}

export async function watchGoal(client: FlameClient, sessionId: SessionId) {
  const { events } = await watchRuntimeEvents(client, { topics: ["goals.changed"] });
  return (status?: GoalStatus | null) => {
    const detail = `Goal ${sessionId} change (${status === null ? "cleared" : (status ?? "any status")})`;
    return observeRuntimeEvent(events, detail, async (event) => {
      if (event.type !== "goals.changed" || !affectsSession(event, sessionId)) return;
      const goal = await client.goals.get(sessionId);
      if (status === undefined || (goal?.status ?? null) === status) return goal;
    });
  };
}

// Managed owners and other servers publish on the same topic, so a test waits
// for the change that names its own user server.
export function nextUserMCPChange(events: AsyncIterator<RuntimeEvent>, server: string) {
  return observeRuntimeEvent(events, `MCP ${server} change`, (event) =>
    event.type === "mcp.changed" &&
    event.servers?.some((id) => id.origin.type === "user" && id.name === server)
      ? event
      : undefined,
  );
}

export async function readMCPDirectoryTarget(
  client: FlameClient,
  name: string,
): Promise<MCPDirectoryTarget> {
  const { items } = await client.mcp.list();
  const server = items.find(({ id }) => id.origin.type === "user" && id.name === name);
  if (!server?.revision) throw new Error(`No directory revision for MCP server ${name}`);
  return { server: server.id, expectedRevision: server.revision };
}

export async function deleteUserMCPServers(client: FlameClient, ...names: string[]) {
  const { items } = await client.mcp.list();
  for (const { id, revision } of items) {
    if (id.origin.type === "user" && names.includes(id.name))
      await client.mcp.delete({ server: id, expectedRevision: revision });
  }
}

export function waitForUserMCPConnection(
  client: FlameClient,
  events: AsyncIterator<RuntimeEvent>,
  server: string,
) {
  const matches = (id: MCPServerID) => id.origin.type === "user" && id.name === server;
  return observeRuntimeEvent(events, `MCP ${server} connection`, async (event) => {
    if (event.type !== "mcp.changed" || !event.servers?.some(matches)) return;
    const { items } = await client.mcp.list();
    return items.find(({ id, status }) => matches(id) && status.type === "connected");
  });
}

export async function collectRunEvents(events: AsyncIterable<RunEvent>): Promise<RunEvent[]> {
  const collected: RunEvent[] = [];
  for await (const event of events) collected.push(event);
  return collected;
}

export function originalOpeningEvents<R>(
  opening: import("@flame/runtime-client").RunOpeningResult<R>,
): AsyncIterable<RunEvent> {
  if (opening.observation.type !== "stream") throw new Error("expected an opening stream");
  return opening.observation.events;
}
