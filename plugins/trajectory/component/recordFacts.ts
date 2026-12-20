import type { Translate } from "@flame/component-sdk";
import { stringifyJSON } from "@frame/sdk/json";
import type { Tone } from "@flame/ui";
import type { ObservationRow } from "./evidence";

export const runId = (row: ObservationRow) => row.trace.runId ?? "";

export function category(row: ObservationRow) {
  if (row.kind === "item") {
    if (row.item.kind === "tool") return "toolCall";
    if (row.item.body.type === "message") return "message";
    return row.item.kind;
  }
  if (row.kind === "invocation") return "model";
  if (row.kind === "attempt") return "endpoint";
  return row.kind;
}

function approval(row: ObservationRow) {
  if (row.kind !== "item" || row.item.body.type !== "tool") return;
  const decision = row.item.body.decisions.at(-1)?.decision;
  if (decision === "deny") return "deny";
  if (decision === "allow") return "approve";
}

function state(row: ObservationRow) {
  switch (row.kind) {
    case "run":
      return row.run.outcome?.kind ?? row.run.status;
    case "invocation":
      return row.call.state;
    case "attempt":
      switch (row.attempt.state) {
        case "reserved":
          return "reserved";
        case "sent":
          return "sent";
        case "succeeded":
          return "completed";
        case "notSent":
          return "notSent";
        default:
          return row.attempt.state;
      }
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
export function statusTone(row: ObservationRow): Tone {
  if (approval(row) === "deny") return "default";
  switch (state(row)) {
    case "running":
    case "started":
    case "sent":
    case "reserved":
      return "accent";
    case "waiting":
    case "unknown":
    case "notSent":
      return "warning";
    case "failed":
    case "lost":
    case "timedOut":
      return "danger";
    default:
      return "default";
  }
}
export function needsAttention(row: ObservationRow) {
  const tone = statusTone(row);
  return (
    tone === "danger" ||
    tone === "warning" ||
    approval(row) === "deny" ||
    row.trace.effects.some(
      (effect) => effect.state === "failed" || effect.state === "unknown",
    ) ||
    (row.kind === "item" &&
      row.item.body.type === "tool" &&
      Boolean(row.item.body.problem))
  );
}
export function readable(row: ObservationRow, t: Translate) {
  const decision = approval(row);
  const status = state(row);
  const label = decision ? t(`approval.${decision}`) : undefined;
  const denied = decision === "deny";
  return {
    state: denied ? label : status ? t(`state.${status}`) : undefined,
    ordinary:
      !denied && (!status || status === "completed" || status === "finished"),
    approval: label,
    approvalInline:
      label && !denied ? t("approval.inline", { decision: label }) : undefined,
  };
}
export function matches(row: ObservationRow, query: string, t: Translate) {
  if (!query) return true;
  const { state, approval, approvalInline } = readable(row, t);
  return [stringifyJSON(row), state, approval, approvalInline].some((text) =>
    text?.toLocaleLowerCase().includes(query),
  );
}
export function recordKey(row: ObservationRow) {
  return row.trace.id;
}
