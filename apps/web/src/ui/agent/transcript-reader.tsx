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

export interface TranscriptReader {
  readonly sessionId: string;
  readonly list: ReadingListHandle;
  readonly atEnd: boolean;
}

export interface TranscriptInterruptReveal {
  sessionId: string;
  messageId: string;
  itemId: string;
  origin: Element | null;
}

const TranscriptReaderContext = createContext<{
  reader: TranscriptReader | null;
  publish: Dispatch<SetStateAction<TranscriptReader | null>>;
  complete: boolean;
  requestComplete(): () => void;
  interruptReveal: TranscriptInterruptReveal | null;
  setInterruptReveal: Dispatch<SetStateAction<TranscriptInterruptReveal | null>>;
} | null>(null);

export function TranscriptReaderProvider({
  sessionId,
  children,
}: PropsWithChildren<{ sessionId: string }>) {
  const [published, publish] = useState<TranscriptReader | null>(null);
  const [interruptReveal, setInterruptReveal] = useState<TranscriptInterruptReveal | null>(null);
  const [requests, setRequests] = useState<ReadonlyMap<symbol, string>>(() => new Map());
  useLayoutEffect(() => {
    setInterruptReveal((current) => (current?.sessionId === sessionId ? current : null));
  }, [sessionId]);
  const reader = published?.sessionId === sessionId ? published : null;
  const complete = [...requests.values()].includes(sessionId);
  const requestComplete = useCallback(() => {
    const request = Symbol();
    setRequests((current) => new Map(current).set(request, sessionId));
    return () =>
      setRequests((current) => {
        const remaining = new Map(current);
        remaining.delete(request);
        return remaining;
      });
  }, [sessionId]);
  const value = useMemo(
    () => ({
      reader,
      publish,
      complete,
      requestComplete,
      interruptReveal: interruptReveal?.sessionId === sessionId ? interruptReveal : null,
      setInterruptReveal,
    }),
    [reader, complete, requestComplete, interruptReveal, sessionId],
  );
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

export function useTranscriptInterruptReveal() {
  const context = useContext(TranscriptReaderContext);
  return [context?.interruptReveal, context?.setInterruptReveal] as const;
}
