import * as stylex from "@stylexjs/stylex";
import { isConcealed } from "@flame/ui";
import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  useActiveConversationRows,
  useEarlierHistoryCursor,
} from "@/features/agent/public/conversation";
import { useActiveSessionId, useMarkRunOutcomeRead } from "@/features/agent/public/session";
import { messageRowKey } from "@/features/agent/public/sessionView";
import { tupleKey } from "@/lib/tupleKey";
import { useActiveHistoryId, useSessionEmpty } from "@/features/agent/public/sessionMaterial";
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
import {
  ComposerQuestion,
  type ComposerQuestionHandle,
} from "@/features/shell/workbench/panel/ComposerQuestion";
import { ComposerSurface } from "@/features/shell/workbench/panel/ComposerSurface";
import { FloatingComposer } from "@/features/shell/workbench/panel/FloatingComposer";
import { CwdMissingBanner } from "@/features/shell/workbench/panel/CwdMissingBanner";
import { MessageStream } from "@/features/shell/workbench/panel/MessageStream";
import { SessionProblemBanner } from "@/features/shell/workbench/panel/SessionProblemBanner";
import { SessionWelcome } from "@/features/shell/workbench/panel/SessionWelcome";
import {
  TranscriptReadingSurface,
  pendingQuestionRequest,
  revealTranscriptInterrupt,
  revealTranscriptRunOutcome,
  transcriptInterruptMessageId,
  useRevealTranscriptSource,
} from "@/features/chat/public/message/rendering";
import { useTranscriptReveal, useTranscriptReader } from "@/ui/agent/transcript-reader";
import { useNotifications } from "@/features/notifications/public/notifier";
import { shellStyles as sh } from "@/features/shell/workbench/shellStyles";
import { useT } from "@/lib/i18n/index";
import { useMotionScale } from "@/lib/appearance";
import { layout, space } from "@flame/ui/tokens.stylex";
import { useContentVisible } from "@/ui/index";
import { AgentJumpToBottom, useAgentNotificationLayer } from "@/ui/agent/index";
import {
  NOTIFICATION_BOTTOM_PROPERTY,
  NOTIFICATION_TOP_PROPERTY,
  notificationInsets,
} from "@/features/shell/workbench/panel/notificationSpace";
import { useHistoryLoading } from "./historyLoading";

const cst = stylex.create({
  notices: {
    display: { default: "flex", ":empty": "none" },
    flexDirection: "column",
    gap: space.s2,
    marginBottom: space.s2,
  },
  queryable: {
    containerType: "inline-size",
    "--transcript-jump-gap": space.s2,
    "--composer-transcript-gap": `calc(var(--transcript-jump-gap) + ${layout.controlGap})`,
  },
  layoutFrame: { containerType: "size" },
  transcriptFrame: { containerType: "size" },
  transcriptRail: {
    position: "absolute",
    insetInlineStart: 0,
    insetBlock: space.s6,
    display: { default: "none", "@container (min-width: 928px)": "flex" },
    flexDirection: "column",
    justifyContent: "center",
    alignItems: "center",
    pointerEvents: "none",
    width: space.s10,
  },
});

const ChatBanners = memo(function ChatBanners() {
  return (
    <div {...stylex.props(cst.notices)}>
      <CwdMissingBanner />
      <SessionProblemBanner />
      <Slot name="chat.banner.top" />
    </div>
  );
});

export function ChatStream({ fullWidth }: { fullWidth: boolean }) {
  const t = useT();
  const sessionId = useActiveSessionId();
  const rows = useActiveConversationRows();
  const historyId = useActiveHistoryId();

  const expandedToolIds = useExpandedWorkspaceToolIds();
  const setToolExpanded = useSetWorkspaceToolExpanded();

  const pendingQuestion = useMemo(() => pendingQuestionRequest(rows), [rows]);
  const motionScale = useMotionScale();

  const beforeItems = useEarlierHistoryCursor();
  const history = useHistoryLoading();
  const root = useCurrentRootMaterial();
  const goal = useActiveGoalMaterial().value?.current;
  const emptySession = useSessionEmpty(sessionId);
  // A goal starts working without a message.
  const hasTranscript = rows.length > 0 || beforeItems !== null || root.status === "running";
  // The first snapshot can still be in flight when a saved Session is selected.
  const welcome = !hasTranscript && !goal && (!sessionId || emptySession);

  const paneRef = useRef<HTMLDivElement>(null);
  const layoutRef = useRef<HTMLDivElement>(null);
  const transcriptRef = useRef<HTMLDivElement>(null);
  const composerOverlayRef = useRef<HTMLDivElement>(null);
  const jumpRef = useRef<HTMLDivElement>(null);
  const [composerFooter, setComposerFooter] = useState<HTMLDivElement | null>(null);
  const composerQuestion = useRef<ComposerQuestionHandle>(null);

  const visible = useContentVisible();
  const notificationLayer = useAgentNotificationLayer();
  const { messages } = useNotifications();
  const [reveal, setReveal] = useTranscriptReveal();
  const reader = useTranscriptReader();
  // Explicit navigation must not race the first placement.
  const list = reader?.atEnd === undefined ? undefined : reader.list;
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
  const composerQuestionId = pendingQuestion?.itemId;
  const requestMessageId =
    reveal?.kind === "request" && reveal.childRunId === null
      ? transcriptInterruptMessageId(rows, reveal.itemId)
      : undefined;
  const outcomeRow =
    reveal?.kind === "runOutcome"
      ? rows.findLast((row) => row.terminalRun && row.message.runId === reveal.runId)
      : undefined;
  const outcomeRowKey = outcomeRow && messageRowKey(outcomeRow.message);

  useEffect(() => {
    const { runId, finishedAt, status, outcome } = root;
    if (
      !visible ||
      !atEnd ||
      !runId ||
      !finishedAt ||
      status !== "finished" ||
      outcome?.type !== "completed" ||
      !rows.some(({ message }) => message.runId === runId)
    )
      return;
    const markRead = () => {
      const pane = paneRef.current;
      if (
        pane &&
        !isConcealed(pane) &&
        document.visibilityState === "visible" &&
        document.hasFocus()
      ) {
        markRunOutcomeRead(sessionId, { runId, activityAt: finishedAt });
      }
    };
    markRead();
    window.addEventListener("focus", markRead);
    document.addEventListener("visibilitychange", markRead);
    return () => {
      window.removeEventListener("focus", markRead);
      document.removeEventListener("visibilitychange", markRead);
    };
  }, [visible, atEnd, root, sessionId, rows, markRunOutcomeRead]);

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

  useLayoutEffect(() => {
    if (!visible) return;
    const layout = layoutRef.current;
    const transcript = transcriptRef.current;
    const overlay = composerOverlayRef.current;
    if (!layout || !overlay) return;
    const jump = reader?.atEnd === false && !inlineRequest ? jumpRef.current : null;
    const edges = reader?.list.getScrollableNode();

    const publish = () => {
      // Every read precedes every write, so a publish costs at most one layout; a box that
      // moves in response is observed and published again.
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
    };

    publish();
    let frame: number | undefined;
    const observer = new ResizeObserver(() => {
      if (frame !== undefined) return;
      frame = requestAnimationFrame(() => {
        frame = undefined;
        publish();
      });
    });
    for (const node of [layout, transcript, overlay, jump]) if (node) observer.observe(node);
    if (composerFooter) observer.observe(composerFooter, { box: "border-box" });
    return () => {
      observer.disconnect();
      if (frame !== undefined) cancelAnimationFrame(frame);
      notificationLayer?.style.removeProperty(NOTIFICATION_TOP_PROPERTY);
      notificationLayer?.style.removeProperty(NOTIFICATION_BOTTOM_PROPERTY);
    };
  }, [visible, notificationLayer, composerFooter, reader?.atEnd, inlineRequest]);

  return (
    <div ref={paneRef} {...stylex.props(sh.paneAnchored, cst.queryable)}>
      <div ref={layoutRef} {...stylex.props(sh.paneAnchored, cst.layoutFrame)}>
        <TranscriptReadingSurface
          containerRef={transcriptRef}
          reader={list ?? null}
          visible={visible}
          fullWidth={fullWidth}
          {...stylex.props(sh.paneAnchored, cst.transcriptFrame)}
        >
          {hasTranscript && historyId && (
            <ChatErrorBoundary resetKey={sessionId} label={`session:${sessionId}`}>
              <MessageStream
                key={tupleKey(sessionId, historyId)}
                historyId={historyId}
                rows={rows}
                ctx={ctx}
                sessionId={sessionId}
                hasEarlier={beforeItems !== null}
              />
              <Slot
                name="chat.transcript.rail"
                className={stylex.props(cst.transcriptRail).className}
              />
            </ChatErrorBoundary>
          )}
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
          notices={<ChatBanners />}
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
