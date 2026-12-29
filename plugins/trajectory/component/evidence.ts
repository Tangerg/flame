import { asSessionId, type SessionRuntime } from "@flame/runtime-client";
import type {
  Trace,
  RunDetail,
  Item,
  ModelCall,
  Page,
} from "@flame/runtime-client/wire";

export type ObservationRow = { trace: Trace } & (
  | ({ kind: "run" } & RunDetail)
  | { kind: "item"; item: Item }
  | { kind: "modelCall"; call: ModelCall }
  | { kind: "toolAttempt"; item: Item }
  | { kind: "trace" }
);

export interface RecordedPage {
  number: number;
  historyId: string;
  page: Page<ObservationRow>;
  previous?: RecordedPage;
}

/**
 * A Trace and its annotations are frozen. Related entities are independent
 * reads and must never replace that evidence or determine page membership.
 */
export async function recordedPage(
  runtime: SessionRuntime,
  sessionId: string,
  signal: AbortSignal,
  previous?: RecordedPage,
): Promise<RecordedPage> {
  const historyId =
    previous?.historyId ??
    (await runtime.sessions.get(asSessionId(sessionId), signal)).card.session
      .historyId;
  const scope = { sessionId, historyId };
  const { items, next } = await runtime.trajectory.list(
    { ...scope, cursor: previous?.page.next, limit: 25 },
    signal,
  );
  const read = new Map<string, Promise<Item>>();
  async function inspect(trace: Trace): Promise<ObservationRow> {
    const { runId, itemId, callId } = trace;
    if (trace.kind === "run" && runId) {
      const detail = await runtime.runs.get({ ...scope, runId }, signal);
      return { trace, kind: "run", ...detail };
    }
    if ((trace.kind === "item" || trace.kind === "toolAttempt") && itemId) {
      const item =
        read.get(itemId) ?? runtime.items.get({ ...scope, itemId }, signal);
      read.set(itemId, item);
      return { trace, kind: trace.kind, item: await item };
    }
    if (trace.kind === "modelCall" && callId) {
      const call = await runtime.modelCalls.get({ ...scope, callId }, signal);
      return { trace, kind: "modelCall", call };
    }
    return { trace, kind: "trace" };
  }
  const rows: ObservationRow[] = [];
  for (let start = 0; start < items.length; start += 4) {
    signal.throwIfAborted();
    rows.push(
      ...(await Promise.all(items.slice(start, start + 4).map(inspect))),
    );
  }
  return {
    number: (previous?.number ?? 0) + 1,
    historyId,
    page: { items: rows, next },
    previous,
  };
}
