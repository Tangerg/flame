import type { Citation } from "@flame/runtime-client/wire";
import type { ToolCategory } from "@/foundation/protocolValues.generated";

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
    toolName?: string;
    category?: ToolCategory;
    command: string;
    reason: string;
    itemId?: string;
    args?: Record<string, unknown>;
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
