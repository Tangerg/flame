import { useId, useLayoutEffect, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  Input,
  RecordBody,
  DecisionBar,
  MenuActions,
  RequestCard,
  SplitButton,
  type RequestCardHandle,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function DecisionBarExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [review, setReview] = useState("");
  const [result, setResult] = useState("");
  const [waiting, setWaiting] = useState(variant === views.pending.id);
  const more = useRef<HTMLButtonElement>(null);
  const primary = useRef<HTMLButtonElement>(null);
  function answer(allowed: boolean) {
    observe("allow", allowed);
    setResult(allowed ? copy.requestShared : copy.requestRefused);
  }
  if (result) {
    return (
      <DecisionBar key="result" leading={<span role="status">{result}</span>}>
        <DecisionBar.Action
          autoFocus
          variant="tertiary"
          onClick={() => {
            setResult("");
            setReview("");
            requestAnimationFrame(() => primary.current?.focus());
          }}
        >
          {copy.reset}
        </DecisionBar.Action>
      </DecisionBar>
    );
  }
  if (review) {
    return (
      <DecisionBar key="review" leading={review}>
        <DecisionBar.Action
          variant="outline"
          autoFocus
          onClick={() => {
            setReview("");
            requestAnimationFrame(() => more.current?.focus());
          }}
        >
          {copy.back}
        </DecisionBar.Action>
        <DecisionBar.Action onClick={() => answer(true)}>{copy.continue}</DecisionBar.Action>
      </DecisionBar>
    );
  }
  return (
    <DecisionBar
      leading={
        waiting ? (
          <DecisionBar.Action
            variant="ghost"
            onClick={() => {
              setWaiting(false);
              requestAnimationFrame(() => more.current?.focus());
            }}
          >
            {copy.cancel}
          </DecisionBar.Action>
        ) : (
          copy.requestShare
        )
      }
    >
      <DecisionBar.Action variant="outline" disabled={waiting} onClick={() => answer(false)}>
        {copy.decline}
      </DecisionBar.Action>
      <SplitButton
        ref={primary}
        size="sm"
        onClick={() => answer(true)}
        menuLabel={copy.shareOptions}
        menuRef={more}
        pending={waiting ? "menu" : undefined}
        menu={
          <MenuActions
            items={[
              { id: "day", label: copy.shareToday, onClick: () => setReview(copy.shareToday) },
              { id: "week", label: copy.shareWeek, onClick: () => setReview(copy.shareWeek) },
            ]}
          />
        }
      >
        {copy.allowOnce}
      </SplitButton>
    </DecisionBar>
  );
}

export function RequestCardExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const paged = variant === views.paged.id;
  const pending = variant === views.pending.id;
  const questions = [copy.birdQuestion, copy.countQuestion];
  const [index, setIndex] = useState(0);
  const [answers, setAnswers] = useState(["", ""]);
  const [result, setResult] = useState<string>();
  const id = useId();
  const title = id + "-" + index;
  const reset = useRef<HTMLButtonElement>(null);
  const card = useRef<HTMLElement>(null);
  const disclosure = useRef<RequestCardHandle>(null);
  const returning = useRef(false);
  useLayoutEffect(() => {
    if (result) {
      reset.current?.focus();
    } else if (returning.current) {
      returning.current = false;
      if (paged) {
        disclosure.current?.open();
      } else {
        card.current?.focus();
      }
    }
  }, [result, paged]);

  function move(next: number) {
    setIndex(next);
    observe("question", next + 1);
  }
  function finish(value: string) {
    setResult(value);
    observe("answer", value);
  }
  if (result) {
    return (
      <div {...stylex.props(styles.row)}>
        <span role="status">{result}</span>
        <Button
          size="sm"
          variant="tertiary"
          ref={reset}
          onClick={() => {
            returning.current = true;
            setResult(undefined);
            setAnswers(["", ""]);
            setIndex(0);
            observe("reset");
          }}
        >
          {copy.reset}
        </Button>
      </div>
    );
  }
  if (paged) {
    const last = index === questions.length - 1;
    return (
      <RequestCard
        questionId={title}
        question={questions[index]!}
        disclosure={{ ref: disclosure }}
        progress={{
          index,
          count: questions.length,
          labels: {
            current: index + 1 + " / " + questions.length,
            previous: copy.previousQuestion,
            next: copy.nextQuestion,
          },
          onChange: move,
        }}
        answers={
          <DecisionBar.Action
            disabled={last ? answers.some((answer) => !answer.trim()) : !answers[index]?.trim()}
            onClick={() => (last ? finish(copy.answerRecorded) : move(index + 1))}
          >
            {last ? copy.finishAnswers : copy.continue}
          </DecisionBar.Action>
        }
      >
        <Input
          aria-labelledby={title}
          placeholder={copy.fieldAnswer}
          value={answers[index]}
          onChange={(event) => setAnswers(answers.with(index, event.currentTarget.value))}
        />
      </RequestCard>
    );
  }
  return (
    <div {...stylex.props(styles.stack, styles.request)}>
      <RequestCard
        ref={card}
        question={copy.requestShare}
        note={pending ? copy.notesPending : undefined}
        answers={
          <>
            <DecisionBar.Action
              variant="tertiary"
              disabled={pending}
              onClick={() => finish(copy.requestRefused)}
            >
              {copy.decline}
            </DecisionBar.Action>
            <DecisionBar.Action isPending={pending} onClick={() => finish(copy.requestShared)}>
              {copy.allowOnce}
            </DecisionBar.Action>
          </>
        }
      >
        <RecordBody>
          {variant === views.scrolling.id ? copy.readerJournal : copy.readerBody}
        </RecordBody>
      </RequestCard>
    </div>
  );
}
