import type { ContentBlock } from "@/features/agent/public/contentBlock";
import type { TranscriptRow, TurnFacts } from "@/features/agent/public/conversation";
import type { Message, ToolCall } from "@/features/agent/public/sessionView";
import { subagentEntries } from "@/features/chat/public/message/subagents";

type AwaitableBlock = Extract<ContentBlock, { kind: "question" | "approval" }>;

export function taskOverviewEvidence(rows: readonly TranscriptRow[]) {
  const awaiting = new Map<
    string,
    { messageId: string; itemId: string; runId?: string; block: AwaitableBlock }
  >();
  const successfulTools = new Map<string, ToolCall>();
  const children = subagentEntries(rows);

  const addInterrupts = (message: Message, facts: TurnFacts, childRunId?: string) => {
    for (const block of message.blocks) {
      if (block.kind !== "question" && block.kind !== "approval") continue;
      const { itemId } = block;
      if (!itemId || !facts.awaiting.has(itemId)) continue;
      awaiting.set(itemId, { block, itemId, messageId: message.id, runId: childRunId });
    }
  };

  for (const { message, facts } of rows) {
    addInterrupts(message, facts);
    for (const tool of Object.values(facts.toolCalls)) {
      if (tool.status === "ok") successfulTools.set(tool.id, tool);
    }
  }
  for (const { narrative, facts } of children) {
    for (const message of narrative.messages) addInterrupts(message, facts, narrative.run.id);
  }

  return {
    awaiting: [...awaiting.values()],
    successfulTools: [...successfulTools.values()].reverse(),
    running: children.filter(({ narrative }) => narrative.run.status === "running"),
  };
}
