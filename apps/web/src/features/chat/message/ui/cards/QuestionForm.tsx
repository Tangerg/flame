import * as stylex from "@stylexjs/stylex";
import { useEffect, useEffectEvent, useId, useRef, type Ref, type RefCallback } from "react";
import type { Field, Value } from "@flame/runtime-client/wire";
import {
  ChoiceList,
  DecisionBar,
  isImeKey,
  RequestCard,
  ShortcutKeys,
  vocab,
  type ChoiceListHandle,
} from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import { useRequestState, useShownRequest } from "@/features/agent/public/hitl";
import {
  answerExpectation,
  answerFits,
  choiceWords,
  chooseAnswer,
  offeredChoices,
  questionAnswer,
  questionAnswered,
  questionDraft,
  readAnswer,
  takesOwnWords,
  writeAnswer,
  type QuestionDraft,
} from "@/features/agent/public/messagePresentation";
import { useDraftWords, type WordsPlace } from "@/features/chat/message/application/draftWords";
import { useRequestAnswer } from "@/features/chat/message/application/questionRequest";
import { useComposer } from "@/features/composer/public/composer";
import { useT } from "@/lib/i18n/index";
import { retainDraftFocus } from "@/ui/agent/index";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { requestLine, RequestText } from "./RequestControls";
import type { RequestFormProps } from "./requestFormProps";

interface Progress {
  values: QuestionDraft;
  index: number;
  place?: WordsPlace;
  /** The answer was given, and it did not fit. */
  isRefused?: boolean;
}

/** The words of a server never become the next message when the question goes away. */
function isProposed(field: Field): boolean {
  return !!field.proposed?.text;
}

/** Questions of the model or an MCP server, answered one at a time and sent together. */
export function QuestionForm({ request, asker, note, handle }: RequestFormProps<"question">) {
  const { asker: server, fields } = request.options;
  const t = useT();
  const id = useId();
  const composer = useComposer();
  const written = useRef<HTMLElement>(null);
  const { isPending, isSettled, disabled, submit } = useRequestAnswer(request);
  const [progress, setProgress] = useRequestState<Progress>(request, () => ({
    values: questionDraft(fields),
    index: 0,
  }));
  const { values, index } = progress;
  const field = fields[index]!;
  const given = values[index]!;
  const place = isProposed(field) ? "card" : progress.place;
  const { words, clear } = useDraftWords({
    request,
    place,
    given: isPending || disabled ? undefined : given.text,
    onPlace: (next) => setProgress({ ...progress, place: next }),
    onReturn: () => change({ ...given, text: undefined }),
  });
  const read = words?.trim() ? readAnswer(field, given, words) : undefined;
  const isInDraft = words !== undefined && (takesOwnWords(field) || !!read);
  const value = read ?? given;
  const last = index === fields.length - 1;
  const canGoOn = !disabled && questionAnswered(value);
  const unanswered = last
    ? values.filter((other, at) => at !== index && !questionAnswered(other)).length
    : 0;
  const isWrong = !!progress.isRefused && !answerFits(field, value);
  const isMissing = isWrong && !questionAnswered(value);
  const expectation = isMissing ? t("question.required") : answerExpectation(t, field);
  const promptId = `${id}-prompt-${index}`;
  const expectationId = expectation && `${id}-expectation`;
  const unansweredId = `${id}-unanswered`;

  function change(next: Value) {
    setProgress({ ...progress, values: values.with(index, next) });
  }

  function choose(chosen: string[]) {
    if (isInDraft && field.kind !== "multi") clear();
    change(chooseAnswer(field, given, chosen));
  }

  function turnTo(next: number, answer = value, isRefused = false) {
    if (isInDraft) {
      clear();
      const to = fields[next]!;
      if (isProposed(to) || !takesOwnWords(to)) handle.current?.open();
    }
    setProgress({ values: values.with(index, answer), index: next, isRefused });
  }

  function goOn(answer: Value) {
    if (isPending) return;
    if (!answerFits(field, answer)) {
      setProgress({ ...progress, isRefused: true });
      written.current?.focus();
      return;
    }
    if (!last) {
      turnTo(index + 1, answer);
      return;
    }
    const answers = values.with(index, answer);
    const wrong = fields.findIndex((other, at) => !answerFits(other, answers[at]!));
    if (wrong >= 0) {
      turnTo(wrong, answer, true);
      return;
    }
    if (!submit(questionAnswer(answers))) return;
    if (isInDraft) clear();
    setProgress({ ...progress, values: answers });
  }

  const choices = useRef<ChoiceListHandle>(null);
  const shown = useShownRequest();
  const pick = useEffectEvent((number: number) => !isPending && !!choices.current?.pick(number));
  const confirm = useEffectEvent(() => {
    if (canGoOn) goOn(value);
  });
  const take = useEffectEvent(() => {
    if (isPending) return false;
    if (canGoOn) goOn(value);
    return true;
  });
  const writesInDraft = isInDraft && !isSettled;
  useEffect(
    () =>
      shown.register(request.id, {
        confirm,
        pick,
        words: writesInDraft ? { use: "answer", take } : undefined,
      }),
    [shown, request.id, writesInDraft],
  );

  return (
    <RequestCard
      ref={useStepResize<HTMLElement>(String(index))}
      questionId={promptId}
      question={field.prompt}
      description={
        <>
          {requestLine([asker, server?.name, server?.message])}
          {field.description && <div>{field.description}</div>}
          {expectation && (
            <div
              // Only a new element is read out as an alert.
              key={String(isWrong)}
              id={expectationId}
              role={isWrong ? "alert" : undefined}
              {...stylex.props(isWrong && vocab.danger)}
            >
              {expectation}
            </div>
          )}
        </>
      }
      note={note}
      isFoldable
      handle={handle}
      focusAnswer={isInDraft ? composer.focus : undefined}
      pendingLabel={isPending ? t("common.loading") : undefined}
      progress={{
        index,
        count: fields.length,
        onChange: (next) => turnTo(next),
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
            disabled={disabled}
            onMouseDown={retainDraftFocus}
            onClick={() => submit({ decision: "decline" })}
          >
            {t("question.action.decline")}
          </DecisionBar.Action>
          {!field.required && (fields.length > 1 || server) && (
            <DecisionBar.Action
              variant="ghost"
              disabled={disabled}
              onMouseDown={retainDraftFocus}
              onClick={() => goOn({})}
            >
              {t(last ? "question.action.skipSubmit" : "question.action.skip")}
            </DecisionBar.Action>
          )}
          <DecisionBar.Action
            variant="primary"
            disabled={!canGoOn}
            aria-describedby={unanswered > 0 ? unansweredId : undefined}
            onMouseDown={retainDraftFocus}
            onClick={() => goOn(value)}
          >
            {t(last ? "question.action.submit" : "question.action.advance")}
            {isInDraft && <ShortcutKeys compact combo="Enter" />}
          </DecisionBar.Action>
        </>
      }
    >
      {!(isInDraft && field.kind === "text") && (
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
            if (!event.repeat && canGoOn) goOn(value);
          }}
        >
          <QuestionControls
            choices={choices}
            written={(own) => {
              written.current = own;
            }}
            promptId={promptId}
            expectationId={expectationId}
            field={field}
            value={value}
            isWrong={isWrong}
            disabled={disabled}
            onChoose={choose}
            onWrite={isInDraft ? undefined : (text) => change(writeAnswer(field, given, text))}
          />
        </div>
      )}
    </RequestCard>
  );
}

function QuestionControls({
  choices,
  written,
  promptId,
  expectationId,
  field,
  value,
  isWrong,
  disabled,
  onChoose,
  onWrite,
}: {
  choices: Ref<ChoiceListHandle>;
  /** The field that an answer in own words is written in. */
  written: RefCallback<HTMLElement>;
  promptId: string;
  expectationId?: string;
  field: Field;
  value: Value;
  isWrong: boolean;
  disabled: boolean;
  onChoose(chosen: string[]): void;
  /** Without it the words are written elsewhere. */
  onWrite?(text: string): void;
}) {
  const t = useT();
  const words = {
    ref: written,
    label: field.prompt,
    placeholder: t("question.freetext.placeholder"),
    value: value.text ?? "",
  };
  if (field.kind === "text") {
    return (
      <RequestText
        {...words}
        isWord={!!field.format}
        isInvalid={isWrong}
        describedBy={expectationId}
        disabled={disabled}
        onChange={(text) => onWrite?.(text)}
      />
    );
  }
  const options = offeredChoices(field).map((choice) => {
    const { label, recommended } = choiceWords(t, field, choice.label);
    return {
      value: choice.label,
      label,
      description: choice.description,
      note: recommended ? t("question.recommended") : undefined,
    };
  });
  return (
    <ChoiceList
      handle={choices}
      numbered
      aria-labelledby={promptId}
      aria-describedby={expectationId}
      multiple={field.kind === "multi"}
      disabled={disabled}
      options={options}
      own={field.allowCustom && onWrite ? { ...words, onValueChange: onWrite } : undefined}
      value={value.chosen ?? []}
      onValueChange={(next) => {
        onChoose(options.map((option) => option.value).filter((key) => next.includes(key)));
      }}
    />
  );
}
