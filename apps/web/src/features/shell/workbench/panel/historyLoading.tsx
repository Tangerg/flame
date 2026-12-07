import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type PropsWithChildren,
} from "react";
import {
  useEarlierHistoryCursor,
  useLoadEarlierSessionHistory,
} from "@/features/agent/public/conversation";
import { useCompleteTranscriptRequired } from "@/ui/agent/transcript-reader";

interface HistoryLoading {
  status: "idle" | "loading" | "failed";
  load(): void;
}

const HistoryLoadingContext = createContext<HistoryLoading | null>(null);

export function HistoryLoadingProvider({
  sessionId,
  children,
}: PropsWithChildren<{ sessionId: string }>) {
  const read = useLoadEarlierSessionHistory(sessionId);
  const cursor = useEarlierHistoryCursor();
  const requestedComplete = useCompleteTranscriptRequired();
  const complete = useRef(false);
  const current = useRef<AbortController | null>(null);
  const [attemptState, setAttemptState] = useState<{
    read: typeof read;
    status: "loading" | "failed";
  } | null>(null);
  const status = attemptState?.read === read ? attemptState.status : "idle";
  const load = useCallback(() => {
    if (current.current) return;
    const attempt = new AbortController();
    current.current = attempt;
    setAttemptState({ read, status: "loading" });
    const settle = (next: "idle" | "failed") => {
      if (current.current !== attempt) return;
      current.current = null;
      setAttemptState(next === "failed" ? { read, status: next } : null);
    };
    void read({ signal: attempt.signal, continueReading: () => complete.current }).then(
      () => settle("idle"),
      () => settle("failed"),
    );
  }, [read]);

  useEffect(() => {
    complete.current = requestedComplete;
    if (requestedComplete && cursor && status === "idle") load();
  }, [requestedComplete, cursor, status, load]);
  useLayoutEffect(
    () => () => {
      current.current?.abort();
      current.current = null;
    },
    [read],
  );
  const value = useMemo<HistoryLoading>(() => ({ status, load }), [status, load]);
  return <HistoryLoadingContext value={value}>{children}</HistoryLoadingContext>;
}

export function useHistoryLoading() {
  const history = useContext(HistoryLoadingContext);
  if (!history) throw new Error("History loading requires a Workbench session");
  return history;
}
