import type { TranscriptSource } from "@/ui/agent/transcript-source";

export interface BlockCtx {
  sessionId: string;
  childRunId?: string;
  /** What a quote of it is about to show. Whatever hides it opens. */
  quoted?: TranscriptSource;
  expandedIds: Set<string>;
  onExpandedChange: (id: string, expanded: boolean) => void;
}

export function quotedTool({ quoted }: BlockCtx): string | undefined {
  return quoted?.kind === "tool" ? quoted.itemId : undefined;
}
