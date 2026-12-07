import { useEffect } from "react";
import { type ReadingListHandle, useContentVisible } from "@flame/ui";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useT } from "@/lib/i18n/index";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { revealTranscriptSource, transcriptSourceMessageId } from "./revealTranscriptTarget";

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
  const request = reveal?.kind === "quote" && reveal.source.childRunId === childRunId
    ? reveal
    : undefined;
  const messageId = request && transcriptSourceMessageId(rows, request.source);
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
      if (!shown) messages.notify("info", t("reference.sourceUnavailable"));
    };
    if (messageId)
      void revealTranscriptSource(list, messageId, request.source, attempt.signal).then(
        settle,
        () => settle(false),
      );
    else settle(false);
    return () => attempt.abort();
  }, [visible, request, setReveal, list, messageId, cursor, status, load, messages, t]);

  return request?.source.kind === "tool" && messageId ? request.source.itemId : undefined;
}
