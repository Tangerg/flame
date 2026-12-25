import { canonicalJSON } from "@frame/sdk/json";
import {
  asSessionId,
  type RunCommandRecovery,
  type SessionView,
  type FlameClient,
  type SessionKey,
  type Item,
  type Run,
  type RunDetail,
  type Started,
  type Responded,
  type AnswerSet,
  type InputRecord,
  isErrorType,
} from "@flame/runtime-client";
import type {
  AgentHistoryPage,
  AgentOpeningCommand,
  AgentSessionMaterialRead,
  AgentUnresolvedSteer,
} from "@/features/agent/application/runtimeGateway";
import type { AgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { runtimeRun } from "./runtimeAgentFacts";
import { loadMedia, pendingInput, resolveBody } from "./runtimeContent";
import { acceptedOpening, type RuntimeRunOpenings } from "./runtimeRunOpenings";

class ChangedView extends Error {}

// The Session has moved on from the view whose details are being read.
const OUTDATED = [
  "request_closed",
  "run_finished",
  "cursor_expired",
  "version_conflict",
  "history_changed",
  "not_found",
] as const;

function keyOf(view: SessionView): SessionKey {
  const { id: sessionId, historyId } = view.info.card.session;
  return { sessionId, historyId };
}

async function answerSet(
  client: FlameClient,
  view: SessionView,
  signal?: AbortSignal,
): Promise<AnswerSet | null> {
  const { active } = view.info.current;
  const { requests } = view;
  if (!requests.items.length && !requests.next) return null;
  if (!active) throw new ChangedView("open request without an active root");
  const key = keyOf(view);
  const condition = active.actions.respond.condition?.token;
  const set: AnswerSet = requests.next
    ? await client.requests.openSet({ ...key, rootRunId: active.id }, signal)
    : {
        ...key,
        rootRunId: active.id,
        condition,
        requests: requests.items,
        requiredCount: requests.items.length,
      };
  if (
    set.requiredCount !== set.requests.length ||
    condition !== set.condition ||
    requests.items.some((request, i) => request.id !== set.requests[i]?.id) ||
    set.requests.some(
      (request) =>
        request.rootRunId !== active.id ||
        request.requiredCount !== set.requiredCount ||
        request.historyId !== key.historyId ||
        request.sessionId !== key.sessionId ||
        request.answer.condition?.token !== condition,
    )
  )
    throw new ChangedView("the open request set changed");
  return set;
}

// Ranges in items.list and runs.list have independent cursors. Read only as far
// as the visible entries and their ancestors, preserving Runtime admission order.
async function visibleRuns(
  client: FlameClient,
  key: SessionKey,
  items: Item[],
  hasEarlierItems: boolean,
  current?: SessionView["info"]["current"],
  signal?: AbortSignal,
) {
  const needed = new Set(items.map((item) => item.runId));
  for (const root of [current?.active, current?.latest]) if (root) needed.add(root.id);
  if (!needed.size) return [];
  const root = current?.active ?? current?.latest;
  let detail: RunDetail | undefined;
  if (root) {
    detail = await client.runs.get({ ...key, runId: root.id }, signal);
    if (
      detail.run.status !== root.status ||
      detail.run.stopping !== root.stopping ||
      detail.run.recovering !== root.recovering
    )
      throw new ChangedView("the selected root changed");
  }
  const runs: Run[] = [];
  const seen = new Set<string>();
  // The first visible opening can restore files only when a preceding root exists.
  let precedingRoot = false;
  for await (const run of client.runs.list(
    { ...key, sessionId: asSessionId(key.sessionId), includeChildren: true },
    signal,
  )) {
    if (run.historyId !== key.historyId || run.sessionId !== key.sessionId)
      throw new Error("run belongs to a different history");
    if (!run.parentRunId && current && run.id !== current.active?.id && run.status !== "finished")
      throw new ChangedView("active root changed");
    if (current && runs.length === 0 && root && run.rootRunId !== root.id)
      throw new ChangedView("a new root started");
    if (precedingRoot && run.parentRunId) continue;
    runs.push(run);
    seen.add(run.id);
    needed.delete(run.id);
    if (run.parentRunId && !seen.has(run.parentRunId)) needed.add(run.parentRunId);
    if (!needed.size) {
      if (precedingRoot || !hasEarlierItems) break;
      precedingRoot = true;
    }
  }
  if (needed.size) throw new ChangedView("missing run in session history");
  return runs
    .reverse()
    .map((run) =>
      runtimeRun(
        run.id === current?.active?.id
          ? current.active
          : run.id === current?.latest?.id
            ? current.latest
            : run,
        detail?.run.id === run.id ? detail : undefined,
      ),
    );
}

export async function runtimeHistory(
  client: FlameClient,
  key: SessionKey,
  page: { items: Item[]; next?: string },
  signal?: AbortSignal,
  current?: SessionView["info"]["current"],
  inputs: InputRecord[] = [],
): Promise<AgentHistoryPage> {
  const items: Item[] = [];
  for (const item of page.items) {
    if (item.historyId !== key.historyId || item.sessionId !== key.sessionId)
      throw new Error("item belongs to another history");
    items.push(await resolveBody(client, item, signal));
  }
  items.sort(
    (a, b) =>
      a.ordinal.length - b.ordinal.length ||
      (a.ordinal < b.ordinal ? -1 : a.ordinal === b.ordinal ? 0 : 1),
  );
  const [runs, media] = await Promise.all([
    visibleRuns(client, key, items, !!page.next, current, signal),
    loadMedia(
      client,
      [
        ...items.flatMap((item) => (item.body.type === "message" ? item.body.blocks : [])),
        ...inputs.flatMap((input) => input.blocks),
      ],
      signal,
    ),
  ]);
  return { items, runs, media, beforeItems: page.next };
}

// The SDK preserves the page object only while the subscription keeps
// that section valid. A new baseline or a replacement has a different key.
export type SessionPages = WeakMap<
  SessionView["inputs"],
  {
    client: FlameClient;
    items: SessionView["items"];
    requests: SessionView["requests"];
    current: string;
    inputs: InputRecord[];
    snapshot: AgentSessionMaterialRead["snapshot"];
  }
>;

async function readInputs(client: FlameClient, view: SessionView, signal?: AbortSignal) {
  const key = keyOf(view);
  const pending = [...view.inputs.items];
  if (view.inputs.next) {
    for await (const delivery of client.inputs.list(
      { ...key, disposition: "pending", cursor: view.inputs.next },
      signal,
    ))
      pending.push(delivery);
  }
  // Unapplied inputs never enter items.list. Follow their own cursor,
  // including steers settled while the reader was disconnected.
  for await (const delivery of client.inputs.list({ ...key, disposition: "notApplied" }, signal)) {
    if (delivery.origin === "steer") pending.push(delivery);
  }
  const inputs: InputRecord[] = [];
  for (const delivery of pending) {
    const record = await client.inputs.get({ ...key, userItemId: delivery.userItemId }, signal);
    if (
      record.delivery.userItemId !== delivery.userItemId ||
      record.delivery.rootRunId !== delivery.rootRunId ||
      record.delivery.disposition !== delivery.disposition
    )
      throw new ChangedView("input delivery changed");
    inputs.push(record);
  }

  return inputs;
}

async function materialize(
  client: FlameClient,
  shared: AgentSharedMaterial,
  view: SessionView,
  pages: SessionPages,
  signal?: AbortSignal,
): Promise<AgentSessionMaterialRead> {
  const key = keyOf(view);
  const { current, card } = view.info;
  const cached = pages.get(view.inputs);
  const previous = cached?.client === client ? cached : undefined;
  const signature = canonicalJSON(current);
  if (
    previous?.items === view.items &&
    previous.requests === view.requests &&
    previous.current === signature
  ) {
    return {
      cursor: view.cursor,
      snapshot: previous.snapshot,
      projectAssociatedSharedMaterial: shared.stage(key.sessionId, view),
    };
  }
  const openSet = await answerSet(client, view, signal);
  const items = [...view.items.items];
  for (const request of openSet?.requests ?? []) {
    if (items.some((item) => item.id === request.itemId)) continue;
    const item = await client.items.get({ ...key, itemId: request.itemId }, signal);
    if (item.state !== "open") throw new ChangedView("request already settled");
    items.push(item);
  }
  const inputs = previous?.inputs ?? (await readInputs(client, view, signal));
  const plan =
    current.plan && (await client.plans.get({ ...key, version: current.plan.version }, signal));
  if (
    current.plan &&
    (!plan || plan.id !== current.plan.id || plan.version !== current.plan.version)
  )
    throw new ChangedView("plan changed");
  const history = await runtimeHistory(
    client,
    key,
    { ...view.items, items },
    signal,
    current,
    inputs,
  );
  const snapshot = {
    ...history,
    historyId: key.historyId,
    start: current.start,
    unresolved: current.unresolved,
    openSet,
    inputs,
    ...(plan ? { plan: { version: plan.version, steps: plan.steps } } : {}),
  };
  signal?.throwIfAborted();
  pages.set(view.inputs, {
    client,
    items: view.items,
    requests: view.requests,
    current: signature,
    inputs,
    snapshot,
  });
  return {
    cursor: view.cursor,
    snapshot,
    projectAssociatedSharedMaterial: shared.stage(key.sessionId, view),
  };
}

export async function runtimeSessionMaterial(
  client: FlameClient,
  shared: AgentSharedMaterial,
  view: SessionView,
  signal?: AbortSignal,
  pages: SessionPages = new WeakMap(),
) {
  for (;;) {
    try {
      return await materialize(client, shared, view, pages, signal);
    } catch (error) {
      if (!(error instanceof ChangedView) && !OUTDATED.some((type) => isErrorType(error, type)))
        throw error;
      const refreshed = await client.sessions.snapshot(
        { sessionId: keyOf(view).sessionId },
        signal,
      );
      if (view.cursor === refreshed.cursor) throw error;
      view = refreshed;
    }
  }
}

type RecoveredSteer = Extract<RunCommandRecovery, { operation: "steer" }>;
type RecoveredOpening = Exclude<RunCommandRecovery, { operation: "steer" }>;

export function unresolvedSteer(command: RecoveredSteer): AgentUnresolvedSteer {
  return {
    idempotencyKey: command.idempotencyKey,
    runId: command.params.rootRunId,
    input: pendingInput(command.params.input),
    retry: () => command.retry(),
  };
}

export function unresolvedOpening(
  command: RecoveredOpening,
  receipt: "notRecorded" | "unknown",
  sessionId: string,
  openings: RuntimeRunOpenings,
  assertCurrent: () => void,
): AgentOpeningCommand {
  const sent = openings.sent(command.idempotencyKey)?.input;
  const input = command.operation === "start" ? pendingInput(command.params.input) : [];
  return {
    ...(command.operation === "start"
      ? {
          operation: "start" as const,
          options: command.params.options,
          input: sent ?? input,
        }
      : {
          operation: "respond" as const,
          runId: command.params.rootRunId,
          answers: command.params.answers,
        }),
    idempotencyKey: command.idempotencyKey,
    receipt,
    returnable: sent ?? input.filter(({ kind }) => kind === "text"),
    async retry() {
      assertCurrent();
      const opening: Promise<Started | Responded> = command.retry();
      return openings.follow(
        command.idempotencyKey,
        opening.then((result) => acceptedOpening(sessionId, result)),
      );
    },
  };
}
