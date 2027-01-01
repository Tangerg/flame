import type { MessageKey } from "@/lib/i18n/index";
import type { GoalReason, RunOutcomeType } from "@flame/runtime-client/wire";
import type { GoalStatus } from "@/features/goal/application/goalReadModel";
export const GOAL_STATUS_I18N = {
  active: { label: "goal.summary.active" },
  paused: { label: "goal.summary.paused" },
  blocked: { label: "goal.summary.blocked" },
  completing: { label: "goal.summary.completing" },
} as const satisfies Record<GoalStatus, { label: string }>;

const GOAL_REASON_I18N = {
  stoppedByUser: null,
  pursuitInterrupted: "goal.reason.pursuitInterrupted",
  runStartFailed: "goal.reason.runStartFailed",
  awaitingInput: "goal.reason.awaitingInput",
  terminalOutcomeMissing: "goal.reason.terminalOutcomeMissing",
  blockedByModel: "goal.reason.blockedByModel",
} as const satisfies Record<Exclude<GoalReason["code"], "runNotCompleted">, string | null>;

const GOAL_RUN_OUTCOME_I18N = {
  failed: "goal.reason.runNotCompleted.failed",
  canceled: "goal.reason.runNotCompleted.canceled",
  timedOut: "goal.reason.runNotCompleted.timedOut",
  lost: "goal.reason.runNotCompleted.lost",
} as const satisfies Record<Exclude<RunOutcomeType, "completed">, string>;

/**
 * What a reason adds to the shown status, `null` when the person paused the goal themselves.
 * The wire admits a runNotCompleted reason only with an unsuccessful outcome.
 */
export function goalReasonLabel(reason: GoalReason): MessageKey | null {
  if (reason.code !== "runNotCompleted") return GOAL_REASON_I18N[reason.code];
  const outcome = reason.runOutcome;
  if (outcome === undefined || outcome === "completed") {
    throw new Error("runNotCompleted goal reason without an unsuccessful run outcome");
  }
  return GOAL_RUN_OUTCOME_I18N[outcome];
}

export function goalCreatedAtMillis(createdAt: string): number | null {
  const millis = Date.parse(createdAt);
  return Number.isNaN(millis) ? null : millis;
}
