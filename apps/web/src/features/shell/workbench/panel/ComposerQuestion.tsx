import * as stylex from "@stylexjs/stylex";
import { useCallback, useImperativeHandle, useRef, useState, type Ref } from "react";
import { handoffFocus, isImeKey } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import {
  QuestionCard,
  type PendingQuestionRequest,
} from "@/features/chat/public/message/rendering";

const styles = stylex.create({
  request: {
    display: "flex",
    minHeight: 0,
    flexShrink: 0,
    flexDirection: "column",
    marginBlockEnd: space.s2,
    // Leave the resting draft and Stop visible when both can fit.
    maxHeight: `min(var(--composer-available-height) - var(--composer-floor-padding), max(15rem, var(--composer-available-height) - var(--composer-resting-height) - ${space.s2}))`,
  },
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
      {...stylex.props(styles.request)}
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
      <QuestionCard
        sessionId={sessionId}
        status={request.block.status}
        resumeRunId={request.resumeRunId}
        itemId={request.itemId}
        questions={request.block.questions}
        answered={request.block.answered}
        answers={request.block.answers}
        disclosure={{ opening, toggle, onToggle: open ? close : openQuestion }}
      />
    </div>
  );
}
