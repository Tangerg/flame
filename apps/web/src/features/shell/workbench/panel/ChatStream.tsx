import { clsx } from "clsx";
import * as stylex from "@stylexjs/stylex";
import { isConcealed, readingViewport, TranscriptLoading, type RequestCardHandle } from "@flame/ui";
import { useEffect, useEffectEvent, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useActiveTranscript, useEarlierHistoryCursor } from "@/features/agent/public/conversation";
import { useActiveSessionId, useMarkRunOutcomeRead } from "@/features/agent/public/session";
import { messageRowKey } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";
import { useSessionContent } from "@/features/agent/public/sessionMaterial";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { useActiveGoalMaterial } from "@/features/goal/public/goals";
import { usePendingRequestJump } from "@/features/workspace/public/useOpenRequest";
import { Slot } from "@/extensions/host/Slot";
import {
  useExpandedWorkspaceToolIds,
  useSetWorkspaceToolExpanded,
  useWorkspaceInspection,
  useWorkspaceSubagentRunId,
} from "@/features/workspace/public/navigation";
import { ChatErrorBoundary } from "@/features/shell/workbench/panel/ChatErrorBoundary";
import { ComposerQuestion } from "@/features/shell/workbench/panel/ComposerQuestion";
import { ComposerSurface } from "@/features/shell/workbench/panel/ComposerSurface";
import { FloatingComposer } from "@/features/shell/workbench/panel/FloatingComposer";
import { MessageStream } from "@/features/shell/workbench/panel/MessageStream";
import { SessionWelcome } from "@/features/shell/workbench/panel/SessionWelcome";
import {
  TranscriptReadingSurface,
  pendingQuestionRequest,
  readingColumn,
  revealTranscriptInterrupt,
  revealTranscriptRunOutcome,
  transcriptInterruptMessageId,
  useRevealTranscriptSource,
  useMarkdownPending,
} from "@/features/chat/public/message/rendering";
import {
  useSearchAnchor,
  useTranscriptReveal,
  useTranscriptReader,
} from "@/ui/agent/transcript-reader";
import { useNotifications } from "@/features/notifications/public/notifier";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import { useT } from "@/lib/i18n/index";
import { useMotionScale } from "@/lib/appearance";
import { layout, space } from "@flame/ui/tokens.stylex";
import { useContentVisible } from "@/ui/index";
import { useSeen } from "@/ui/atoms/use-seen";
import { AgentJumpToBottom, retainDraftFocus, useAgentNotificationLayer } from "@/ui/agent/index";
import {
  NOTIFICATION_BOTTOM_PROPERTY,
  NOTIFICATION_TOP_PROPERTY,
  notificationInsets,
} from "@/features/shell/workbench/panel/notificationSpace";
import { useHistoryLoading } from "./historyLoading";

const cst = stylex.create({
  queryable: {
    containerType: "inline-size",
    "--transcript-jump-gap": space.s2,
    "--composer-transcript-gap": `calc(var(--transcript-jump-gap) + ${layout.controlGap})`,
  },
  layoutFrame: { containerType: "size" },
  transcriptFrame: { containerType: "size" },
  opening: { position: "absolute", inset: 0, pointerEvents: "none" },
  transcriptRail: {
    position: "absolute",
    insetInlineStart: space.s2,
    insetBlock: space.s6,
    display: { default: "none", "@container (min-width: 928px)": "flex" },
    flexDirection: "column",
    justifyContent: "center",
    alignItems: "center",
    pointerEvents: "none",
    width: space.s10,
  },
});

export function ChatStream({ fullWidth }: { fullWidth: boolean }) {
  const t = useT();
  const sessionId = useActiveSessionId();
  const { rows, historyId, hasEarlier, readingId } = useActiveTranscript();

  const expandedToolIds = useExpandedWorkspaceToolIds();
  const setToolExpanded = useSetWorkspaceToolExpanded();

  const pendingQuestion = useMemo(() => pendingQuestionRequest(rows), [rows]);
  const motionScale = useMotionScale();

  const beforeItems = useEarlierHistoryCursor();
  const history = useHistoryLoading();
  const root = useCurrentRootMaterial();
  const goal = useActiveGoalMaterial().value?.current;
  const content = useSessionContent(sessionId);
  // A goal starts working without a message.
  const hasTranscript = rows.length > 0 || hasEarlier || root.status === "running";
  const blank = !hasTranscript && !goal;
  const welcome = blank && (!sessionId || content === "empty");

  const paneRef = useRef<HTMLDivElement>(null);
  const layoutRef = useRef<HTMLDivElement>(null);
  const transcriptRef = useRef<HTMLDivElement>(null);
  const composerOverlayRef = useRef<HTMLDivElement>(null);
  const jumpRef = useRef<HTMLDivElement>(null);
  const [composerFooter, setComposerFooter] = useState<HTMLDivElement | null>(null);
  const composerQuestion = useRef<RequestCardHandle>(null);

  const visible = useContentVisible();
  const notificationLayer = useAgentNotificationLayer();
  const { messages } = useNotifications();
  const [reveal, setReveal] = useTranscriptReveal();
  const reader = useTranscriptReader();
  const hasSearchAnchor = useSearchAnchor();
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
  const quoteToolId = useRevealTranscriptSource({
    rows,
    list,
    history: { ...history, cursor: beforeItems },
  });
  const ctx = useMemo(
    () => ({
      sessionId,
      expandedIds: expandedToolIds,
      onExpandedChange: setToolExpanded,
      questionInComposer: pendingQuestion?.block,
      quoteToolId,
    }),
    [sessionId, expandedToolIds, setToolExpanded, pendingQuestion, quoteToolId],
  );
  const markRunOutcomeRead = useMarkRunOutcomeRead();
  const atEnd = reader?.atEnd === true;
  const pendingJump = usePendingRequestJump();
  const inspection = useWorkspaceInspection();
  const selectedChild = useWorkspaceSubagentRunId();
  const inspectingRequest =
    inspection?.viewId === "subagents" &&
    !!selectedChild &&
    selectedChild === pendingJump?.childRunId;
  const inlineRequest = !!pendingJump?.childRunId && !inspectingRequest;
  const composerQuestionId = pendingQuestion?.block.itemId;
  const requestMessageId =
    reveal?.kind === "request" && reveal.childRunId === null
      ? transcriptInterruptMessageId(rows, reveal.itemId)
      : undefined;
  const outcomeRow =
    reveal?.kind === "runOutcome"
      ? rows.findLast((row) => row.terminalRun && row.message.runId === reveal.runId)
      : undefined;
  const outcomeRowKey = outcomeRow && messageRowKey(outcomeRow.message);

  const { runId, finishedAt } = root;
  const ended =
    root.status === "finished" &&
    finishedAt !== null &&
    rows.some(({ message }) => message.runId === runId);
  useSeen(paneRef, visible && atEnd && ended && runId ? runId : undefined, () => {
    if (runId && finishedAt) markRunOutcomeRead(sessionId, { runId, activityAt: finishedAt });
  });

  useEffect(() => {
    if (
      !visible ||
      !reveal ||
      !setReveal ||
      (reveal.kind !== "request" && reveal.kind !== "runOutcome")
    )
      return;
    if (reveal.kind === "request" && !requestMessageId) return;
    const isCurrentOutcome =
      reveal.kind === "runOutcome" && root.runId === reveal.runId && root.status === "finished";
    if (reveal.kind === "runOutcome" && !outcomeRowKey && !isCurrentOutcome) return;

    const complete = () => setReveal((current) => (current === reveal ? null : current));
    if (
      reveal.kind === "request" &&
      reveal.itemId === composerQuestionId &&
      composerQuestion.current
    ) {
      composerQuestion.current.open();
      complete();
      return;
    }
    if (!list && (reveal.kind === "request" || outcomeRowKey)) return;
    const attempt = new AbortController();
    const unavailable = t(
      reveal.kind === "request"
        ? "taskOverview.requestUnavailable"
        : "agent.runOutcome.sourceUnavailable",
    );
    const settle = (shown: boolean) => {
      if (attempt.signal.aborted) return;
      complete();
      if (!shown) messages.notify("info", unavailable);
      if (shown && isCurrentOutcome && root.runId && root.finishedAt) {
        markRunOutcomeRead(sessionId, { runId: root.runId, activityAt: root.finishedAt });
      }
    };
    if (reveal.kind === "runOutcome" && !outcomeRowKey) {
      const banner = paneRef.current?.querySelector<HTMLElement>(
        `[data-session-run-problem="${CSS.escape(reveal.runId)}"]`,
      );
      if (banner && !isConcealed(banner)) {
        banner.scrollIntoView({ block: "nearest", inline: "nearest" });
        banner.focus({ preventScroll: true });
      }
      settle(banner != null && document.activeElement === banner);
      return;
    }
    const shown =
      reveal.kind === "request" && list && requestMessageId
        ? revealTranscriptInterrupt(
            list,
            requestMessageId,
            reveal.itemId,
            attempt.signal,
            motionScale > 0,
          )
        : reveal.kind === "runOutcome" && list && outcomeRowKey
          ? revealTranscriptRunOutcome(list, outcomeRowKey, reveal.runId, attempt.signal)
          : Promise.resolve(false);
    void shown.then(settle, () => settle(false));
    return () => attempt.abort();
  }, [
    visible,
    reveal,
    setReveal,
    list,
    composerQuestionId,
    requestMessageId,
    motionScale,
    outcomeRowKey,
    messages,
    t,
    root,
    sessionId,
    markRunOutcomeRead,
  ]);

  const publishInsets = useEffectEvent(() => {
    if (!visible) return;
    const layout = layoutRef.current;
    const overlay = composerOverlayRef.current;
    if (!layout || !overlay) return;
    const jump = reader?.atEnd === false && !inlineRequest ? jumpRef.current : null;
    const edges = readingViewport(reader?.list);

    // Read the frame before setting any of its insets.
    const layoutRect = layout.getBoundingClientRect();
    const footerHeight = composerFooter?.getBoundingClientRect().height;
    const overlayRect = overlay.getBoundingClientRect();
    const jumpRect = jump?.getBoundingClientRect();
    const edgesBottom = jumpRect && edges?.getBoundingClientRect().bottom;
    const viewportHeight = document.documentElement.clientHeight;
    // Native hidden reflow can clamp scrolling before cleanup; retain this published frame.
    // Only the composer reads these, and an inherited property set on the pane would
    // restyle every transcript row whenever it changes.
    overlay.style.setProperty("--composer-frame-height", `${layoutRect.height}px`);
    if (footerHeight !== undefined)
      overlay.style.setProperty("--composer-footer-height", `${footerHeight}px`);
    if (edges) {
      const overlap =
        jumpRect && edgesBottom !== undefined ? Math.max(0, edgesBottom - jumpRect.top) : 0;
      edges.style.setProperty("--transcript-jump-overlap", `${overlap}px`);
    }
    if (!notificationLayer) return;
    const insets = notificationInsets(
      layoutRect.top,
      Math.min(overlayRect.top, jumpRect?.top ?? overlayRect.top),
      viewportHeight,
    );
    notificationLayer.style.setProperty(NOTIFICATION_TOP_PROPERTY, `${insets.top}px`);
    notificationLayer.style.setProperty(NOTIFICATION_BOTTOM_PROPERTY, `${insets.bottom}px`);
  });

  useLayoutEffect(() => {
    publishInsets();
  }, [visible, notificationLayer, composerFooter, reader?.list, reader?.atEnd, inlineRequest]);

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
    for (const ref of [layoutRef, transcriptRef, composerOverlayRef, jumpRef])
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
    <div ref={paneRef} {...stylex.props(sh.paneAnchored, cst.queryable)}>
      <div ref={layoutRef} {...stylex.props(sh.paneAnchored, cst.layoutFrame)}>
        <TranscriptReadingSurface
          containerRef={transcriptRef}
          reader={list ?? null}
          hasSearchAnchor={hasSearchAnchor}
          visible={visible}
          fullWidth={fullWidth}
          {...stylex.props(sh.paneAnchored, cst.transcriptFrame)}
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
                <div {...stylex.props(cst.transcriptRail)} onMouseDown={retainDraftFocus}>
                  <Slot name="chat.transcript.rail" />
                </div>
              </>
            )}
            {loading && (
              <div
                data-surface-pending={openingText ? "" : undefined}
                className={clsx("msg-scroll-viewport", stylex.props(cst.opening).className)}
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
        </TranscriptReadingSurface>
        <FloatingComposer
          overlayRef={composerOverlayRef}
          jump={
            <AgentJumpToBottom
              reader={reader}
              placement="above-composer"
              dockRef={jumpRef}
              pending={pendingJump}
              inspectingRequest={inspectingRequest}
            />
          }
          newSession={welcome}
          waitingForInput={root.status === "waiting"}
        >
          {pendingQuestion && (
            <ComposerQuestion
              ref={composerQuestion}
              key={tupleKey(sessionId, pendingQuestion.request.id)}
              request={pendingQuestion}
            />
          )}
          <ComposerSurface initial={welcome} footerRef={setComposerFooter} />
        </FloatingComposer>
      </div>
    </div>
  );
}
