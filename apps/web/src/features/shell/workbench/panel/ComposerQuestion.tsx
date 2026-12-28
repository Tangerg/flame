import * as stylex from "@stylexjs/stylex";
import { useCallback, type Ref } from "react";
import { handoffFocus, type RequestCardHandle } from "@flame/ui";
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

export function ComposerQuestion({
  request,
  ref,
}: {
  request: PendingQuestionRequest;
  ref?: Ref<RequestCardHandle>;
}) {
  const retainFocus = useCallback((source: HTMLDivElement | null) => {
    if (!source) return;
    const conversation = source.closest<HTMLElement>('[role="region"]');
    return () => {
      handoffFocus(source, conversation);
    };
  }, []);

  return (
    <div ref={retainFocus} data-slot="composer-question" {...stylex.props(styles.request)}>
      <QuestionCard body={request.block.body} request={request.request} disclosure={{ ref }} />
    </div>
  );
}
