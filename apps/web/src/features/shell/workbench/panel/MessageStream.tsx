import * as stylex from "@stylexjs/stylex";
import {
  useCompleteTranscriptRequired,
  usePublishTranscriptReader,
  type TranscriptReader,
} from "@/ui/agent/transcript-reader";
import { readingColumn, type BlockCtx } from "@/features/chat/public/message/rendering";
import { type TranscriptRow } from "@/features/agent/public/conversation";
import { useComposer } from "@/features/composer/public/composer";
import { useCallback, useMemo, useState } from "react";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { MessageTranscript, ReplyWait } from "@/features/chat/public/message/rendering";
import { space } from "@flame/ui/tokens.stylex";
import { Button, handoffFocus, ButtonPrimitive, Link } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useHistoryLoading } from "./historyLoading";
import { useReadingPlace } from "./readingPlaces";

const ms = stylex.create({
  start: { paddingBlockStart: space.s4 },
  end: { height: "var(--composer-transcript-gap)" },
  history: {
    display: "flex",
    justifyContent: "center",
    alignItems: "center",
    gap: space.s2,
    paddingBlockEnd: space.s2,
  },
});

interface Props {
  rows: readonly TranscriptRow[];
  ctx: BlockCtx;
  sessionId: string;
  historyId: string;
  hasEarlier: boolean;
}

export function MessageStream({ rows, ctx, sessionId, historyId, hasEarlier }: Props) {
  const t = useT();
  const root = useCurrentRootMaterial();
  const { running } = root;
  const [following, setFollowing] = useState<Pick<TranscriptReader, "list" | "atEnd">>();
  const reader = useMemo(
    () => (following ? { sessionId, historyId, ...following } : null),
    [sessionId, historyId, following],
  );
  usePublishTranscriptReader(reader);
  const place = useReadingPlace(sessionId, historyId, root, reader?.list);
  const renderAll = useCompleteTranscriptRequired();
  const { status, load } = useHistoryLoading();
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
      // Let the gap below the final reply scroll away with the reply.
      footer={<div aria-hidden="true" {...stylex.props(ms.end)} />}
      header={
        <>
          <div
            {...stylex.props(
              readingColumn.box,
              readingColumn.gutter,
              ms.start,
              hasEarlier && ms.history,
            )}
          >
            {hasEarlier && (
              <>
                {status === "failed" && (
                  <span role="status">{t("chat.history.earlierFailed")}</span>
                )}
                <Link
                  render={
                    <ButtonPrimitive
                      ref={historyControl}
                      disabled={status === "loading"}
                      onClick={load}
                    />
                  }
                >
                  {status === "loading" ? t("common.loading") : t("chat.history.loadEarlier")}
                </Link>
              </>
            )}
          </div>
          <ReplyWait
            waiting={running && rows.length === 0}
            styles={[readingColumn.box, readingColumn.gutter, readingColumn.messageTextStart]}
          />
        </>
      }
      initialEndLayoutReady={!draftLoading}
      initialPlace={place}
      // Keep the reader's chosen position when the latest reply grows.
      maintainScrollAtEndThreshold={0}
      onFollowChange={(list, atEnd) =>
        setFollowing((current) =>
          current?.list === list && current.atEnd === atEnd ? current : { list, atEnd },
        )
      }
      ctx={ctx}
      sessionId={sessionId}
      isRunning={running}
    />
  );
}
