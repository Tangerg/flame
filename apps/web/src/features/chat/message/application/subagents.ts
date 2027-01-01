import type { Tone } from "@flame/ui";
import type {
  DelegatedRunNarrative,
  TranscriptRow,
  TurnFacts,
} from "@/features/agent/public/conversation";
import { toolIntent, toolMetaItems } from "@/features/agent/public/messagePresentation";
import { describeRunFailure, isAgentRunFailure } from "@/features/agent/public/run";
import {
  agentRunPresentationState,
  type AgentRunPresentationState,
} from "@/features/agent/public/runPresentation";
import type { AgentRunView, Message, ToolCall } from "@/features/agent/public/sessionView";
import type { Translate } from "@/lib/i18n/index";

/** A Run that works on a task another Run handed over. */
export interface Subagent extends DelegatedRunNarrative {
  /** The call that handed the task over. */
  call: ToolCall;
  facts: TurnFacts;
}

/** The subagents of some messages, each followed by its own. */
function handedOver(messages: readonly Message[], facts: TurnFacts): Subagent[] {
  return messages.flatMap(({ blocks }) =>
    blocks.flatMap((block) => {
      const call = block.kind === "tool" ? facts.toolCalls[block.itemId] : undefined;
      if (!call) return [];
      return (facts.delegatedRuns[call.id] ?? []).flatMap((narrative) => [
        { ...narrative, call, facts },
        ...handedOver(narrative.messages, facts),
      ]);
    }),
  );
}

export function subagentsOf(rows: readonly TranscriptRow[]): Subagent[] {
  return rows.flatMap(({ message, facts }) => handedOver([message], facts));
}

export function subagentName(t: Translate, call: ToolCall | undefined): string {
  return (call?.fnKind === "prose" && call.fn.trim()) || t("agent.runTree.delegated.one");
}

/** Return the instructions sent to the delegated run. */
export function subagentTask(call: ToolCall): string | undefined {
  const text = (call.editedArgs ?? call.args).instructions;
  return typeof text === "string" && text.trim() ? text : undefined;
}

/** The task as the message that opens its conversation. */
export function subagentPrompt(run: AgentRunView, call: ToolCall): Message | undefined {
  const text = subagentTask(call);
  if (!text) return undefined;
  return {
    id: call.id,
    role: "user",
    createdAt: run.createdAt,
    runId: run.id,
    blocks: [{ kind: "text", text, status: "complete" }],
  };
}

interface SubagentStanding {
  state: AgentRunPresentationState;
  /** Nothing where it is done and took no time to speak of. */
  label: string | undefined;
  tone: Tone;
}

export function subagentStanding(t: Translate, { run, call, facts }: Subagent): SubagentStanding {
  const state = agentRunPresentationState(run);
  switch (state) {
    case "running":
      return { state, label: t("agent.runTree.status.running"), tone: "default" };
    case "waiting": {
      const approval = [...facts.awaiting.values()].some(
        ({ runId, kind }) => runId === run.id && kind === "approval",
      );
      const label = t(approval ? "tool.state.waiting" : "agent.runTree.status.waiting");
      return { state, label, tone: "warning" };
    }
    case "error":
      return { state, label: t("tool.state.failed"), tone: "danger" };
    case "unconfirmed":
      return { state, label: t("tool.state.unknown"), tone: "warning" };
    case "canceled":
      return { state, label: t("tool.meta.stopped"), tone: "default" };
    case "finished":
      return { state, label: toolMetaItems(t, call)[0]?.label, tone: "default" };
  }
}

function latestStep({ messages, facts }: Subagent): ToolCall | undefined {
  for (const { blocks } of messages.toReversed()) {
    for (const block of blocks.toReversed()) {
      const call = block.kind === "tool" ? facts.toolCalls[block.itemId] : undefined;
      if (call) return call;
    }
  }
}

/** The step it is at, or what kept it from its answer. */
export function subagentNote(
  t: Translate,
  subagent: Subagent,
  workspacePath?: string,
): string | undefined {
  const { run } = subagent;
  if (isAgentRunFailure(run.outcome)) return describeRunFailure(t, run.outcome).headline;
  const step = run.status === "finished" ? undefined : latestStep(subagent);
  if (!step) return undefined;
  const isWaiting = subagent.facts.awaiting.has(step.id);
  const { label, detail } = toolIntent(t, step, workspacePath, isWaiting);
  return detail ? `${label.value} ${detail.value}` : label.value;
}
