import { useMemo } from "react";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useShowTranscript } from "./useShowTranscript";
import { useOptionalWorkspace } from "./workspace";

export function useOpenRequest() {
  const workspace = useOptionalWorkspace();
  const showTranscript = useShowTranscript();
  const [, setReveal] = useTranscriptReveal();
  return useMemo(() => {
    if (!workspace || !setReveal) return undefined;
    return (
      {
        sessionId,
        itemId,
        childRunId,
      }: { sessionId: string; itemId: string; childRunId: string | null },
      origin?: HTMLElement,
    ) => {
      setReveal({ kind: "request", sessionId, itemId, childRunId });
      if (childRunId) workspace.navigation.openSubagentRun(childRunId, origin);
      else showTranscript(sessionId);
    };
  }, [workspace, setReveal, showTranscript]);
}
