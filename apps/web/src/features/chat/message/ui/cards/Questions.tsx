import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import type { Field, Resolution, Value } from "@flame/runtime-client/wire";
import { Button, Input, Tooltip, vocab } from "@flame/ui";
import {
  color,
  corner,
  edge,
  leading,
  motion,
  radius,
  space,
  surface,
  type as typeStep,
} from "@flame/ui/tokens.stylex";
import {
  answerWords,
  choiceWords,
  chooseAnswer,
  emptyQuestionDraft,
  questionAnswer,
  questionAnswered,
  writeAnswer,
  type QuestionDraft,
} from "@/features/agent/public/messagePresentation";
import { useRequestAnswer } from "@/features/chat/message/application/questionRequest";
import { Icon, type IconName } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import { RequestAction, RequestCard, type QuestionProps } from "./RequestCard";
import { RequestChoices, RequestText, type RequestControlState } from "./RequestControls";
import { SettledAnswer, SettledRequest } from "./SettledRequest";

const styles = stylex.create({
  settled: { display: "flex", flexDirection: "column", gap: space.s1 },
  asked: {
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
    color: color.muted,
  },
  pager: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1,
    marginInlineEnd: "auto",
    color: color.muted,
  },
  page: { minWidth: space.s10, textAlign: "center", fontVariantNumeric: "tabular-nums" },
  unanswered: { marginInlineEnd: "auto" },
  // Shares ChoiceList's row geometry, so the mark sits on the choice marks and the text on
  // their labels.
  own: {
    display: "flex",
    marginInline: `calc(-1 * ${space.s2})`,
    minHeight: space.s8,
    borderRadius: radius.field,
    alignItems: "center",
    gap: space.s2,
    backgroundColor: { default: null, ":focus-within": surface.hover },
    paddingInline: space.s2,
    paddingBlock: space.s1_5,
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  mark: {
    display: "grid",
    height: "var(--control-mark-size)",
    width: "var(--control-mark-size)",
    flexShrink: 0,
    placeItems: "center",
    borderWidth: edge.control,
    borderStyle: "solid",
  },
  written: {
    borderColor: color.foreground,
    backgroundColor: color.foreground,
    color: surface.canvas,
  },
  unwritten: {
    borderColor: surface.border,
    backgroundColor: surface.default,
    color: color.muted,
  },
  words: { minWidth: 0, flex: 1, paddingBlock: space.s1_5, lineHeight: leading.body },
});

export function Questions({
  body: { fields, resolution },
  request,
  disclosure,
}: QuestionProps<"question">) {
  const t = useT();
  const id = useId();
  const { pending, submit, ...controls } = useRequestAnswer(request);
  const [draft, setDraft] = useState(() => emptyQuestionDraft(fields));
  const [index, setIndex] = useState(0);
  if (resolution) return <SettledQuestions fields={fields} resolution={resolution} />;

  const field = fields[index]!;
  const value = draft[index]!;
  const last = index === fields.length - 1;
  const blocked = controls.disabled || controls.readOnly;
  const unanswered = last
    ? draft.filter((other, at) => at !== index && !questionAnswered(other)).length
    : 0;
  const promptId = `${id}-prompt-${index}`;
  const unansweredId = `${id}-unanswered`;

  const goOn = (answers: QuestionDraft) => {
    setDraft(answers);
    if (last) submit(questionAnswer(answers));
    else setIndex(index + 1);
  };

  return (
    <RequestCard
      promptId={promptId}
      prompt={field.prompt}
      disclosure={disclosure}
      pending={pending}
      aside={
        <>
          {fields.length > 1 && (
            <div {...stylex.props(styles.pager, typeStep.uiSm)}>
              <PageButton
                icon="chevron-left"
                label={t("question.action.previous")}
                disabled={index === 0 || pending}
                onClick={() => setIndex(index - 1)}
              />
              <span {...stylex.props(styles.page)}>
                {t("question.progress", { current: index + 1, total: fields.length })}
              </span>
              <PageButton
                icon="chevron-right"
                label={t("question.action.next")}
                disabled={last || pending}
                onClick={() => setIndex(index + 1)}
              />
            </div>
          )}
          {unanswered > 0 && (
            <span
              id={unansweredId}
              {...stylex.props(styles.unanswered, vocab.muted, typeStep.uiSm)}
            >
              {t("question.unanswered", { count: unanswered })}
            </span>
          )}
        </>
      }
      actions={
        <>
          <RequestAction
            variant="ghost"
            disabled={blocked}
            onClick={() => submit(questionAnswer(emptyQuestionDraft(fields)))}
          >
            {t("question.action.decline")}
          </RequestAction>
          {fields.length > 1 && (
            <RequestAction
              variant="ghost"
              disabled={blocked}
              onClick={() => goOn(draft.with(index, {}))}
            >
              {t(last ? "question.action.skipSubmit" : "question.action.skip")}
            </RequestAction>
          )}
          <RequestAction
            variant="primary"
            disabled={blocked || !questionAnswered(value)}
            aria-describedby={unanswered > 0 ? unansweredId : undefined}
            onClick={() => goOn(draft)}
          >
            {t(last ? "question.action.submit" : "question.action.advance")}
          </RequestAction>
        </>
      }
    >
      <QuestionControls
        {...controls}
        promptId={promptId}
        field={field}
        value={value}
        onChange={(next) => setDraft(draft.with(index, next))}
      />
    </RequestCard>
  );
}

function QuestionControls({
  promptId,
  field,
  value,
  onChange,
  ...controls
}: RequestControlState & {
  promptId: string;
  field: Field;
  value: Value;
  onChange(value: Value): void;
}) {
  const t = useT();
  const words = {
    ...controls,
    label: field.prompt,
    placeholder: t("question.freetext.placeholder"),
    value: value.text ?? "",
    onChange: (text: string) => onChange(writeAnswer(field, value, text)),
  };
  if (field.kind === "text") return <RequestText {...words} />;
  return (
    <>
      <RequestChoices
        {...controls}
        labelledBy={promptId}
        multiple={field.kind === "multi"}
        choices={(field.choices ?? []).map((choice) => ({
          ...choice,
          ...choiceWords(choice.label),
          value: choice.label,
        }))}
        chosen={value.chosen ?? []}
        onChange={(chosen) => onChange(chooseAnswer(field, value, chosen))}
      />
      {field.allowCustom && <OwnWords {...words} />}
    </>
  );
}

function OwnWords({
  label,
  placeholder,
  value,
  disabled,
  readOnly,
  onChange,
}: Parameters<typeof RequestText>[0]) {
  return (
    <div {...stylex.props(styles.own)}>
      <span
        aria-hidden
        {...stylex.props(
          styles.mark,
          corner.pill,
          value.trim() ? styles.written : styles.unwritten,
        )}
      >
        <Icon name="edit" size="xs" />
      </span>
      <Input
        autoComplete="off"
        value={value}
        aria-label={label}
        placeholder={placeholder}
        disabled={disabled}
        readOnly={readOnly}
        aria-disabled={readOnly || undefined}
        onChange={(event) => onChange(event.currentTarget.value)}
        {...stylex.props(styles.words)}
      />
    </div>
  );
}

function PageButton({
  icon,
  label,
  disabled,
  onClick,
}: {
  icon: IconName;
  label: string;
  disabled: boolean;
  onClick(): void;
}) {
  return (
    <Tooltip>
      <Button
        disabled={disabled}
        focusableWhenDisabled
        aria-label={label}
        onClick={onClick}
        variant="ghost"
        isIconOnly
        size="sm"
      >
        <Icon name={icon} />
      </Button>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}

function SettledQuestions({
  fields,
  resolution: { values },
}: {
  fields: readonly Field[];
  resolution: Resolution;
}) {
  const t = useT();
  return (
    <SettledRequest
      icon="question"
      label={
        values
          ? t("question.settled.question", { count: fields.length })
          : t("question.settled.dismissed")
      }
    >
      {fields.map((field, index) => (
        <div key={index} {...stylex.props(styles.settled)}>
          <div {...stylex.props(styles.asked, typeStep.uiSm)}>{field.prompt}</div>
          {values && (
            <SettledAnswer>
              {answerWords(values[index]!) || t("question.settled.noAnswer")}
            </SettledAnswer>
          )}
        </div>
      ))}
    </SettledRequest>
  );
}
