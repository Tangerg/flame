import { useMemo } from "react";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useShowTranscript } from "./useShowTranscript";

/** Shows a request where it is answered, whoever asks. */
export function useOpenRequest() {
  const showTranscript = useShowTranscript();
  const [, setReveal] = useTranscriptReveal();
  return useMemo(() => {
    if (!setReveal) return undefined;
    return ({ sessionId, itemId }: { sessionId: string; itemId: string }) => {
      setReveal({ kind: "request", sessionId, itemId });
      showTranscript(sessionId);
    };
  }, [setReveal, showTranscript]);
}
