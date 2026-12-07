import { useCallback, useEffect, useRef, useState } from "react";
import { useLoadEarlierSessionHistory } from "@/features/agent/public/conversation";

export function useHistoryLoading(sessionId: string, requestedComplete = false) {
  const loadPage = useLoadEarlierSessionHistory(sessionId);
  const current = useRef<AbortController | null>(null);
  const [status, setStatus] = useState<"idle" | "loading" | "failed">("idle");
  const load = useCallback(
    (complete: boolean) => {
      if (current.current) return;
      const attempt = new AbortController();
      current.current = attempt;
      setStatus("loading");
      const read = async () => {
        while (await loadPage(attempt.signal)) {
          if (!complete || attempt.signal.aborted) break;
        }
      };
      const settle = (next: "idle" | "failed") => {
        if (current.current !== attempt) return;
        current.current = null;
        setStatus(attempt.signal.aborted ? "idle" : next);
      };
      void read().then(
        () => settle("idle"),
        () => settle("failed"),
      );
      return attempt;
    },
    [loadPage],
  );

  useEffect(() => {
    if (!requestedComplete) return;
    const attempt = load(true);
    return () => attempt?.abort();
  }, [requestedComplete, load]);
  useEffect(
    () => () => {
      current.current?.abort();
      current.current = null;
    },
    [],
  );
  return { status, load };
}
