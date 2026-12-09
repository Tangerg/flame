import { type TranscriptRow } from "@/features/agent/public/conversation";
import { recordedChangedPaths } from "@/features/agent/public/messagePresentation";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { type StandaloneToolResultFor } from "@/features/chat/public/tools/rendering";
import { type ToolResultRendererSpec } from "@/features/chat/public/tools/types";

export interface TurnResults {
  outputs: { tool: ToolCall; renderer: ToolResultRendererSpec }[];
  files: Map<string, ToolCall>;
  activity: ToolCall[];
}

export function resultsByMessage(
  rows: readonly TranscriptRow[],
  standaloneResult: StandaloneToolResultFor,
  workspacePath?: string,
): ReadonlyMap<string, TurnResults> {
  const runs = new Map<
    string,
    {
      messageId: string;
      seen: Set<string>;
      results: TurnResults;
    }
  >();

  for (const { message, facts, runOwner } of rows) {
    if (
      runOwner.kind !== "owned" ||
      runOwner.status !== "finished" ||
      message.role !== "assistant" ||
      !message.blocks.some((block) => block.kind === "text" || block.kind === "tool")
    )
      continue;

    const run = runs.get(runOwner.runId) ?? {
      messageId: message.id,
      seen: new Set<string>(),
      results: { outputs: [], files: new Map(), activity: [] },
    };
    run.messageId = message.id;
    runs.set(runOwner.runId, run);

    for (const tool of Object.values(facts.toolCalls)) {
      if (run.seen.has(tool.id)) continue;
      run.seen.add(tool.id);
      const renderer = standaloneResult(tool)?.renderer;
      if (renderer) run.results.outputs.push({ tool, renderer });
      for (const path of recordedChangedPaths(tool, workspacePath)) run.results.files.set(path, tool);
      if (tool.exitCode !== undefined || tool.status !== "ok") run.results.activity.push(tool);
    }
  }

  const results = new Map<string, TurnResults>();
  for (const { messageId, results: turn } of runs.values()) {
    if (turn.outputs.length || turn.files.size || turn.activity.length)
      results.set(messageId, turn);
  }
  return results;
}
