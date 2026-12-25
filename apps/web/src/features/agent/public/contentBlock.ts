import type { Content, ItemBody } from "@flame/runtime-client/wire";

export type DraftFile = { kind: "attachment"; content: Content; label: string; data?: string };
export type DraftPart =
  | DraftFile
  | { kind: "text"; text: string }
  | { kind: "reference"; label: string; text: string }
  | { kind: "image"; mime: string; data: string; label?: string };

export interface AssistantTextSource {
  readonly sessionId: string;
  readonly historyId: string;
  readonly runId: string;
  readonly itemId: string;
  readonly block: number;
}

export type BlockStatus = "running" | "complete" | "incomplete";

/** What a person is asked, and how it was resolved. It waits until it is. */
export type QuestionBody = Extract<ItemBody, { type: "question" | "planReview" }>;

interface ContentBlockMap {
  text: {
    kind: "text";
    text: string;
    assistant?: AssistantTextSource;
    status: BlockStatus;
    itemId?: string;
  };
  image: { kind: "image"; mime: string; data: string; label?: string; itemId?: string };
  restricted: { kind: "restricted"; part: "reference" | "tool"; itemId: string };
  attachment: DraftFile & { itemId?: string };
  reference: { kind: "reference"; label: string; text: string; itemId?: string };
  tool: { kind: "tool"; itemId: string };
  question: { kind: "question"; itemId: string; body: QuestionBody };
  compaction: { kind: "compaction"; summary: string };
}

export type ContentBlock = ContentBlockMap[keyof ContentBlockMap];
