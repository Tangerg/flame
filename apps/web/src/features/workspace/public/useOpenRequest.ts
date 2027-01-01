import { useMemo } from "react";
import { useTranscriptActions } from "@/ui/agent/transcript-reader";
import { useShowTranscript } from "./useShowTranscript";

/** Shows a request where it is answered, whoever asks. */
export function useOpenRequest() {
  const showTranscript = useShowTranscript();
  const transcript = useTranscriptActions();
  return useMemo(() => {
    if (!transcript) return undefined;
    return ({ sessionId, itemId }: { sessionId: string; itemId: string }) => {
      transcript.setReveal({ kind: "request", sessionId, itemId });
      showTranscript(sessionId);
    };
  }, [transcript, showTranscript]);
}
