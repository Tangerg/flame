import { equalJSON } from "@frame/sdk/json";
import type {
  InputRecord,
  Item,
  ItemPage,
  Request,
  SessionKey,
  SessionCard,
  SessionView,
  ViewChange,
} from "@flame/runtime-client/wire";
import { compareRuntimeInstants } from "./instant";

/** Names the first set of records outside the requested history. */
export function historyMismatch(
  key: SessionKey,
  page: Pick<ViewChange, "items" | "runs">,
  requests?: Request[],
) {
  const foreign = (record: SessionKey) =>
    record.sessionId !== key.sessionId || record.historyId !== key.historyId;
  if (page.items?.some(foreign)) return "items";
  if (page.runs?.some(foreign)) return "runs";
  if (requests?.some(foreign)) return "requests";
}

/** Checks a change against the history established by the opening frame. */
export function changeMismatch(key: SessionKey, change: ViewChange): string | undefined {
  const { id, historyId } = change.info.card.session;
  if (id !== key.sessionId || historyId !== key.historyId) return "info.card.session";
  return historyMismatch(key, change, change.requests);
}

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
  if (compare(older.at(-1)!, later[0]!) < 0) return older.concat(later);
  if (compare(later.at(-1)!, older[0]!) < 0) return later.concat(older);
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

// Neighboring pages share Run trees and inputs. Merge in pairs so a long
// read does not rebuild the entire transcript at every cursor.
function history(pages: ItemPage[], start: number, end: number): ItemPage {
  if (end - start === 1) return pages[start]!;
  const middle = Math.floor((start + end) / 2);
  return join(history(pages, middle, end), history(pages, start, middle));
}

/** Add consecutive newest-first pages in cursor order, retaining live revisions on overlap. */
export function withEarlierHistory(view: SessionView, ...earlier: ItemPage[]): SessionView {
  if (!earlier.length) return view;
  return { ...view, items: join(history(earlier, 0, earlier.length), view.items) };
}
