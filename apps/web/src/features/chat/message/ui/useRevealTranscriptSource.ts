import { useEffect } from "react";
import { type ReadingListHandle, useContentVisible } from "@flame/ui";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useT } from "@/lib/i18n/index";
import { useTranscriptActions, useTranscriptReveal } from "@/ui/agent/transcript-reader";
import type { TranscriptSource } from "@/ui/agent/transcript-source";
import {
  revealTranscriptRunResult,
  revealTranscriptSource,
  transcriptRunResultMessageId,
  transcriptSourceRowKey,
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
}): TranscriptSource | undefined {
  const visible = useContentVisible();
  const t = useT();
  const { messages } = useNotifications();
  const reveal = useTranscriptReveal();
  const transcript = useTranscriptActions();
  const quote =
    reveal?.kind === "quote" && reveal.source.childRunId === childRunId ? reveal : undefined;
  const result = reveal?.kind === "runResult" && childRunId === undefined ? reveal : undefined;
  const request = quote ?? result;
  const rowKey = quote
    ? transcriptSourceRowKey(rows, quote.source)
    : result && transcriptRunResultMessageId(rows, result.runId);
  const cursor = history?.cursor;
  const status = history?.status;
  const load = history?.load;

  useEffect(() => {
    if (!visible || !request || !transcript || !list) return;
    if (!rowKey && cursor && status !== "failed") {
      if (status === "idle") load?.();
      return;
    }
    const attempt = new AbortController();
    const settle = (shown: boolean) => {
      if (attempt.signal.aborted) return;
      transcript.setReveal((current) => (current === request ? null : current));
      if (!shown) {
        messages.notify(
          "info",
          t(result ? "agent.runOutcome.sourceUnavailable" : "reference.sourceUnavailable"),
        );
      }
    };
    if (rowKey) {
      const shown = quote
        ? revealTranscriptSource(list, rowKey, quote.source, attempt.signal, quote.text)
        : revealTranscriptRunResult(list, rowKey, attempt.signal);
      void shown.then(settle, () => settle(false));
    } else {
      settle(false);
    }
    return () => attempt.abort();
  }, [
    visible,
    request,
    quote,
    result,
    transcript,
    list,
    rowKey,
    cursor,
    status,
    load,
    messages,
    t,
  ]);

  return quote && rowKey ? quote.source : undefined;
}
