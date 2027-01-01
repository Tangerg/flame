import type { Choice, Field, Format, Value } from "@flame/runtime-client/wire";
import type { AnswerContent } from "@/features/agent/domain/hitl";
import type { Translate } from "@/lib/i18n/index";

/** One value for each question, in their order. An empty value leaves it unanswered. */
export type QuestionDraft = readonly Value[];

const RECOMMENDED = " (Recommended)";
const YES = "Yes";
const YES_OR_NO: readonly Choice[] = [{ label: YES }, { label: "No" }];

export function offeredChoices({ kind, choices = [] }: Field): readonly Choice[] {
  return kind === "confirm" ? YES_OR_NO : choices;
}

/** The model marks the choice it would take at the end of its label. */
export function choiceWords(
  t: Translate,
  { kind }: Field,
  label: string,
): { label: string; recommended: boolean } {
  if (kind === "confirm") {
    return {
      label: t(label === YES ? "question.choice.yes" : "question.choice.no"),
      recommended: false,
    };
  }
  const recommended = label.endsWith(RECOMMENDED);
  return { label: recommended ? label.slice(0, -RECOMMENDED.length) : label, recommended };
}

export function answerWords(t: Translate, field: Field, { chosen = [], text }: Value): string {
  const choices = chosen.map((label) => choiceWords(t, field, label).label);
  return [...choices, ...(text ? [text] : [])].join(", ");
}

/** The answers to start from. */
export function questionDraft(fields: readonly Field[]): QuestionDraft {
  return fields.map(({ proposed = {} }) => proposed);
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

/**
 * What words written elsewhere answer, when they answer it at all. The number of a choice stands
 * for it.
 */
export function readAnswer(field: Field, value: Value, words: string): Value | undefined {
  const number = field.kind !== "multi" && /^[1-9]$/.test(words.trim()) ? Number(words) : 0;
  const choice = offeredChoices(field)[number - 1];
  if (choice) return chooseAnswer(field, value, [choice.label]);
  return takesOwnWords(field) ? writeAnswer(field, value, words) : undefined;
}

/** Whether the Runtime will take it, as far as a form can tell. */
export function answerFits(field: Field, value: Value): boolean {
  if (!questionAnswered(value)) return !field.required;
  const { format, minimum = -Infinity, maximum = Infinity } = field;
  if (format && !FITS[format](value.text?.trim() ?? "")) return false;
  const size = measured(field, value);
  return size === undefined || (size >= minimum && size <= maximum);
}

/** What the bounds of a question are about: the number, its choices or its characters. */
function measured({ kind, format }: Field, { chosen = [], text = "" }: Value): number | undefined {
  if (kind === "multi") return chosen.length + (text.trim() ? 1 : 0);
  if (kind !== "text") return undefined;
  return isNumeric(format) ? Number(text) : [...text].length;
}

/** What an answer has to be, where not any will do. */
export function answerExpectation(t: Translate, field: Field): string | undefined {
  const { kind, format } = field;
  const range = rangeWords(t, field);
  const parts = [
    format && t(`question.expected.${format}`),
    !range || isNumeric(format)
      ? range
      : t(kind === "multi" ? "question.expected.choices" : "question.expected.characters", {
          range,
        }),
  ];
  return parts.filter(Boolean).join(" · ") || undefined;
}

function rangeWords(t: Translate, { minimum, maximum }: Field): string | undefined {
  if (minimum === undefined) {
    return maximum === undefined ? undefined : t("question.range.atMost", { maximum });
  }
  if (maximum === undefined) return t("question.range.atLeast", { minimum });
  return minimum === maximum ? String(minimum) : t("question.range.between", { minimum, maximum });
}

function isNumeric(format: Format | undefined): boolean {
  return format === "number" || format === "integer";
}

const FITS: Record<Format, (words: string) => boolean> = {
  number: (words) => /^-?(0|[1-9]\d*)(\.\d+)?([eE][+-]?\d+)?$/.test(words),
  integer: (words) => /^-?(0|[1-9]\d*)$/.test(words),
  email: (words) => /^[^\s@]+@[^\s@]+$/.test(words),
  uri: (words) => URL.canParse(words),
  date: isDate,
  dateTime: (words) =>
    /^.{10}T\d\d:\d\d:\d\d(\.\d+)?(Z|[+-]\d\d:\d\d)$/.test(words) &&
    isDate(words.slice(0, 10)) &&
    !Number.isNaN(Date.parse(words)),
};

/** A day its month does not have would become one of the next, so it has to read the same again. */
function isDate(words: string): boolean {
  if (!/^\d{4}-\d\d-\d\d$/.test(words)) return false;
  const day = new Date(`${words}T00:00:00Z`);
  return !Number.isNaN(day.getTime()) && day.toISOString().startsWith(words);
}
