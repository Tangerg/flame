import { useCallback, useLayoutEffect, useRef } from "react";
import { isConcealed, readingViewport } from "@flame/ui";
import { useTranscriptReader } from "@/ui/agent/transcript-reader";
import { useOptionalWorkspace } from "./workspace";

export function useShowTranscript() {
  const workspace = useOptionalWorkspace();
  const reader = useTranscriptReader();
  const currentReader = useRef(reader);
  useLayoutEffect(() => {
    currentReader.current = reader;
  }, [reader]);

  // Installed views keep this navigation callback for their captured lifetime.
  return useCallback(
    (sessionId: string) => {
      const current = currentReader.current;
      const viewport = current?.sessionId === sessionId ? readingViewport(current.list) : null;
      if (!viewport?.isConnected || isConcealed(viewport)) {
        workspace?.navigation.selectChat("hide-dock");
      }
    },
    [workspace],
  );
}
