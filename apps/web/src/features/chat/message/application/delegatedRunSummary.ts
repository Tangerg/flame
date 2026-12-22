import { type Tone } from "@flame/ui";
import { type DotTone } from "@/lib/tone";
import { type Translate, type MessageKey } from "@/lib/i18n/index";
import { type AgentRunView } from "@/features/agent/public/sessionView";
import { type TurnFacts } from "@/features/agent/public/conversation";
import {
  agentRunDetail,
  agentRunIsFinished,
  agentRunPresentationState,
  type AgentRunPresentationState,
} from "@/features/agent/public/runPresentation";
export interface DelegatedRunSummary {
  label: string;
  // Ordinals distinguish siblings when they share a task label.
  title: string;
  identity: string;
  sibling: string | null;
  statusLabel: string;
  dotTone: DotTone;
  ink: Tone;
  detail: string | null;
  cancelable: boolean;
}

const STATUS_VIEW: Record<
  AgentRunPresentationState,
  { labelKey: MessageKey; dotTone: DotTone; ink: Tone }
> = {
  running: {
    labelKey: "agent.runTree.status.running",
    dotTone: "running",
    ink: "accent",
  },
  waiting: {
    labelKey: "agent.runTree.status.waiting",
    dotTone: "waiting",
    ink: "warning",
  },
  finished: {
    labelKey: "agent.runTree.status.finished",
    dotTone: "ok",
    ink: "default",
  },
  error: {
    labelKey: "agent.runTree.status.error",
    dotTone: "err",
    ink: "danger",
  },
  canceled: {
    labelKey: "agent.runTree.status.canceled",
    dotTone: "idle",
    ink: "default",
  },
  unconfirmed: {
    labelKey: "agent.runOutcome.ended",
    dotTone: "waiting",
    ink: "warning",
  },
};

export function delegatedRunSummary(
  t: Translate,
  run: AgentRunView,
  ordinal: number,
  siblingCount: number,
  taskLabel?: string,
  facts?: TurnFacts,
): DelegatedRunSummary {
  const status = agentRunPresentationState(run);
  const statusView = STATUS_VIEW[status];
  const needsApproval =
    status === "waiting" &&
    facts &&
    [...facts.awaiting.values()].some(
      (request) => request.runId === run.id && request.kind === "approval",
    );
  const identity =
    siblingCount === 1
      ? t("agent.runTree.delegated.one")
      : t("agent.runTree.delegated.many", { index: ordinal, count: siblingCount });
  return {
    label: taskLabel ? (siblingCount === 1 ? taskLabel : `${taskLabel} · ${identity}`) : identity,
    title: taskLabel ?? identity,
    identity,
    sibling: taskLabel && siblingCount > 1 ? identity : null,
    statusLabel: t(needsApproval ? "agent.runTree.status.approval" : statusView.labelKey),
    dotTone: statusView.dotTone,
    ink: statusView.ink,
    detail: agentRunDetail(t, run, facts?.toolCalls ?? {}),
    cancelable: !agentRunIsFinished(run),
  };
}
