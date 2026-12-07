import { type ContentBlock } from "@/features/agent/public/contentBlock";
export interface BlockCtx {
  sessionId: string;
  childRunId?: string;
  quoteToolId?: string;
  expandedIds: Set<string>;
  onExpandedChange: (id: string, expanded: boolean) => void;
  questionInComposer?: Extract<ContentBlock, { kind: "question" }>;
}
