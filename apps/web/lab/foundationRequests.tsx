import { useId, useLayoutEffect, useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button, Input, RecordBody, RequestCard, type RequestCardHandle } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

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
          <RequestCard.Action
            disabled={last ? answers.some((answer) => !answer.trim()) : !answers[index]?.trim()}
            onClick={() => (last ? finish(copy.answerRecorded) : move(index + 1))}
          >
            {last ? copy.finishAnswers : copy.continue}
          </RequestCard.Action>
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
            <RequestCard.Action
              variant="tertiary"
              disabled={pending}
              onClick={() => finish(copy.requestRefused)}
            >
              {copy.decline}
            </RequestCard.Action>
            <RequestCard.Action isPending={pending} onClick={() => finish(copy.requestShared)}>
              {copy.allowOnce}
            </RequestCard.Action>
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
