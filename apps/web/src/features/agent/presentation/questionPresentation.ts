import type { Answer, Request, Value } from "@flame/runtime-client/wire";
import {
  type BlockStatus,
  type ChoiceQuestionItem,
  type QuestionItem,
} from "@/features/agent/public/contentBlock";
export type QuestionAnswers = string[][];

interface QuestionDraftEntry {
  selected: string[];
  text: string;
}

export type QuestionDraft = QuestionDraftEntry[];

const EMPTY_ENTRY: QuestionDraftEntry = { selected: [], text: "" };

export function createQuestionDraft(questions: readonly QuestionItem[]): QuestionDraft {
  return questions.map(() => ({ selected: [], text: "" }));
}

export function questionDraftComplete(
  questions: readonly QuestionItem[],
  draft: QuestionDraft,
): boolean {
  return (
    questions.length > 0 &&
    questions.every((question, index) => isAnswered(question, draft[index] ?? EMPTY_ENTRY))
  );
}

export function questionAnswerText(answers: QuestionAnswers, index: number): string {
  return (answers[index] ?? []).filter(Boolean).join(", ");
}

export function questionSettled({
  status,
  resumeRunId,
  answered,
}: {
  status: BlockStatus;
  resumeRunId?: string;
  answered?: boolean;
}): boolean {
  if (resumeRunId !== undefined) return false;
  return status !== "running" || Boolean(answered);
}

export function questionAnswer(request: Request, draft: QuestionDraft): Answer | undefined {
  const requestId = request.id;
  if (request.kind === "planReview") {
    const decision = draft[0]?.selected[0];
    const reason = draft[0]?.text.trim();
    if (decision === "approvePlan" || decision === "rejectPlan") return { requestId, decision };
    if (decision === "requestChanges" && reason) return { requestId, decision, reason };
    return;
  }
  if (request.kind !== "question") return;
  const values: Value[] = [];
  for (const [index, field] of request.options.fields.entries()) {
    const { selected, text } = draft[index] ?? EMPTY_ENTRY;
    if (!text.trim() && !selected.length) {
      if (field.required) return;
      continue;
    }
    const fieldId = field.id;
    switch (field.kind) {
      case "integer":
        values.push({ fieldId, integer: Number(text) });
        break;
      case "boolean":
        values.push({ fieldId, boolean: selected[0] === "true" });
        break;
      case "text":
        values.push({ fieldId, text });
        break;
      case "single":
        values.push(
          selected.length ? { fieldId, choiceId: selected[0] } : { fieldId, customText: text },
        );
        break;
      case "multi":
        values.push({ fieldId, choiceIds: selected, ...(text.trim() ? { customText: text } : {}) });
        break;
    }
  }
  return { requestId, decision: "answer", values };
}

export function clearQuestionAnswer(draft: QuestionDraft, index: number): QuestionDraft {
  return replaceQuestionDraftEntry(draft, index, { selected: [], text: "" });
}

export function setQuestionOptions(
  draft: QuestionDraft,
  index: number,
  question: ChoiceQuestionItem,
  selected: readonly string[],
): QuestionDraft {
  const allowed = new Set(question.options.map((option) => option.id));
  const unique = selected.filter(
    (label, selectedIndex) => allowed.has(label) && selected.indexOf(label) === selectedIndex,
  );
  const current = draft[index] ?? EMPTY_ENTRY;
  return replaceQuestionDraftEntry(draft, index, {
    selected: question.multiple ? unique : unique.slice(0, 1),
    text: question.multiple ? current.text : "",
  });
}

export function setQuestionText(
  draft: QuestionDraft,
  index: number,
  question: QuestionItem,
  text: string,
): QuestionDraft {
  if (question.type === "choice" && !question.allowCustom && !question.planReview) return draft;
  const current = draft[index] ?? EMPTY_ENTRY;
  return replaceQuestionDraftEntry(draft, index, {
    selected:
      question.type === "choice" && (question.multiple || question.planReview)
        ? current.selected
        : [],
    text,
  });
}

function replaceQuestionDraftEntry(
  draft: QuestionDraft,
  index: number,
  entry: QuestionDraftEntry,
): QuestionDraft {
  const next = [...draft];
  next[index] = entry;
  return next;
}

function isAnswered(question: QuestionItem, entry: QuestionDraftEntry): boolean {
  const { selected, text } = entry;
  if (question.type === "choice" && question.planReview)
    return selected.length === 1 && (selected[0] !== "requestChanges" || !!text.trim());
  const field = question.field;
  if (!text.trim() && !selected.length) return field?.required === false;
  if (field?.maxBytes !== undefined && new TextEncoder().encode(text).length > field.maxBytes)
    return false;
  if (field?.kind === "integer") {
    const value = Number(text);
    return (
      /^-?[0-9]+$/u.test(text) &&
      Number.isSafeInteger(value) &&
      (field.min === undefined || value >= field.min) &&
      (field.max === undefined || value <= field.max)
    );
  }
  return (
    selected.length > 0 ||
    ((question.type === "text" || question.allowCustom) && text.trim().length > 0)
  );
}
