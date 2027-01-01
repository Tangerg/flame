import type { AgentSessionViewEntry } from "../session/sessionAccess";
import { openingMessageId } from "../view/optimisticMessageIdentity";
import { selectCurrentRootRun } from "../view/runTree";

import type { InputTarget } from "./inputSubmission";

/**
 * A sent message belongs to no Run until the Runtime publishes the one it opens. One that
 * waits for a word opens none.
 */
export function selectRunOpening({
  openingCommands,
  view,
}: Pick<AgentSessionViewEntry, "openingCommands" | "view">): boolean {
  return view.messages.some(
    ({ id, role, runId, steer }) =>
      role === "user" &&
      runId === null &&
      !steer &&
      !openingCommands.some(({ idempotencyKey }) => openingMessageId(idempotencyKey) === id),
  );
}

/** What was sent from the Session, a supplement included, and has no answer yet. */
export function selectMessageUnderWay(
  entry: Pick<AgentSessionViewEntry, "openingCommands" | "view">,
): boolean {
  return (
    selectRunOpening(entry) ||
    entry.view.messages.some(({ steer }) => steer?.delivery === "pending")
  );
}

/** Select the operation and its admission token from the same committed view. */
export function selectInputTarget(entry: AgentSessionViewEntry | undefined): InputTarget {
  if (
    !entry?.actions ||
    !entry.view.session ||
    entry.openingCommands.length ||
    selectRunOpening(entry)
  ) {
    return { kind: "blocked" };
  }
  const {
    session: { historyId },
    start,
  } = entry.view;
  const root = selectCurrentRootRun(entry.view);
  const active = root?.status === "finished" ? null : root;
  // The next message opens a Run of its own once this one has ended.
  if (active?.stopping || active?.compaction) return { kind: "blocked" };
  const action = active ? active.actions.steer : start;
  if (!action?.condition) return { kind: "blocked", reason: action?.reason };
  const { condition } = action;
  return active
    ? { kind: "steer", historyId, condition, runId: active.id }
    : { kind: "start", historyId, condition };
}
