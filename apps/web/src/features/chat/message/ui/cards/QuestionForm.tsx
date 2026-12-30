import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import type { Field, Value } from "@flame/runtime-client/wire";
import { ChoiceList, DecisionBar, isImeKey, RequestCard, vocab } from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import {
  choiceWords,
  chooseAnswer,
  emptyQuestionDraft,
  questionAnswer,
  questionAnswered,
  writeAnswer,
  type QuestionDraft,
} from "@/features/agent/public/messagePresentation";
import { useRequestAnswer } from "@/features/chat/message/application/questionRequest";
import { useT } from "@/lib/i18n/index";
import { RequestText, type RequestControlState } from "./RequestControls";
import type { RequestFormProps } from "./requestFormProps";

/** Questions of the model, answered one at a time and sent together. */
export function QuestionForm({ request, asker, note, handle }: RequestFormProps<"question">) {
  const { fields } = request.options;
  const t = useT();
  const id = useId();
  const { pending, submit, ...controls } = useRequestAnswer(request);
  const [draft, setDraft] = useState(() => emptyQuestionDraft(fields));
  const [index, setIndex] = useState(0);

  const field = fields[index]!;
  const value = draft[index]!;
  const last = index === fields.length - 1;
  const isHeld = controls.disabled || controls.readOnly;
  const canGoOn = !isHeld && questionAnswered(value);
  const unanswered = last
    ? draft.filter((other, at) => at !== index && !questionAnswered(other)).length
    : 0;
  const promptId = `${id}-prompt-${index}`;
  const unansweredId = `${id}-unanswered`;

  const goOn = (answers: QuestionDraft) => {
    setDraft(answers);
    if (last) {
      submit(questionAnswer(answers));
    } else {
      setIndex(index + 1);
    }
  };

  return (
    <RequestCard
      questionId={promptId}
      question={field.prompt}
      description={asker}
      note={note}
      isFoldable
      handle={handle}
      pendingLabel={pending ? t("common.loading") : undefined}
      progress={{
        index,
        count: fields.length,
        onChange: setIndex,
        labels: {
          previous: t("question.action.previous"),
          current: t("question.progress", { current: index + 1, total: fields.length }),
          next: t("question.action.next"),
        },
        hint: unanswered > 0 && (
          <span id={unansweredId} {...stylex.props(vocab.muted, typeStep.uiSm)}>
            {t("question.unanswered", { count: unanswered })}
          </span>
        ),
      }}
      answers={
        <>
          <DecisionBar.Action
            variant="ghost"
            disabled={isHeld}
            onClick={() => submit(questionAnswer(emptyQuestionDraft(fields)))}
          >
            {t("question.action.decline")}
          </DecisionBar.Action>
          {fields.length > 1 && (
            <DecisionBar.Action
              variant="ghost"
              disabled={isHeld}
              onClick={() => goOn(draft.with(index, {}))}
            >
              {t(last ? "question.action.skipSubmit" : "question.action.skip")}
            </DecisionBar.Action>
          )}
          <DecisionBar.Action
            variant="primary"
            disabled={!canGoOn}
            aria-describedby={unanswered > 0 ? unansweredId : undefined}
            onClick={() => goOn(draft)}
          >
            {t(last ? "question.action.submit" : "question.action.advance")}
          </DecisionBar.Action>
        </>
      }
    >
      <div
        // Before the choices, which keep a plain Enter from doing anything.
        onKeyDownCapture={(event) => {
          const inText = event.target instanceof HTMLTextAreaElement;
          if (
            event.key !== "Enter" ||
            (inText && !event.metaKey && !event.ctrlKey) ||
            event.altKey ||
            event.shiftKey ||
            isImeKey(event.nativeEvent)
          ) {
            return;
          }
          event.preventDefault();
          if (!event.repeat && canGoOn) goOn(draft);
        }}
      >
        <QuestionControls
          {...controls}
          promptId={promptId}
          field={field}
          value={value}
          onChange={(next) => setDraft(draft.with(index, next))}
        />
      </div>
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
    label: field.prompt,
    placeholder: t("question.freetext.placeholder"),
    value: value.text ?? "",
  };
  const write = (text: string) => onChange(writeAnswer(field, value, text));
  if (field.kind === "text") return <RequestText {...controls} {...words} onChange={write} />;
  const options = (field.choices ?? []).map((choice) => {
    const { label, recommended } = choiceWords(choice.label);
    return {
      value: choice.label,
      label,
      description: choice.description,
      note: recommended ? t("question.recommended") : undefined,
    };
  });
  return (
    <ChoiceList
      numbered
      aria-labelledby={promptId}
      multiple={field.kind === "multi"}
      disabled={controls.disabled}
      pending={controls.readOnly}
      options={options}
      own={field.allowCustom ? { ...words, onValueChange: write } : undefined}
      value={value.chosen ?? []}
      onValueChange={(next) => {
        const chosen = options.map((option) => option.value).filter((key) => next.includes(key));
        onChange(chooseAnswer(field, value, chosen));
      }}
    />
  );
}
