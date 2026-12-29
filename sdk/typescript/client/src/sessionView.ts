import { equalJSON } from "@frame/sdk/json";
import type { ItemPage, SessionCard, SessionView, ViewChange } from "@flame/runtime-client/wire";
import { compareRuntimeInstants } from "./instant";

export function latestSessionOutcome(card: SessionCard) {
  const { session, activity, lastRootId, lastRootOutcome } = card;
  if (
    activity === "idle" &&
    lastRootId &&
    lastRootOutcome &&
    compareRuntimeInstants(session.lastActivityAt, session.createdAt) > 0
  ) {
    return { runId: lastRootId, outcome: lastRootOutcome, activityAt: session.lastActivityAt };
  }
}

function compareDecimal(left: string, right: string) {
  return left.length - right.length || (left < right ? -1 : left === right ? 0 : 1);
}

function byKey<T>(key: (record: T) => string, ...lists: readonly (readonly T[])[]): Map<string, T> {
  return new Map(lists.flat().map((record) => [key(record), record]));
}

/** The later page wins. What it does not name stays the same object. */
function join(earlier: ItemPage, later: ItemPage): ItemPage {
  const items = byKey((item) => item.id, earlier.items, later.items);
  const runs = byKey((run) => run.id, earlier.runs, later.runs);
  const inputs = byKey((input) => input.delivery.userItemId, earlier.inputs, later.inputs);
  return {
    items: [...items.values()].sort((a, b) => compareDecimal(b.ordinal, a.ordinal)),
    runs: [...runs.values()].sort(
      (a, b) => compareRuntimeInstants(a.createdAt, b.createdAt) || (a.id < b.id ? -1 : 1),
    ),
    // A message that has entered the history is no input any more.
    inputs: [...inputs.values()]
      .filter((input) => !items.has(input.delivery.userItemId))
      .sort((a, b) => compareDecimal(a.delivery.sequence, b.delivery.sequence)),
    ...(earlier.next ? { next: earlier.next } : {}),
  };
}

/** Returns the view that the change leads to. */
export function applySessionChange(view: SessionView, change: ViewChange): SessionView {
  const { info, items = [], runs = [], inputs = [], requests } = change;
  return {
    info,
    items: join(view.items, { items, runs, inputs }),
    requests: equalJSON(view.requests, requests) ? view.requests : requests,
  };
}

/** Returns the view with the page of history before it. */
export function withEarlierHistory(view: SessionView, earlier: ItemPage): SessionView {
  return { ...view, items: join(earlier, view.items) };
}
