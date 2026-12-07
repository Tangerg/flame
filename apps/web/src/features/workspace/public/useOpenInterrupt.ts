import { useMemo } from "react";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useOptionalWorkspace } from "./workspace";

export function useOpenInterrupt() {
  const workspace = useOptionalWorkspace();
  const [, setReveal] = useTranscriptReveal();
  return useMemo(() => {
    if (!workspace || !setReveal) return undefined;
    return (
      { sessionId, itemId, childRunId }: { sessionId: string; itemId: string; childRunId: string | null },
      origin?: HTMLElement,
      rootDock: "preserve-dock" | "hide-dock" = "hide-dock",
    ) => {
      setReveal({ kind: "interrupt", sessionId, itemId, childRunId });
      if (childRunId) workspace.navigation.openSubagentRun(childRunId, origin);
      else if (rootDock === "hide-dock") workspace.navigation.selectChat(rootDock);
    };
  }, [workspace, setReveal]);
}
