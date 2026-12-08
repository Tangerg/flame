import * as stylex from "@stylexjs/stylex";
import { useCallback, useId, useImperativeHandle, useRef, useState, type Ref } from "react";
import { Button, handoffFocus, isImeKey } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import {
  QuestionCard,
  type PendingQuestionRequest,
} from "@/features/chat/public/message/rendering";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  request: {
    display: "flex",
    minHeight: 0,
    flexShrink: 0,
    flexDirection: "column",
    marginBlockEnd: space.s2,
  },
  expanded: {
    maxHeight: "max(0px, calc(var(--composer-available-height) - var(--composer-floor-padding)))",
  },
  bar: {
    alignSelf: "start",
    flexShrink: 0,
    paddingInline: space.s1,
  },
  openCard: { display: "flex", minHeight: 0, flexDirection: "column", marginBlockStart: space.s2 },
});

export interface ComposerQuestionHandle {
  open(): void;
}

export function ComposerQuestion({
  sessionId,
  request,
  ref,
}: {
  sessionId: string;
  request: PendingQuestionRequest;
  ref?: Ref<ComposerQuestionHandle>;
}) {
  const t = useT();
  const cardId = useId();
  const [opening, setOpening] = useState<{ origin: Element | null } | null>(null);
  const open = opening !== null;
  const toggle = useRef<HTMLButtonElement>(null);
  const openQuestion = useCallback(() => {
    setOpening({ origin: toggle.current?.ownerDocument.activeElement ?? null });
  }, []);
  useImperativeHandle(ref, () => ({ open: openQuestion }), [openQuestion]);
  const retainFocus = useCallback((source: HTMLDivElement | null) => {
    if (!source) return;
    const conversation = source.closest<HTMLElement>('[role="region"]');
    return () => {
      handoffFocus(source, conversation);
    };
  }, []);

  const close = () => {
    toggle.current?.focus({ preventScroll: true });
    setOpening(null);
  };

  return (
    <div
      ref={retainFocus}
      data-slot="composer-question"
      data-open={open ? "" : undefined}
      {...stylex.props(styles.request, open && styles.expanded)}
      onKeyDown={(event) => {
        if (
          !open ||
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        close();
      }}
    >
      <div {...stylex.props(styles.bar)}>
        <Button
          ref={toggle}
          aria-controls={cardId}
          aria-expanded={open}
          onClick={open ? close : openQuestion}
          variant={open ? "ghost" : "tertiary"}
          size="sm"
        >
          {t(open ? "question.action.close" : "question.action.open")}
        </Button>
      </div>
      <div id={cardId} hidden={!open} {...stylex.props(open && styles.openCard)}>
        <QuestionCard
          sessionId={sessionId}
          status={request.block.status}
          resumeRunId={request.resumeRunId}
          itemId={request.itemId}
          questions={request.block.questions}
          answered={request.block.answered}
          answers={request.block.answers}
          opening={opening}
        />
      </div>
    </div>
  );
}
