import {
  createContext,
  useContext,
  useLayoutEffect,
  useRef,
  useState,
  type Dispatch,
  type PropsWithChildren,
  type SetStateAction,
} from "react";
import type { ReadingState } from "@flame/ui";
import type { TranscriptSource } from "./transcript-source";

export interface TranscriptReader extends ReadingState {
  readonly sessionId: string;
  readonly historyId: string;
}

type TranscriptReveal = { sessionId: string } & (
  | { kind: "request"; itemId: string }
  | { kind: "runOutcome" | "runResult"; runId: string }
  | { kind: "childFailure"; runId: string }
  | { kind: "quote"; source: TranscriptSource; text?: string }
);

interface CompleteRequest {
  sessionId: string;
  hasSearchAnchor?: () => boolean;
}

/** What can be done with the conversation on the page. It never changes, so using it draws nothing. */
interface TranscriptActions {
  /** The transcript the page shows at the moment of the call. */
  reader(): TranscriptReader | null;
  publish: Dispatch<SetStateAction<TranscriptReader | null>>;
  setReveal: Dispatch<SetStateAction<TranscriptReveal | null>>;
  /** Asks for every row until the returned function is called. */
  requestComplete(sessionId: string, hasSearchAnchor?: () => boolean): () => void;
  hasSearchAnchor(): boolean;
}

const ActionsContext = createContext<TranscriptActions | null>(null);
const ReaderContext = createContext<TranscriptReader | null>(null);
const RevealContext = createContext<TranscriptReveal | null>(null);
const CompleteContext = createContext(false);

export function TranscriptReaderProvider({
  sessionId,
  historyId,
  children,
}: PropsWithChildren<{ sessionId: string; historyId: string | null }>) {
  const [published, publish] = useState<TranscriptReader | null>(null);
  const [wanted, setReveal] = useState<TranscriptReveal | null>(null);
  const [asked, setAsked] = useState<ReadonlyMap<symbol, CompleteRequest>>(() => new Map());
  useLayoutEffect(() => {
    setReveal((current) => (current?.sessionId === sessionId ? current : null));
  }, [sessionId]);

  const reader =
    published?.sessionId === sessionId && published.historyId === historyId ? published : null;
  const requests = [...asked.values()].filter((request) => request.sessionId === sessionId);
  const latest = useRef({ reader, requests });
  useLayoutEffect(() => {
    latest.current = { reader, requests };
  });
  const actions: TranscriptActions = {
    reader: () => latest.current.reader,
    publish,
    setReveal,
    requestComplete: (id, hasSearchAnchor) => {
      const request = Symbol();
      setAsked((current) => new Map(current).set(request, { sessionId: id, hasSearchAnchor }));
      return () =>
        setAsked((current) => {
          const remaining = new Map(current);
          remaining.delete(request);
          return remaining;
        });
    },
    hasSearchAnchor: () => latest.current.requests.some((request) => request.hasSearchAnchor?.()),
  };

  return (
    <ActionsContext value={actions}>
      <ReaderContext value={reader}>
        <RevealContext value={wanted?.sessionId === sessionId ? wanted : null}>
          <CompleteContext value={requests.length > 0}>{children}</CompleteContext>
        </RevealContext>
      </ReaderContext>
    </ActionsContext>
  );
}

/** `null` away from a conversation. */
export function useTranscriptActions(): TranscriptActions | null {
  return useContext(ActionsContext);
}

export function useTranscriptReader(): TranscriptReader | null {
  return useContext(ReaderContext);
}

export function usePublishTranscriptReader(reader: TranscriptReader | null) {
  const publish = useTranscriptActions()?.publish;
  useLayoutEffect(() => {
    if (!publish) return;
    publish(reader);
    // A retiring transcript must not clear its replacement's reader.
    return () => publish((current) => (current === reader ? null : current));
  }, [reader, publish]);
}

export function useCompleteTranscriptRequired(): boolean {
  return useContext(CompleteContext);
}

/** The place somebody asked to see, until the transcript has shown it. */
export function useTranscriptReveal(): TranscriptReveal | null {
  return useContext(RevealContext);
}
