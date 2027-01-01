import { useMemo } from "react";
import { useTranscriptActions } from "@/ui/agent/transcript-reader";
import { useOptionalWorkspace } from "./workspace";

/** Shows a request where it is answered, whoever asks. */
export function useOpenRequest() {
  const workspace = useOptionalWorkspace();
  const transcript = useTranscriptActions();
  return useMemo(() => {
    if (!transcript) return undefined;
    return ({ sessionId, itemId }: { sessionId: string; itemId: string }) => {
      transcript.setReveal({ kind: "request", sessionId, itemId });
      workspace?.navigation.selectChat();
    };
  }, [transcript, workspace]);
}
