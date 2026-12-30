import type { Field, Value } from "@flame/runtime-client/wire";
import type { AnswerContent } from "@/features/agent/domain/hitl";

/** One value for each question, in their order. An empty value leaves it unanswered. */
export type QuestionDraft = readonly Value[];

const RECOMMENDED = " (Recommended)";

/** The model marks the choice it would take at the end of its label. */
export function choiceWords(label: string): { label: string; recommended: boolean } {
  const recommended = label.endsWith(RECOMMENDED);
  return { label: recommended ? label.slice(0, -RECOMMENDED.length) : label, recommended };
}

export function answerWords({ chosen = [], text }: Value): string {
  return [...chosen.map((label) => choiceWords(label).label), ...(text ? [text] : [])].join(", ");
}

export function emptyQuestionDraft(fields: readonly Field[]): QuestionDraft {
  return fields.map(() => ({}));
}

export function questionAnswered({ chosen, text }: Value): boolean {
  return Boolean(chosen?.length || text?.trim());
}

export function questionAnswer(draft: QuestionDraft): AnswerContent {
  const values = draft.map(({ chosen, text = "" }) => ({
    ...(chosen?.length ? { chosen } : {}),
    ...(text.trim() ? { text } : {}),
  }));
  return { decision: "answer", values };
}

/** Choosing takes the place of the own words, unless both can stand together. */
export function chooseAnswer(field: Field, value: Value, chosen: string[]): Value {
  return field.kind === "multi" ? { ...value, chosen } : { chosen };
}

export function writeAnswer(field: Field, value: Value, text: string): Value {
  return field.kind === "multi" ? { ...value, text } : { text };
}

export function takesOwnWords({ kind, allowCustom }: Field): boolean {
  return kind === "text" || !!allowCustom;
}

/** What words written elsewhere answer. The number of a choice stands for it. */
export function readAnswer(field: Field, value: Value, words: string): Value {
  const number = field.kind === "single" && /^[1-9]$/.test(words.trim()) ? Number(words) : 0;
  const choice = field.choices?.[number - 1];
  return choice ? chooseAnswer(field, value, [choice.label]) : writeAnswer(field, value, words);
}
