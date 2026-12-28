import {
  createContext,
  useCallback,
  useContext,
  useLayoutEffect,
  useMemo,
  useState,
  type Dispatch,
  type PropsWithChildren,
  type SetStateAction,
} from "react";
import type { ReadingListHandle } from "@flame/ui";
import { type TranscriptSource } from "./transcript-source";

export interface TranscriptReader {
  readonly sessionId: string;
  readonly historyId: string;
  readonly list: ReadingListHandle;
  readonly atEnd: boolean | undefined;
}

// A replacement list unbinds the scroller before its reader is published.
// Legend's getScrollableNode dereferences that scroller even during the handoff.
export function transcriptViewport(list: ReadingListHandle | null | undefined): HTMLElement | null {
  return list?.getNativeScrollRef() ? list.getScrollableNode() : null;
}

type TranscriptReveal = { sessionId: string } & (
  | {
      kind: "request";
      itemId: string;
      childRunId: string | null;
    }
  | { kind: "runOutcome" | "runResult"; runId: string }
  | { kind: "childFailure"; runId: string }
  | { kind: "quote"; source: TranscriptSource; text?: string }
);

interface CompleteRequest {
  sessionId: string;
  hasSearchAnchor?: () => boolean;
}

const TranscriptReaderContext = createContext<{
  reader: TranscriptReader | null;
  publish: Dispatch<SetStateAction<TranscriptReader | null>>;
  complete: boolean;
  hasSearchAnchor(): boolean;
  requestComplete(hasSearchAnchor?: () => boolean): () => void;
  reveal: TranscriptReveal | null;
  setReveal: Dispatch<SetStateAction<TranscriptReveal | null>>;
} | null>(null);

export function TranscriptReaderProvider({
  sessionId,
  historyId,
  children,
}: PropsWithChildren<{ sessionId: string; historyId: string | null }>) {
  const [published, publish] = useState<TranscriptReader | null>(null);
  const [reveal, setReveal] = useState<TranscriptReveal | null>(null);
  const [requests, setRequests] = useState<ReadonlyMap<symbol, CompleteRequest>>(() => new Map());
  useLayoutEffect(() => {
    setReveal((current) => (current?.sessionId === sessionId ? current : null));
  }, [sessionId]);
  const reader =
    published?.sessionId === sessionId && published.historyId === historyId ? published : null;
  const requestComplete = useCallback(
    (hasSearchAnchor?: () => boolean) => {
      const request = Symbol();
      setRequests((current) => new Map(current).set(request, { sessionId, hasSearchAnchor }));
      return () =>
        setRequests((current) => {
          const remaining = new Map(current);
          remaining.delete(request);
          return remaining;
        });
    },
    [sessionId],
  );
  const value = useMemo(() => {
    const active = [...requests.values()].filter((item) => item.sessionId === sessionId);
    return {
      reader,
      publish,
      complete: active.length > 0,
      hasSearchAnchor: () => active.some((item) => item.hasSearchAnchor?.()),
      requestComplete,
      reveal: reveal?.sessionId === sessionId ? reveal : null,
      setReveal,
    };
  }, [reader, requests, requestComplete, reveal, sessionId]);
  return <TranscriptReaderContext value={value}>{children}</TranscriptReaderContext>;
}

export function useTranscriptReader(): TranscriptReader | null {
  return useContext(TranscriptReaderContext)?.reader ?? null;
}

export function usePublishTranscriptReader(reader: TranscriptReader | null) {
  const publish = useContext(TranscriptReaderContext)?.publish;
  useLayoutEffect(() => {
    if (!publish) return;
    publish(reader);
    // A retiring transcript must not clear its replacement's reader.
    return () => publish((current) => (current === reader ? null : current));
  }, [reader, publish]);
}

export function useCompleteTranscriptRequired(): boolean {
  return useContext(TranscriptReaderContext)?.complete ?? false;
}

export function useRequestCompleteTranscript() {
  return useContext(TranscriptReaderContext)?.requestComplete;
}

export function useSearchAnchor() {
  return useContext(TranscriptReaderContext)?.hasSearchAnchor;
}

export function useTranscriptReveal() {
  const context = useContext(TranscriptReaderContext);
  return [context?.reveal, context?.setReveal] as const;
}
