import { useEffect } from "react";
import { type ReadingListHandle, useContentVisible } from "@flame/ui";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useT } from "@/lib/i18n/index";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import {
  revealTranscriptRunResult,
  revealTranscriptSource,
  transcriptRunResultMessageId,
  transcriptSourceMessageId,
} from "./revealTranscriptTarget";

interface EarlierHistory {
  cursor: string | null;
  status: "idle" | "loading" | "failed";
  load(): void;
}

export function useRevealTranscriptSource({
  childRunId,
  rows,
  list,
  history,
}: {
  childRunId?: string;
  rows: readonly TranscriptRow[];
  list?: ReadingListHandle;
  history?: EarlierHistory;
}): string | undefined {
  const visible = useContentVisible();
  const t = useT();
  const { messages } = useNotifications();
  const [reveal, setReveal] = useTranscriptReveal();
  const quote =
    reveal?.kind === "quote" && reveal.source.childRunId === childRunId ? reveal : undefined;
  const result = reveal?.kind === "runResult" && childRunId === undefined ? reveal : undefined;
  const request = quote ?? result;
  const messageId = quote
    ? transcriptSourceMessageId(rows, quote.source)
    : result && transcriptRunResultMessageId(rows, result.runId);
  const cursor = history?.cursor;
  const status = history?.status;
  const load = history?.load;

  useEffect(() => {
    if (!visible || !request || !setReveal || !list) return;
    if (!messageId && cursor && status !== "failed") {
      if (status === "idle") load?.();
      return;
    }
    const attempt = new AbortController();
    const settle = (shown: boolean) => {
      if (attempt.signal.aborted) return;
      setReveal((current) => (current === request ? null : current));
      if (!shown)
        messages.notify(
          "info",
          t(result ? "agent.runOutcome.sourceUnavailable" : "reference.sourceUnavailable"),
        );
    };
    if (messageId) {
      const shown = quote
        ? revealTranscriptSource(list, messageId, quote.source, attempt.signal)
        : revealTranscriptRunResult(list, messageId, attempt.signal);
      void shown.then(settle, () => settle(false));
    } else settle(false);
    return () => attempt.abort();
  }, [
    visible,
    request,
    quote,
    result,
    setReveal,
    list,
    messageId,
    cursor,
    status,
    load,
    messages,
    t,
  ]);

  return quote?.source.kind === "tool" && messageId ? quote.source.itemId : undefined;
}
