import type { AgentSessionViewEntry } from "../session/sessionAccess";
import { selectCurrentRootRun } from "../view/runTree";

import type { InputTarget } from "./inputSubmission";

// Select the operation and its admission token from the same committed view.
export function selectInputTarget(entry: AgentSessionViewEntry | undefined): InputTarget {
  if (!entry?.actions || entry.openingCommands.length || !entry.view.historyId)
    return { kind: "blocked" };
  const { historyId, start } = entry.view;
  const root = selectCurrentRootRun(entry.view);
  const active = root?.status === "finished" ? null : root;
  const action = active ? active.actions.steer : start;
  if (!action?.allowed || !action.condition) return { kind: "blocked", reason: action?.reason };
  const condition = action.condition.token;
  return active
    ? { kind: "steer", historyId, condition, runId: active.id }
    : { kind: "start", historyId, condition };
}
