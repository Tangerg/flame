import type { Citation, Field, Content } from "@flame/runtime-client/wire";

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

interface QuestionOption {
  id: string;
  label: string;
  description: string;
  preview?: string;
}

interface QuestionItemBase {
  field?: Field;
  prompt: string;
  header: string;
}

interface TextQuestionItem extends QuestionItemBase {
  type: "text";
}

export interface ChoiceQuestionItem extends QuestionItemBase {
  planReview?: boolean;
  type: "choice";
  options: QuestionOption[];
  multiple: boolean;
  allowCustom: boolean;
}

export type QuestionItem = TextQuestionItem | ChoiceQuestionItem;

interface ContentBlockMap {
  text: {
    kind: "text";
    text: string;
    citations?: Citation[];
    assistant?: AssistantTextSource;
    status: BlockStatus;
    itemId?: string;
  };
  image: { kind: "image"; mime: string; data: string; label?: string; itemId?: string };
  restricted: { kind: "restricted"; reason: string; itemId: string };
  attachment: DraftFile & { itemId?: string };
  reference: { kind: "reference"; label: string; text: string; itemId?: string };
  reasoning: {
    kind: "reasoning";
    itemId: string;
    text: string;
    status: BlockStatus;
    startedAt: string;
  };
  tool: { kind: "tool"; itemId: string };
  question: {
    kind: "question";
    status: BlockStatus;
    itemId?: string;
    questions: QuestionItem[];
    answered?: boolean;
    answers?: string[][];
  };
  compaction: { kind: "compaction"; summary: string; droppedMessages?: number };
}

export type ContentBlock = ContentBlockMap[keyof ContentBlockMap];
