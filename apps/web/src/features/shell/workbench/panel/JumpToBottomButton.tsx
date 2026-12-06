import { handoffFocus } from "@flame/ui";
import { type RefObject, useLayoutEffect } from "react";
import { useTranscriptReader } from "@/ui/agent/transcript-reader";
import { AgentJumpToBottom } from "@/ui/agent/index";

export function JumpToBottomButton({ dockRef }: { dockRef: RefObject<HTMLDivElement | null> }) {
  const reader = useTranscriptReader();
  useLayoutEffect(() => {
    const dock = dockRef.current;
    if (reader?.atEnd && dock) handoffFocus(dock, reader.list.getScrollableNode());
  }, [dockRef, reader]);

  return (
    <AgentJumpToBottom
      visible={!!reader && !reader.atEnd}
      onClick={() => {
        if (!reader) return;
        reader.list.getScrollableNode()?.focus({ preventScroll: true });
        void reader.list.scrollToEnd({ animated: false });
      }}
      placement="above-composer"
      dockRef={dockRef}
    />
  );
}
