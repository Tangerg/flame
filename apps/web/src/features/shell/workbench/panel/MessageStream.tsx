import * as stylex from "@stylexjs/stylex";
import {
  useCompleteTranscriptRequired,
  usePublishTranscriptReader,
  type TranscriptReader,
} from "@/ui/agent/transcript-reader";
import { readingColumn, type BlockCtx } from "@/features/chat/public/message/rendering";
import {
  useLoadEarlierSessionHistory,
  type TranscriptRow,
} from "@/features/agent/public/conversation";
import { useComposer } from "@/features/composer/public/composer";
import { useCallback, useEffect, useRef, useState } from "react";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { MessageTranscript } from "@/features/chat/public/message/rendering";
import { RootRunOutcome } from "@/features/chat/public/message/rendering";
import { space } from "@flame/ui/tokens.stylex";
import { Button, handoffFocus } from "@flame/ui";
import { useT } from "@/lib/i18n/index";

const ms = stylex.create({
  afterBlock: { marginTop: space.s4 },
  history: {
    display: "flex",
    justifyContent: "center",
    alignItems: "center",
    gap: space.s2,
    paddingBlock: space.s2,
  },
});

interface Props {
  rows: readonly TranscriptRow[];
  ctx: BlockCtx;
  sessionId: string;
  hasEarlier: boolean;
}

function useHistoryLoading(sessionId: string, requestedComplete: boolean) {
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

export function MessageStream({ rows, ctx, sessionId, hasEarlier }: Props) {
  const t = useT();
  const currentRoot = useCurrentRootMaterial();
  const running = currentRoot.running;
  const terminalRow = rows[currentRoot.terminalTurnIndex(rows)];
  const [reader, setReader] = useState<TranscriptReader | null>(null);
  usePublishTranscriptReader(reader);
  const renderAll = useCompleteTranscriptRequired();
  const { status, load } = useHistoryLoading(sessionId, renderAll);
  const draftLoading = useComposer().useDraftLoading();
  const historyControl = useCallback((button: HTMLButtonElement | null) => {
    if (!button) return;
    return () => {
      handoffFocus(button, button.closest<HTMLElement>('[role="group"]'));
    };
  }, []);

  return (
    <MessageTranscript
      className="msg-scroll-viewport transcript-edges"
      rows={rows}
      renderAll={renderAll}
      header={
        hasEarlier ? (
          <div {...stylex.props(readingColumn.box, readingColumn.gutter, ms.history)}>
            {status === "failed" && <span role="status">{t("chat.history.earlierFailed")}</span>}
            <Button
              ref={historyControl}
              variant="link"
              disabled={status === "loading"}
              onClick={() => load(renderAll)}
            >
              {status === "loading" ? t("common.loading") : t("chat.history.loadEarlier")}
            </Button>
          </div>
        ) : undefined
      }
      initialEndLayoutReady={!draftLoading || ctx.questionInComposer !== undefined}
      onFollowChange={(list, atEnd) =>
        setReader((current) =>
          current?.list === list && current.atEnd === atEnd ? current : { sessionId, list, atEnd },
        )
      }
      ctx={ctx}
      sessionId={sessionId}
      isRunning={running}
      terminalFooter={
        terminalRow
          ? {
              messageId: terminalRow.message.id,
              content: (
                <div {...stylex.props(ms.afterBlock)}>
                  <RootRunOutcome material={currentRoot} />
                </div>
              ),
            }
          : undefined
      }
    />
  );
}
