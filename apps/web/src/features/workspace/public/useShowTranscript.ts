import { useCallback } from "react";
import { isConcealed, readingViewport } from "@flame/ui";
import { useTranscriptActions } from "@/ui/agent/transcript-reader";
import { useOptionalWorkspace } from "./workspace";

export function useShowTranscript() {
  const workspace = useOptionalWorkspace();
  const transcript = useTranscriptActions();

  // Installed views keep this navigation callback for their captured lifetime.
  return useCallback(
    (sessionId: string) => {
      const reader = transcript?.reader();
      const viewport = reader?.sessionId === sessionId ? readingViewport(reader.list) : null;
      if (!viewport?.isConnected || isConcealed(viewport)) {
        workspace?.navigation.selectChat("hide-dock");
      }
    },
    [workspace, transcript],
  );
}
