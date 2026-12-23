import type { Translate } from "@flame/component-sdk";
import { stringifyJSON } from "@frame/sdk/json";
import type { Tone } from "@flame/ui";
import type { ObservationRow } from "./evidence";

export const runId = (row: ObservationRow) => row.trace.runId ?? "";

export function category(row: ObservationRow) {
  switch (row.kind) {
    case "item":
      if (row.item.kind === "tool") return "toolCall";
      if (row.item.body.type === "message") return "message";
      return row.item.kind;
    case "invocation":
      return "model";
    case "attempt":
      return "endpoint";
    default:
      return row.kind;
  }
}

const isAttempt = ({ trace }: ObservationRow) =>
  trace.kind === "attempt" || trace.kind === "toolAttempt";

function callId({ trace }: ObservationRow) {
  switch (trace.kind) {
    case "item":
    case "toolAttempt":
      return trace.itemId;
    case "invocation":
    case "attempt":
      return trace.callId;
  }
}

export interface RecordEntry {
  row: ObservationRow;
  attempts: ObservationRow[];
}

export const alone = (row: ObservationRow): RecordEntry => ({
  row,
  attempts: [],
});

/** Attempts are read with their call. One whose call is on another page stands alone. */
export function groupAttempts(rows: readonly ObservationRow[]) {
  const entries = rows.map(alone);
  const calls = new Map(
    entries
      .filter(({ row }) => !isAttempt(row))
      .map((entry) => [callId(entry.row), entry]),
  );
  return entries.filter(({ row }) => {
    const id = callId(row);
    const call = isAttempt(row) && id ? calls.get(id) : undefined;
    call?.attempts.push(row);
    return !call;
  });
}

function approval(row: ObservationRow) {
  if (row.kind !== "item" || row.item.body.type !== "tool") return;
  const last = row.item.body.decisions.at(-1);
  if (last?.decision === "deny") return { key: "deny", at: last.at };
  if (last?.decision === "allow") return { key: "approve", at: last.at };
}

const denied = (row: ObservationRow) => approval(row)?.key === "deny";

function span(row: ObservationRow): [start: string, end?: string] | undefined {
  switch (row.kind) {
    // Nobody saw a lost Run or an unknown call end. The recorded end is when that was found out.
    case "run":
      if (row.run.outcome?.kind === "lost") return;
      return [row.run.createdAt, row.run.finishedAt];
    case "invocation":
      if (row.call.state === "unknown") return;
      return [row.call.startedAt, row.call.endedAt];
    case "attempt":
      if (row.attempt.state === "unknown") return;
      return [row.attempt.startedAt, row.attempt.endedAt];
    case "item": {
      const { body, createdAt, finishedAt } = row.item;
      if (body.type !== "tool" || denied(row)) return;
      return [body.decisions.at(-1)?.at ?? createdAt, finishedAt];
    }
  }
}

/** Milliseconds the work took. A tool's wait for approval is not part of it. */
export function duration(row: ObservationRow) {
  const [start, end] = span(row) ?? [];
  if (!start || !end) return;
  const ms = Date.parse(end) - Date.parse(start);
  return ms >= 0 ? ms : undefined;
}

function recordedState(row: ObservationRow) {
  switch (row.kind) {
    case "run":
      return row.run.outcome?.kind ?? row.run.status;
    case "invocation":
      return row.call.state;
    case "attempt":
      return row.attempt.state === "succeeded"
        ? "completed"
        : row.attempt.state;
    case "toolAttempt":
      return row.trace.summary;
    case "item":
      switch (row.item.state) {
        case "open":
          return "running";
        case "settled":
          return "completed";
        default:
          return row.item.state;
      }
    case "trace":
      return;
  }
}

const ENDED_BADLY = ["failed", "lost", "timedOut"];

function state(row: ObservationRow) {
  const recorded = recordedState(row);
  const unconfirmed = row.trace.effects.some(
    (effect) => effect.state === "failed" || effect.state === "unknown",
  );
  // An effect nobody confirmed outranks an ending that looks settled.
  return unconfirmed && !ENDED_BADLY.includes(recorded ?? "")
    ? "unknown"
    : recorded;
}

export function statusTone(row: ObservationRow): Tone {
  if (denied(row)) return "default";
  const current = state(row);
  if (current && ENDED_BADLY.includes(current)) return "danger";
  switch (current) {
    case "running":
    case "started":
    case "sent":
    case "reserved":
      return "accent";
    case "waiting":
    case "unknown":
    case "notSent":
      return "warning";
    default:
      return "default";
  }
}

export function needsAttention(row: ObservationRow) {
  const tone = statusTone(row);
  return (
    tone === "danger" ||
    tone === "warning" ||
    denied(row) ||
    (row.kind === "item" &&
      row.item.body.type === "tool" &&
      Boolean(row.item.body.problem))
  );
}

export function readable(row: ObservationRow, t: Translate) {
  const decision = approval(row);
  const status = state(row);
  const label = decision && t(`approval.${decision.key}`);
  const refused = denied(row);
  return {
    state: refused ? label : status && t(`state.${status}`),
    ordinary:
      !refused && (!status || status === "completed" || status === "finished"),
    approval: decision && { label, at: decision.at },
  };
}

export function matches(row: ObservationRow, query: string, t: Translate) {
  if (!query) return true;
  const { state, approval } = readable(row, t);
  return [stringifyJSON(row), state, approval?.label].some((text) =>
    text?.toLocaleLowerCase().includes(query),
  );
}

export function recordKey(row: ObservationRow) {
  return row.trace.id;
}
