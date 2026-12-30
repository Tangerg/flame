import * as stylex from "@stylexjs/stylex";
import {
  useCompleteTranscriptRequired,
  usePublishTranscriptReader,
} from "@/ui/agent/transcript-reader";
import {
  readingColumn,
  type BlockCtx,
  MessageTranscript,
  ReplyWait,
} from "@/features/chat/public/message/rendering";
import type { TranscriptRow } from "@/features/agent/public/conversation";
import { useComposer } from "@/features/composer/public/composer";
import { useCallback, useMemo, useState } from "react";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { color, motion, space } from "@flame/ui/tokens.stylex";
import { handoffFocus, ButtonPrimitive, Link, Spinner, useReadingState } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useHistoryLoading } from "./historyLoading";
import { useReadingPlace } from "./readingPlaces";

const appear = stylex.keyframes({ from: { opacity: 0 } });

const ms = stylex.create({
  start: { paddingBlockStart: space.s4 },
  end: { height: "var(--composer-transcript-gap)" },
  // Its line reaches into the room above the first row.
  history: {
    position: "relative",
    zIndex: 1,
    display: "flex",
    justifyContent: "center",
    alignItems: "center",
    gap: space.s2,
    boxSizing: "border-box",
    blockSize: space.s6,
    paddingBlockStart: space.s6,
  },
  // Most of it is there before the reader could see this.
  loading: {
    display: "flex",
    color: color.muted,
    animationName: appear,
    animationDuration: motion.med,
    animationDelay: "400ms",
    animationFillMode: "backwards",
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
  const [following, follow] = useReadingState();
  const reader = useMemo(
    () => (following ? { sessionId, historyId, ...following } : null),
    [sessionId, historyId, following],
  );
  usePublishTranscriptReader(reader);
  const place = useReadingPlace(sessionId, historyId, root, reader?.list);
  const renderAll = useCompleteTranscriptRequired();
  const { status, load } = useHistoryLoading();
  // Rows that come before the first one must not move it, nor may the line above them.
  const [isContinued, setContinued] = useState(hasEarlier);
  if (hasEarlier && !isContinued) setContinued(true);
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
              isContinued && ms.history,
            )}
          >
            {hasEarlier && status === "loading" && (
              <span {...stylex.props(ms.loading)}>
                <Spinner color="current" size="sm" aria-label={t("common.loading")} />
              </span>
            )}
            {hasEarlier && status === "failed" && (
              <>
                <span role="status">{t("chat.history.earlierFailed")}</span>
                <Link render={<ButtonPrimitive ref={historyControl} onClick={load} />}>
                  {t("common.retry")}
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
      isContinued={isContinued}
      onStartReached={hasEarlier && status === "idle" ? load : undefined}
      onFollowChange={follow}
      ctx={ctx}
      sessionId={sessionId}
      isRunning={running}
    />
  );
}
