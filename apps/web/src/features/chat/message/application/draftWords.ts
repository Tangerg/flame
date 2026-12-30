import { useEffect, useLayoutEffect } from "react";
import type { Request } from "@flame/runtime-client/wire";
import { useComposer } from "@/features/composer/public/composer";

/** Where the words of an answer are written. Unknown until the question came up. */
export type WordsPlace = "draft" | "card" | undefined;

interface DraftWords {
  request: Request;
  place: WordsPlace;
  /** Words that were given before, and are open to change again. */
  given?: string;
  onPlace(place: "draft" | "card"): void;
  /** They are in the draft again. */
  onReturn(): void;
}

/**
 * What the draft says, while that is where a request is answered. A draft that was begun before
 * the question came up stays the next message.
 */
export function useDraftWords({ request, place, given, onPlace, onReturn }: DraftWords) {
  const composer = useComposer();
  const isLoading = composer.useDraftLoading();
  const text = composer.usePlainText();
  useLayoutEffect(() => {
    if (!place && !isLoading) onPlace(composer.hasInput() ? "card" : "draft");
  });
  useEffect(() => {
    if (place !== "draft" || !given || composer.hasInput()) return;
    composer.captureDraftRecovery(request.sessionId)([{ kind: "text", text: given }]);
    onReturn();
  });
  return {
    words: place === "card" ? undefined : text,
    clear: () => {
      if (text) composer.captureSubmission(request.sessionId).consume();
    },
  };
}
