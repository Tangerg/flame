import * as stylex from "@stylexjs/stylex";
import {
  Activity,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import {
  bequeathFocus,
  EmptyState,
  Panel,
  PanelCenter,
  RecordBar,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordSummary,
  type ReadingListHandle,
} from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import {
  delegatedTranscriptRows,
  useActiveConversationRows,
} from "@/features/agent/public/conversation";
import { isAgentRunFailure, useActiveRun } from "@/features/agent/public/run";
import { agentRunIsFinished, agentRunIsRunning } from "@/features/agent/public/runPresentation";
import { useActiveSession, useActiveSessionId } from "@/features/agent/public/session";
import { useSessionContent } from "@/features/agent/public/sessionMaterial";
import {
  messageRowKey,
  type AgentRunFailureOutcome,
  type AgentRunView,
} from "@/features/agent/public/sessionView";
import { subagentPreview } from "@/features/chat/message/application/subagentPreview";
import {
  subagentName,
  subagentPrompt,
  subagentsOf,
  type Subagent,
} from "@/features/chat/message/application/subagents";
import { type BlockCtx } from "@/features/chat/message/ui/BlockRenderer";
import { MessageTranscript } from "@/features/chat/message/ui/MessageTranscript";
import { RootRunOutcome } from "@/features/chat/message/ui/RootRunOutcome";
import { SubagentStopButton } from "@/features/chat/message/ui/SubagentStopButton";
import { useNotifications } from "@/features/notifications/public/notifier";
import {
  openWorkspaceSubagentRun,
  useActiveWorkspaceViewId,
  useExpandedWorkspaceToolIds,
  useSetWorkspaceToolExpanded,
  useWorkspaceInspection,
  useWorkspaceSubagentRunId,
  type WorkspaceInspection,
} from "@/features/workspace/public/navigation";
import { usePendingRequestJump } from "@/features/workspace/public/useOpenRequest";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useMotionScale } from "@/lib/appearance";
import { useT } from "@/lib/i18n/index";
import { AgentJumpToBottom } from "@/ui/agent/index";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { iconGlyph } from "@/ui/icons/index";
import { ContentVisibility, ScrollArea, useContentVisible } from "@/ui/index";
import {
  revealTranscriptInterrupt,
  revealTranscriptRunOutcome,
  transcriptInterruptMessageId,
} from "./revealTranscriptTarget";
import { SUBAGENT_RUN, subagentOpener, SubagentStanding, useFailureSeen } from "./SubagentRow";
import { TranscriptReadingSurface } from "./TranscriptReadingSurface";
import { useRevealTranscriptSource } from "./useRevealTranscriptSource";

const styles = stylex.create({
  list: {
    width: "100%",
    maxWidth: layout.pageWidth,
    marginInline: "auto",
    paddingInline: layout.compactGutter,
    paddingBlock: layout.controlGap,
  },
  pageList: { paddingInline: layout.pageGutter },
  pages: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minHeight: 0,
  },
  reader: {
    position: "absolute",
    inset: 0,
    display: "flex",
    flexDirection: "column",
    minHeight: 0,
    containerType: "inline-size",
    containerName: "conversation",
    "--transcript-jump-gap": space.s4,
  },
  // In the Dock the transcript starts on the Dock's text edge, not the conversation's.
  dockGutter: {
    "--reading-gutter": layout.edgeGutter,
    "--reading-gutter-wide": layout.edgeGutter,
  },
  // Keeping the layout box preserves WebKit's retained scroll position.
  inactiveReader: { visibility: "hidden" },
  edge: { height: space.s3 },
  failure: { padding: layout.edgeGutter },
});

const PAGE = '[data-slot="subagent-page"]:not([inert])';

// Focus is the panel's to move while it rests on the panel, around it, or where the panel was
// opened from.
function panelOwnsFocus(panel: HTMLElement, inspection: WorkspaceInspection | null): boolean {
  const { activeElement } = panel.ownerDocument;
  return (
    activeElement === null ||
    activeElement === inspection?.activeElement ||
    activeElement.contains(panel) ||
    panel.contains(activeElement)
  );
}

/** Puts the focus on the page that opens, and on the row it was opened from once that shows again. */
function usePageFocus(panelRef: RefObject<HTMLElement | null>, runId: string | null) {
  const visible = useContentVisible();
  const inspection = useWorkspaceInspection();
  // A lazy panel can mount after its inspection returned to the conversation.
  const shownRun = useRef(inspection?.viewId === "subagents" ? null : runId);
  useLayoutEffect(() => {
    const fromRun = shownRun.current;
    shownRun.current = runId;
    if (!visible || fromRun === runId) return;
    const panel = panelRef.current;
    if (!panel || !panelOwnsFocus(panel, inspection)) return;
    const row = fromRun && subagentOpener(panel, fromRun);
    if (row) row.focus();
    else panel.focus({ preventScroll: true });
  }, [panelRef, runId, inspection, visible]);
}

/** The subagents of a conversation: a list, and a page for each. */
export function SubagentsPanel() {
  const t = useT();
  const workspace = useWorkspace();
  const visible = useContentVisible();
  const fullWidth = useActiveWorkspaceViewId() !== null;
  const sessionId = useActiveSessionId();
  const session = useActiveSession();
  const loading = useSessionContent(sessionId) === "loading";
  const rows = useActiveConversationRows();
  const subagents = useMemo(() => subagentsOf(rows.toReversed()), [rows]);
  const selectedId = useWorkspaceSubagentRunId();
  const selected = subagents.find(({ run }) => run.id === selectedId);
  const parent = subagents.find(({ run }) => run.id === selected?.run.parentRunId);
  // The conversation may not be loaded back to where it handed the task over.
  const unloaded = useActiveRun(selected ? null : selectedId);
  const unloadedName = session?.childFailures?.find(({ runId }) => runId === selectedId)?.taskLabel;
  const failure = unloaded?.parentRunId && isAgentRunFailure(unloaded.outcome) && unloaded.outcome;
  const [visitedRunIds, setVisitedRunIds] = useState<ReadonlySet<string>>(() => new Set());
  if (visible && selected && !visitedRunIds.has(selected.run.id)) {
    setVisitedRunIds(new Set(visitedRunIds).add(selected.run.id));
  }
  const panelRef = useRef<HTMLElement>(null);
  usePageFocus(panelRef, selectedId);
  const name = selected
    ? subagentName(t, selected.call)
    : unloadedName || t("agent.runTree.delegated.one");
  return (
    <Panel
      ref={panelRef}
      tabIndex={-1}
      label={t("subagents.title")}
      edgeToEdge
      onFocus={({ target, currentTarget }) => {
        if (target === currentTarget)
          currentTarget.querySelector<HTMLElement>(PAGE)?.focus({ preventScroll: true });
      }}
      controls={
        selectedId ? (
          <RecordBar
            title={name}
            backLabel={
              parent
                ? t("dock.action.returnToView", { view: subagentName(t, parent.call) })
                : t("subagents.all")
            }
            onBack={() => openWorkspaceSubagentRun(workspace, parent?.run.id ?? null)}
            actions={
              selected &&
              !agentRunIsFinished(selected.run) && (
                <span key={selected.run.id} ref={bequeathFocus}>
                  <SubagentStopButton run={selected.run} runLabel={name} />
                </span>
              )
            }
          />
        ) : undefined
      }
    >
      <div {...stylex.props(styles.pages)}>
        <Activity key={sessionId} mode={selectedId ? "hidden" : "visible"}>
          {subagents.length > 0 ? (
            <ScrollArea>
              <div {...stylex.props(styles.list, fullWidth && styles.pageList)}>
                <RecordGroup
                  variant="list"
                  aria-label={t("subagents.title")}
                  inert={Boolean(selectedId)}
                >
                  {subagents.map((subagent) => (
                    <SubagentRecord
                      key={subagent.run.id}
                      subagent={subagent}
                      workspacePath={session?.workspace.path}
                    />
                  ))}
                </RecordGroup>
              </div>
            </ScrollArea>
          ) : (
            !loading && (
              <PanelCenter>
                <EmptyState icon={iconGlyph("bot")} title={t("subagents.empty")} />
              </PanelCenter>
            )
          )}
        </Activity>
        {subagents
          .filter(({ run }) => visitedRunIds.has(run.id))
          .sort((left, right) => left.run.id.localeCompare(right.run.id))
          .map((subagent) => (
            <ContentVisibility visible={subagent.run.id === selectedId} key={subagent.run.id}>
              <SubagentPage
                subagent={subagent}
                active={subagent.run.id === selectedId}
                fullWidth={fullWidth}
              />
            </ContentVisibility>
          ))}
        {unloaded && failure && <FailedRun run={unloaded} outcome={failure} />}
        {selectedId && !selected && !failure && !loading && (
          <PanelCenter>
            <EmptyState icon={iconGlyph("bot")} title={t("subagents.unavailable")} />
          </PanelCenter>
        )}
      </div>
    </Panel>
  );
}

function SubagentRecord({
  subagent,
  workspacePath,
}: {
  subagent: Subagent;
  workspacePath: string | undefined;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const { run, call } = subagent;
  const preview = subagentPreview(t, subagent, workspacePath);
  return (
    <RecordButton
      {...{ [SUBAGENT_RUN]: run.id }}
      onClick={({ currentTarget }) => openWorkspaceSubagentRun(workspace, run.id, currentTarget)}
    >
      <RecordSummary
        title={<bdi>{subagentName(t, call)}</bdi>}
        description={preview && <RecordExcerpt>{preview}</RecordExcerpt>}
        time={<SubagentStanding subagent={subagent} />}
      />
    </RecordButton>
  );
}

function FailedRun({ run, outcome }: { run: AgentRunView; outcome: AgentRunFailureOutcome }) {
  const place = useRef<HTMLDivElement>(null);
  useFailureSeen(place, run, useContentVisible());
  return (
    <ScrollArea className={stylex.props(styles.failure).className}>
      <RootRunOutcome ref={place} runId={run.id} outcome={outcome} />
    </ScrollArea>
  );
}

/** What a subagent was told, did and came to. */
function SubagentPage({
  subagent,
  active,
  fullWidth,
}: {
  subagent: Subagent;
  active: boolean;
  fullWidth: boolean;
}) {
  const t = useT();
  const visible = useContentVisible();
  const { run, messages, call, facts } = subagent;
  const { id: childRunId, sessionId } = run;
  const [reader, setReader] = useState<{
    list: ReadingListHandle;
    atEnd: boolean | undefined;
  } | null>(null);
  const expandedIds = useExpandedWorkspaceToolIds();
  const onExpandedChange = useSetWorkspaceToolExpanded();
  const prompt = useMemo(() => subagentPrompt(run, call), [run, call]);
  const rows = useMemo(
    () =>
      delegatedTranscriptRows({ run, messages: prompt ? [prompt, ...messages] : messages }, facts),
    [run, messages, prompt, facts],
  );
  const pendingJump = usePendingRequestJump(childRunId);
  const inspecting = useWorkspaceInspection()?.viewId === "subagents";
  const list = reader?.atEnd === undefined ? undefined : reader.list;
  const quoteToolId = useRevealTranscriptSource({ rows, list, childRunId });
  const ctx = useMemo<BlockCtx>(
    () => ({ sessionId, childRunId, expandedIds, onExpandedChange, quoteToolId }),
    [sessionId, childRunId, expandedIds, onExpandedChange, quoteToolId],
  );

  const place = useRef<HTMLDivElement>(null);
  useFailureSeen(place, run, active && visible && reader?.atEnd === true);

  const { messages: notices } = useNotifications();
  const [reveal, setReveal] = useTranscriptReveal();
  const wanted =
    (reveal?.kind === "request" && reveal.childRunId === childRunId) ||
    (reveal?.kind === "childFailure" && reveal.runId === childRunId)
      ? reveal
      : undefined;
  const lastRow = rows.at(-1);
  const rowKey =
    wanted?.kind === "request"
      ? transcriptInterruptMessageId(rows, wanted.itemId)
      : lastRow && messageRowKey(lastRow.message);
  const motionScale = useMotionScale();
  useEffect(() => {
    if (!active || !visible || !wanted || !setReveal || !rowKey || !list) return;
    const attempt = new AbortController();
    const settle = (shown: boolean) => {
      if (attempt.signal.aborted) return;
      setReveal((current) => (current === wanted ? null : current));
      if (!shown && wanted.kind === "request")
        notices.notify("info", t("taskOverview.requestUnavailable"));
    };
    const shown =
      wanted.kind === "request"
        ? revealTranscriptInterrupt(list, rowKey, wanted.itemId, attempt.signal, motionScale > 0)
        : revealTranscriptRunOutcome(list, rowKey, childRunId, attempt.signal);
    void shown.then(settle, () => settle(false));
    return () => attempt.abort();
  }, [active, visible, wanted, setReveal, rowKey, list, childRunId, notices, t, motionScale]);

  // The keyboard scrolls the list, not the page around it. Until its first placement the list
  // would take the focus for the wish to stay where it is.
  const readOn = () => list?.getScrollableNode()?.focus({ preventScroll: true });
  useLayoutEffect(() => {
    if (list && place.current?.ownerDocument.activeElement === place.current)
      list.getScrollableNode()?.focus({ preventScroll: true });
  }, [list]);
  return (
    <TranscriptReadingSurface
      containerRef={place}
      reader={reader?.list ?? null}
      visible={visible}
      fullWidth={fullWidth}
      role="region"
      aria-label={subagentName(t, call)}
      tabIndex={-1}
      data-slot="subagent-page"
      inert={!active}
      aria-hidden={!active || undefined}
      onFocus={({ target, currentTarget }) => {
        if (target === currentTarget) readOn();
      }}
      {...stylex.props(
        styles.reader,
        !fullWidth && styles.dockGutter,
        !active && styles.inactiveReader,
      )}
    >
      <MessageTranscript
        className="transcript-edges"
        initialEndLayoutReady
        maintainScrollAtEndThreshold={0}
        onFollowChange={(list, atEnd) => setReader({ list, atEnd })}
        header={<div aria-hidden="true" {...stylex.props(styles.edge)} />}
        footer={<div aria-hidden="true" {...stylex.props(styles.edge)} />}
        rows={rows}
        ctx={ctx}
        sessionId={sessionId}
        isRunning={agentRunIsRunning(run)}
      />
      <AgentJumpToBottom
        reader={reader}
        placement="reader-footer"
        pending={fullWidth || inspecting ? pendingJump : undefined}
      />
    </TranscriptReadingSurface>
  );
}
