import type { Citation, ToolInvocation } from "@flame/runtime-client/wire";

export type BlockStatus = "running" | "complete" | "incomplete";

interface QuestionOption {
  label: string;
  description: string;
  preview?: string;
}

interface QuestionItemBase {
  prompt: string;
  header: string;
}

interface TextQuestionItem extends QuestionItemBase {
  type: "text";
}

export interface ChoiceQuestionItem extends QuestionItemBase {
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
    status: BlockStatus;
    itemId?: string;
  };
  image: { kind: "image"; mime: string; data: string; itemId?: string };
  reference: { kind: "reference"; label: string; text: string; itemId?: string };
  reasoning: { kind: "reasoning"; itemId: string; text: string; status: BlockStatus };
  tool: { kind: "tool"; itemId: string };
  approval: {
    kind: "approval";
    tool: Pick<ToolInvocation, "name" | "title" | "category" | "arguments">;
    reason: string;
    itemId?: string;
    rememberable?: boolean;
  };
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
