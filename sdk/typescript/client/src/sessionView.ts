import { equalJSON } from "@frame/sdk/json";
import type {
  InputRecord,
  Item,
  ItemPage,
  SessionCard,
  SessionView,
  ViewChange,
} from "@flame/runtime-client/wire";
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

function compareText(left: string, right: string) {
  return left === right ? 0 : left < right ? -1 : 1;
}

function compareDecimal(left: string, right: string) {
  return left.length - right.length || compareText(left, right);
}

// Both sources are ordered by stable positions. Equal positions are the
// same record, so consume both and keep the later revision.
function mergeRevisions<T>(older: T[], later: T[], compare: (a: T, b: T) => number): T[] {
  if (!later.length) return older;
  if (!older.length) return later;
  const result: T[] = [];
  let i = 0;
  let j = 0;
  while (i < older.length && j < later.length) {
    const a = older[i]!;
    const b = later[j]!;
    const order = compare(a, b);
    result.push(order < 0 ? a : b);
    if (order <= 0) i++;
    if (order >= 0) j++;
  }
  while (i < older.length) result.push(older[i++]!);
  while (j < later.length) result.push(later[j++]!);
  return result;
}

// Once a message enters history its item represents the accepted input.
function unappliedInputs(inputs: InputRecord[], added: Item[]): InputRecord[] {
  if (!inputs.length || !added.length) return inputs;
  const entered = new Set<string>();
  for (const item of added) {
    if (item.kind === "user") entered.add(item.id);
  }
  return entered.size ? inputs.filter((input) => !entered.has(input.delivery.userItemId)) : inputs;
}

function join(earlier: ItemPage, later: ItemPage): ItemPage {
  return {
    items: mergeRevisions(earlier.items, later.items, (a, b) =>
      compareDecimal(b.ordinal, a.ordinal),
    ),
    runs: mergeRevisions(
      earlier.runs,
      later.runs,
      (a, b) => compareRuntimeInstants(a.createdAt, b.createdAt) || compareText(a.id, b.id),
    ),
    inputs: mergeRevisions(unappliedInputs(earlier.inputs, later.items), later.inputs, (a, b) =>
      compareDecimal(a.delivery.sequence, b.delivery.sequence),
    ),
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

/** Returns the view with the preceding newest-first page of history. */
export function withEarlierHistory(view: SessionView, earlier: ItemPage): SessionView {
  return { ...view, items: join(earlier, view.items) };
}
