import type { TranscriptRow } from "@/features/agent/public/conversation";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { isAttached, type AttachedItem } from "@/features/chat/public/message/rendering";
import { subagentEntries } from "@/features/chat/public/message/subagents";
import { tupleKey } from "@/lib/tupleKey";

export function taskOverviewEvidence(rows: readonly TranscriptRow[]) {
  const successfulTools = new Map<string, ToolCall>();
  const children = subagentEntries(rows);
  const sources: AttachedItem[] = [];

  for (const { message, facts } of rows) {
    if (message.role === "user") {
      message.blocks.forEach((block, index) => {
        if (isAttached(block)) sources.push({ id: tupleKey(message.id, String(index)), block });
      });
    }
    for (const tool of Object.values(facts.toolCalls)) {
      if (tool.status === "ok") successfulTools.set(tool.id, tool);
    }
  }
  return {
    sources: sources.reverse(),
    successfulTools: [...successfulTools.values()].reverse(),
    running: children.filter(({ narrative }) => narrative.run.status === "running"),
  };
}
