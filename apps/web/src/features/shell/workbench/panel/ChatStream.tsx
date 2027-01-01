import * as stylex from "@stylexjs/stylex";
import {
  coverReadingEnd,
  isConcealed,
  ReadingSurface,
  readingViewport,
  TranscriptLoading,
  useScrollbarRoom,
} from "@flame/ui";
import { useEffect, useEffectEvent, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useActiveTranscript, useEarlierHistoryCursor } from "@/features/agent/public/conversation";
import {
  useActiveSessionId,
  useDraftOpening,
  useMarkRunOutcomeRead,
} from "@/features/agent/public/session";
import { messageRowKey } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";
import { useSessionContent } from "@/features/agent/public/sessionMaterial";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { useActiveGoalMaterial } from "@/features/goal/public/goals";
import {
  useExpandedWorkspaceToolIds,
  useSetWorkspaceToolExpanded,
} from "@/features/workspace/public/navigation";
import { ChatErrorBoundary } from "@/features/shell/workbench/panel/ChatErrorBoundary";
import { ComposerRequest } from "@/features/shell/workbench/panel/ComposerRequest";
import { ComposerSurface } from "@/features/shell/workbench/panel/ComposerSurface";
import { FloatingComposer } from "@/features/shell/workbench/panel/FloatingComposer";
import { MessageStream } from "@/features/shell/workbench/panel/MessageStream";
import { SessionWelcome } from "@/features/shell/workbench/panel/SessionWelcome";
import { TranscriptRail } from "@/features/shell/workbench/panel/TranscriptRail";
import {
  readingColumn,
  revealTranscriptRunOutcome,
  useRevealTranscriptSource,
  useMarkdownPending,
} from "@/features/chat/public/message/rendering";
import {
  useTranscriptActions,
  useTranscriptReader,
  useTranscriptReveal,
} from "@/ui/agent/transcript-reader";
import { useNotifications } from "@/features/notifications/public/notifier";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import { useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";
import { layout, space } from "@flame/ui/tokens.stylex";
import { useContentVisible } from "@/ui/index";
import { useSeen } from "@/ui/atoms/use-seen";
import { AgentJumpToBottom, useAgentNotificationLayer } from "@/ui/agent/index";
import {
  NOTIFICATION_BOTTOM_PROPERTY,
  NOTIFICATION_TOP_PROPERTY,
  notificationInsets,
} from "@/features/shell/workbench/panel/notificationSpace";
import { useHistoryLoading } from "./historyLoading";

const cst = stylex.create({
  frame: {
    "--transcript-jump-gap": space.s2,
    "--composer-transcript-gap": `calc(var(--transcript-jump-gap) + ${layout.controlGap})`,
  },
  opening: { position: "absolute", inset: 0, pointerEvents: "none" },
});

export function ChatStream({ fullWidth }: { fullWidth: boolean }) {
  const t = useT();
  const sessionId = useActiveSessionId();
  const { rows, historyId, hasEarlier, readingId } = useActiveTranscript();

  const expandedToolIds = useExpandedWorkspaceToolIds();
  const setToolExpanded = useSetWorkspaceToolExpanded();

  const beforeItems = useEarlierHistoryCursor();
  const history = useHistoryLoading();
  const root = useCurrentRootMaterial();
  const goal = useActiveGoalMaterial().value?.current;
  const content = useSessionContent(sessionId);
  // A goal starts working without a message.
  const hasTranscript = rows.length > 0 || hasEarlier || root.status === "running";
  const blank = !hasTranscript && !goal;
  const opening = useDraftOpening();
  const welcome = blank && (sessionId ? content === "empty" : !opening);

  const frameRef = useRef<HTMLDivElement>(null);
  const transcriptRef = useRef<HTMLDivElement>(null);
  const composerOverlayRef = useRef<HTMLDivElement>(null);
  const jumpRef = useRef<HTMLDivElement>(null);
  const [composerFooter, setComposerFooter] = useState<HTMLDivElement | null>(null);

  const visible = useContentVisible();
  const notificationLayer = useAgentNotificationLayer();
  const { messages } = useNotifications();
  const reveal = useTranscriptReveal();
  const transcript = useTranscriptActions();
  const reader = useTranscriptReader();
  const scrollbarRoom = useScrollbarRoom(reader?.list);
  // Explicit navigation must not race the first placement.
  const list = reader?.atEnd === undefined ? undefined : reader.list;
  // The virtual list measures shrinking rows a frame later than growing ones.
  // Open finished text together, without holding back tools or live requests.
  const openingText =
    !reader &&
    historyId &&
    readingId &&
    root.outcome?.type === "completed" &&
    rows.length > 0 &&
    rows.every(({ message }) => message.blocks.every((block) => block.kind === "text"));
  const markdownPending = useMarkdownPending();
  const preparingText = openingText && markdownPending;
  const loading = openingText || (blank && sessionId && content === "loading");
  useStartupHold(Boolean(loading) || (hasTranscript && !list));
  const quoted = useRevealTranscriptSource({
    rows,
    list,
    history: { ...history, cursor: beforeItems },
  });
  const ctx = useMemo(
    () => ({
      sessionId,
      expandedIds: expandedToolIds,
      onExpandedChange: setToolExpanded,
      quoted,
    }),
    [sessionId, expandedToolIds, setToolExpanded, quoted],
  );
  const markRunOutcomeRead = useMarkRunOutcomeRead();
  const atEnd = reader?.atEnd === true;
  const wanted = reveal?.kind === "runOutcome" ? reveal : undefined;
  const outcomeRow =
    wanted && rows.findLast((row) => row.terminalRun && row.message.runId === wanted.runId);
  const outcomeRowKey = outcomeRow && messageRowKey(outcomeRow.message);

  const { runId, ordinal } = root;
  const ended = root.status === "finished" && rows.some(({ message }) => message.runId === runId);
  useSeen(frameRef, visible && atEnd && ended && ordinal ? ordinal : undefined, () => {
    if (ordinal) markRunOutcomeRead(sessionId, ordinal);
  });

  useEffect(() => {
    if (!visible || !wanted || !transcript) return;
    const isCurrentOutcome = root.runId === wanted.runId && root.status === "finished";
    if (!outcomeRowKey && !isCurrentOutcome) return;
    if (outcomeRowKey && !list) return;

    const attempt = new AbortController();
    const settle = (shown: boolean) => {
      if (attempt.signal.aborted) return;
      transcript.setReveal((current) => (current === wanted ? null : current));
      if (!shown) messages.notify("info", t("agent.runOutcome.sourceUnavailable"));
      if (shown && isCurrentOutcome && root.ordinal) markRunOutcomeRead(sessionId, root.ordinal);
    };
    if (!outcomeRowKey || !list) {
      const banner = frameRef.current?.querySelector<HTMLElement>(
        `[data-session-run-problem="${CSS.escape(wanted.runId)}"]`,
      );
      if (banner && !isConcealed(banner)) {
        banner.scrollIntoView({ block: "nearest", inline: "nearest" });
        banner.focus({ preventScroll: true });
      }
      settle(banner != null && document.activeElement === banner);
      return;
    }
    void revealTranscriptRunOutcome(list, outcomeRowKey, wanted.runId, attempt.signal).then(
      settle,
      () => settle(false),
    );
    return () => attempt.abort();
  }, [
    visible,
    wanted,
    transcript,
    list,
    outcomeRowKey,
    messages,
    t,
    root,
    sessionId,
    markRunOutcomeRead,
  ]);

  const publishInsets = useEffectEvent(() => {
    if (!visible) return;
    const frame = frameRef.current;
    const overlay = composerOverlayRef.current;
    if (!frame || !overlay) return;
    const jump = reader?.atEnd === false ? jumpRef.current : null;
    const viewport = readingViewport(reader?.list);

    // Read the frame before setting any of its insets.
    const frameRect = frame.getBoundingClientRect();
    const footerHeight = composerFooter?.getBoundingClientRect().height;
    const overlayRect = overlay.getBoundingClientRect();
    const jumpRect = jump?.getBoundingClientRect();
    const viewportBottom = jumpRect && viewport?.getBoundingClientRect().bottom;
    const viewportHeight = document.documentElement.clientHeight;
    // Native hidden reflow can clamp scrolling before cleanup; retain this published frame.
    // Only the composer reads these, and an inherited property set on the pane would
    // restyle every transcript row whenever it changes.
    overlay.style.setProperty("--composer-frame-height", `${frameRect.height}px`);
    if (footerHeight !== undefined)
      overlay.style.setProperty("--composer-footer-height", `${footerHeight}px`);
    if (viewport) {
      const covered =
        jumpRect && viewportBottom !== undefined ? Math.max(0, viewportBottom - jumpRect.top) : 0;
      coverReadingEnd(viewport, covered);
    }
    if (!notificationLayer) return;
    const insets = notificationInsets(
      frameRect.top,
      Math.min(overlayRect.top, jumpRect?.top ?? overlayRect.top),
      viewportHeight,
    );
    notificationLayer.style.setProperty(NOTIFICATION_TOP_PROPERTY, `${insets.top}px`);
    notificationLayer.style.setProperty(NOTIFICATION_BOTTOM_PROPERTY, `${insets.bottom}px`);
  });

  useLayoutEffect(() => {
    publishInsets();
  }, [visible, notificationLayer, composerFooter, reader?.list, reader?.atEnd]);

  // The jump button stays mounted. Crossing the end during a row resize
  // changes the overlap, without starting a second round of observations.
  useLayoutEffect(() => {
    if (!visible) return;
    let frame: number | undefined;
    const observer = new ResizeObserver(() => {
      if (frame !== undefined) return;
      frame = requestAnimationFrame(() => {
        frame = undefined;
        publishInsets();
      });
    });
    for (const ref of [frameRef, transcriptRef, composerOverlayRef, jumpRef])
      if (ref.current) observer.observe(ref.current);
    if (composerFooter) observer.observe(composerFooter, { box: "border-box" });
    return () => {
      observer.disconnect();
      if (frame !== undefined) cancelAnimationFrame(frame);
      notificationLayer?.style.removeProperty(NOTIFICATION_TOP_PROPERTY);
      notificationLayer?.style.removeProperty(NOTIFICATION_BOTTOM_PROPERTY);
    };
  }, [visible, notificationLayer, composerFooter]);

  return (
    <div ref={frameRef} {...stylex.props(sh.paneAnchored, cst.frame)}>
      <ReadingSurface
        ref={transcriptRef}
        reader={list ?? null}
        widthKey={fullWidth}
        isHeld={transcript?.hasSearchAnchor}
        {...stylex.props(sh.paneAnchored)}
      >
        <ChatErrorBoundary resetKey={sessionId} label={`session:${sessionId}`}>
          {hasTranscript && historyId && readingId && !preparingText && (
            <>
              <MessageStream
                key={tupleKey(sessionId, readingId)}
                historyId={historyId}
                rows={rows}
                ctx={ctx}
                sessionId={sessionId}
                hasEarlier={hasEarlier}
              />
              <TranscriptRail />
            </>
          )}
          {loading && (
            <div
              data-surface-pending={openingText ? "" : undefined}
              {...stylex.props(readingColumn.viewport, cst.opening)}
            >
              <TranscriptLoading
                label={t("common.loading")}
                columnClassName={
                  stylex.props(
                    readingColumn.box,
                    readingColumn.gutter,
                    readingColumn.messageTextStart,
                  ).className
                }
              />
            </div>
          )}
        </ChatErrorBoundary>
        <SessionWelcome shown={welcome} />
      </ReadingSurface>
      <FloatingComposer
        overlayRef={composerOverlayRef}
        scrollbarRoom={scrollbarRoom}
        jump={<AgentJumpToBottom reader={reader} placement="above-composer" dockRef={jumpRef} />}
        newSession={welcome}
      >
        {content !== "loading" && (
          <ComposerRequest key={sessionId} sessionId={sessionId} rows={rows} />
        )}
        <ComposerSurface initial={welcome} footerRef={setComposerFooter} />
      </FloatingComposer>
    </div>
  );
}
