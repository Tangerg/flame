import { useSyncExternalStore } from "react";
import { useAgentDependencies } from "@/features/agent/application/agentContext";
import type { ShownRequest, WordsUse } from "./shownRequest";

/** The request on screen, for what is pressed or written elsewhere. */
export function useShownRequest(): ShownRequest {
  return useAgentDependencies().shownRequest;
}

/** What the words in the draft are for, while a request takes them. */
export function useWordsUse(): WordsUse | undefined {
  const request = useShownRequest();
  return useSyncExternalStore(request.subscribe, request.wordsUse);
}
