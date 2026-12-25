import type { ContentBlock, DraftPart } from "@/features/agent/public/contentBlock";

export function sentBlocks(input: readonly DraftPart[]): ContentBlock[] {
  return input.map((part) => (part.kind === "text" ? { ...part, status: "complete" } : part));
}
