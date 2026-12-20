import type { ContentBlock } from "@/features/agent/public/contentBlock";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { subagentEntries } from "@/features/chat/public/message/subagents";
import { tupleKey } from "@/lib/tupleKey";

export type TaskSource = {
  id: string;
  block: Extract<ContentBlock, { kind: "image" | "reference" | "attachment" }>;
  imageNumber?: number;
};

export function taskOverviewEvidence(rows: readonly TranscriptRow[]) {
  const successfulTools = new Map<string, ToolCall>();
  const children = subagentEntries(rows);
  const sources: TaskSource[] = [];
  let imageNumber = 0;

  for (const { message, facts } of rows) {
    if (message.role === "user") {
      message.blocks.forEach((block, index) => {
        if (block.kind !== "reference" && block.kind !== "image" && block.kind !== "attachment")
          return;
        sources.push({
          id: tupleKey(message.id, String(index)),
          block,
          imageNumber: block.kind === "image" ? ++imageNumber : undefined,
        });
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
