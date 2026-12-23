import { ChevronLeft } from "@flame/icons/react";
import type { ReadingListHandle } from "@flame/ui";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { usePendingRequestJump } from "@/features/workspace/public/useOpenRequest";
import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import {
  Activity,
  Component,
  useEffect,
  useId,
  useState,
  useLayoutEffect,
  useMemo,
  useRef,
  type ReactNode,
  type RefObject,
} from "react";
import { useT } from "@/lib/i18n/index";
import { useMotionScale } from "@/lib/appearance";
import { useActiveConversationRows } from "@/features/agent/public/conversation";
import {
  useActiveSession,
  useActiveSessionId,
  useMarkChildFailureRead,
} from "@/features/agent/public/session";
import { isAgentRunFailure, useActiveRun } from "@/features/agent/public/run";
import {
  type AgentRunFailureOutcome,
  type AgentRunView,
} from "@/features/agent/public/sessionView";
import { delegatedTranscriptRows } from "@/features/agent/public/conversation";
import { agentRunIsFinished, agentRunIsRunning } from "@/features/agent/public/runPresentation";
import {
  openWorkspaceSubagentRun,
  useActiveWorkspaceViewId,
  useWorkspaceSubagentRunId,
  useExpandedWorkspaceToolIds,
  useSetWorkspaceToolExpanded,
  useWorkspaceInspection,
  type WorkspaceInspection,
} from "@/features/workspace/public/navigation";
import { ScrollArea } from "@/ui/index";
import { SectionLabel } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import { ContentVisibility, useContentVisible } from "@/ui/index";
import {
  EmptyState,
  RecordBody,
  toneInk,
  vocab,
  isConcealed,
  Button,
  Tooltip,
  Icon,
} from "@flame/ui";
import { AgentJumpToBottom } from "@/ui/agent/index";
import { AgentWorkspaceView } from "@/ui/agent/index";
import { layout, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { subagentEntries, type SubagentEntry } from "@/features/chat/message/application/subagents";
import {
  delegatedRunSummary,
  type DelegatedRunSummary,
} from "@/features/chat/message/application/delegatedRunSummary";
import {
  closestDelegatedRun,
  DelegatedRunLink,
  delegatedRunOpener,
} from "@/features/chat/message/ui/DelegatedRunLink";
import { type BlockCtx } from "@/features/chat/message/ui/BlockRenderer";
import { MessageTranscript } from "@/features/chat/message/ui/MessageTranscript";
import { ReplyWait } from "./ReplyWait";
import { readingColumn as rc } from "./readingColumn";
import { UnresolvedRunEffects } from "@/features/chat/message/ui/UnresolvedRunEffects";
import { RootRunOutcome } from "@/features/chat/message/ui/RootRunOutcome";
import {
  isSubagentStopButton,
  SubagentStopButton,
} from "@/features/chat/message/ui/SubagentStopButton";
import { TranscriptReadingSurface } from "./TranscriptReadingSurface";
import { revealTranscriptInterrupt, transcriptInterruptMessageId } from "./revealTranscriptTarget";
import { useRevealTranscriptSource } from "./useRevealTranscriptSource";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useNotifications } from "@/features/notifications/public/notifier";
const styles = stylex.create({
  header: {
    display: "flex",
    alignItems: "flex-start",
    gap: space.s2,
    flexShrink: 0,
    minWidth: 0,
    minHeight: "var(--surface-header-height)",
    // Status and controls must still leave one complete line for the scrollable title.
    maxHeight: "max(calc(100% / 3), calc(var(--surface-header-height) + 1lh))",
    paddingInline: layout.compactGutter,
    paddingBlock: space.s2,
  },
  overview: { paddingBlock: space.s3, paddingInline: layout.compactGutter },
  group: { marginBottom: space.s4 },
  title: { marginBottom: space.s2 },
  delegation: { marginBlockEnd: space.s2 },
  delegationTitle: {
    display: "block",
    paddingBlock: space.s1,
    overflowWrap: "anywhere",
    textWrap: "pretty",
  },
  readerSlot: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    minHeight: 0,
    flex: 1,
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
    "--reading-gutter": "var(--layout-compact-gutter)",
    "--reading-gutter-wide": "var(--layout-compact-gutter)",
  },
  // Keeping the layout box preserves WebKit's retained scroll position.
  inactiveReader: { visibility: "hidden" },
  // Keep the gap inside the measured header of the virtual list.
  evidence: { paddingBottom: space.s6 },
  edge: { height: space.s3 },
  summary: {
    display: "flex",
    flexDirection: "column",
    alignSelf: "stretch",
    gap: space.s0_5,
    minWidth: 0,
    minHeight: 0,
    flex: 1,
  },
  identity: {
    flex: "0 1 auto",
    minWidth: 0,
    // Keep the scrollport's focus perimeter outside the name/status reading edge.
    marginInline: `calc(-1 * ${space.s0_5})`,
  },
  name: {
    display: "block",
    overflowWrap: "anywhere",
    textWrap: "balance",
    fontWeight: weight.medium,
  },
});

interface SubagentPanelLayoutProps {
  panel: RefObject<HTMLDivElement | null>;
  back: RefObject<HTMLButtonElement | null>;
  sessionId: string;
  selectedId: string | null;
  visible: boolean;
  label: string;
  children: ReactNode;
}

interface RetiredSubagentControl {
  source: HTMLElement;
  runId: string | null;
}

class SubagentPanelLayout extends Component<
  SubagentPanelLayoutProps,
  unknown,
  RetiredSubagentControl | null
> {
  // Completion can move a task between groups before layout effects can observe its focused node.
  override getSnapshotBeforeUpdate(
    previous: SubagentPanelLayoutProps,
  ): RetiredSubagentControl | null {
    if (
      !this.props.visible ||
      !previous.visible ||
      previous.sessionId !== this.props.sessionId ||
      previous.selectedId !== this.props.selectedId
    )
      return null;
    const panel = this.props.panel.current;
    const source = panel?.ownerDocument.activeElement;
    if (
      !panel ||
      !(source instanceof HTMLElement) ||
      !panel.contains(source) ||
      isConcealed(source)
    )
      return null;
    const run = closestDelegatedRun(source);
    // The selected reader's deferred message rows reclaim their own focus.
    if (run) return this.props.selectedId === null ? { source, runId: run.runId } : null;
    return isSubagentStopButton(source) ? { source, runId: null } : null;
  }

  override componentDidUpdate(
    _previous: SubagentPanelLayoutProps,
    _state: unknown,
    retired: RetiredSubagentControl | null,
  ) {
    const panel = this.props.panel.current;
    if (
      !retired ||
      !panel ||
      isConcealed(panel) ||
      retired.source.isConnected ||
      panel.ownerDocument.activeElement !== panel.ownerDocument.body
    )
      return;
    if (retired.runId) (delegatedRunOpener(panel, retired.runId) ?? panel).focus();
    else this.props.back.current?.focus({ preventScroll: true });
  }

  override render() {
    return (
      <AgentWorkspaceView ref={this.props.panel} tabIndex={-1} ariaLabel={this.props.label}>
        {this.props.children}
      </AgentWorkspaceView>
    );
  }
}

// Returning from an inspection restores its own focus; the panel does not move it.
function returnedFromInspection(
  from: WorkspaceInspection | null,
  current: WorkspaceInspection | null,
  selectedId: string | null,
): boolean {
  return from?.previous === current && from.returnSubagentRunId === selectedId;
}

// Focus is the panel's to move when it rests on the body, inside the panel, or
// on the link that opened the selected run.
function panelOwnsFocus(panel: HTMLElement, selectedId: string | null): boolean {
  const active = panel.ownerDocument.activeElement;
  if (active === panel.ownerDocument.body || panel.contains(active)) return true;
  const source = active ? closestDelegatedRun(active) : undefined;
  return selectedId !== null && source?.runId === selectedId && source.opener === active;
}

export function SubagentsPanel() {
  const workspaceAccess = useWorkspace();

  const t = useT();
  const sessionId = useActiveSessionId();
  const visible = useContentVisible();
  const fullWidth = useActiveWorkspaceViewId() !== null;
  const statusId = useId();
  const rows = useActiveConversationRows();
  const entries = useMemo(() => subagentEntries(rows), [rows]);
  const selectedId = useWorkspaceSubagentRunId();
  const inspection = useWorkspaceInspection();
  const selected = entries.find(({ narrative }) => narrative.run.id === selectedId);
  const storedRun = useActiveRun(selected ? null : selectedId);
  const catalog = useActiveSession();
  const storedFailure =
    storedRun?.parentRunId && isAgentRunFailure(storedRun.outcome) ? storedRun : null;
  const storedLabel = catalog?.childFailures?.find(({ runId }) => runId === selectedId)?.taskLabel;
  const [visitedRunIds, setVisitedRunIds] = useState<ReadonlySet<string>>(() => new Set());
  if (visible && selected && !visitedRunIds.has(selected.narrative.run.id)) {
    setVisitedRunIds(new Set(visitedRunIds).add(selected.narrative.run.id));
  }
  const panelRef = useRef<HTMLDivElement>(null);
  const backRef = useRef<HTMLButtonElement>(null);
  // A lazy panel can mount after its inspection returned to the conversation.
  const previousRun = useRef(inspection?.viewId === "subagents" ? null : selectedId);
  const previousInspection = useRef(inspection);
  useLayoutEffect(() => {
    const fromRun = previousRun.current;
    const fromInspection = previousInspection.current;
    previousRun.current = selectedId;
    previousInspection.current = inspection;
    if (!visible || fromRun === selectedId) return;
    if (returnedFromInspection(fromInspection, inspection, selectedId)) return;
    const panel = panelRef.current;
    if (!panel || !panelOwnsFocus(panel, selectedId)) return;
    if (selectedId) {
      backRef.current?.focus({ preventScroll: true });
    } else if (fromRun) {
      (delegatedRunOpener(panel, fromRun) ?? panel).focus();
    }
  }, [selectedId, inspection, visible]);
  const summary = selected
    ? delegatedRunSummary(
        t,
        selected.narrative.run,
        selected.ordinal,
        selected.siblingCount,
        selected.taskLabel,
        selected.facts,
      )
    : storedFailure
      ? delegatedRunSummary(t, storedFailure, 1, 1, storedLabel)
      : null;
  return (
    <SubagentPanelLayout
      panel={panelRef}
      back={backRef}
      sessionId={sessionId}
      selectedId={selectedId}
      visible={visible}
      label={t("subagents.title")}
    >
      {selectedId && (
        <header data-slot="subagent-header" {...stylex.props(styles.header)}>
          <Tooltip>
            <Button
              ref={backRef}
              aria-label={t("subagents.all")}
              data-chrome-focus=""
              onClick={() => openWorkspaceSubagentRun(workspaceAccess, null)}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={ChevronLeft} size="sm" />
            </Button>
            <Tooltip.Content>{t("subagents.all")}</Tooltip.Content>
          </Tooltip>
          {summary && (
            <div {...stylex.props(styles.summary)}>
              <ScrollArea
                tabIndex={0}
                role="group"
                aria-label={summary.label}
                className={stylex.props(styles.identity).className}
              >
                <span data-slot="subagent-identity" {...stylex.props(styles.name, typeStep.uiSm)}>
                  {summary.title}
                </span>
              </ScrollArea>
              <span {...stylex.props(vocab.line, vocab.hold, typeStep.uiXs)}>
                {summary.sibling && <span {...stylex.props(vocab.muted)}>{summary.sibling}</span>}
                <span id={statusId} {...stylex.props(vocab.line, vocab.hold, toneInk[summary.ink])}>
                  <StatusDot tone={summary.dotTone} />
                  {summary.statusLabel}
                </span>
              </span>
            </div>
          )}
          {selected && summary?.cancelable && (
            <SubagentStopButton
              run={selected.narrative.run}
              runLabel={summary.label}
              descriptionId={statusId}
            />
          )}
        </header>
      )}
      <div {...stylex.props(styles.readerSlot)}>
        <Activity
          key={entries[0]?.narrative.run.sessionId}
          mode={selectedId ? "hidden" : "visible"}
        >
          <ScrollArea className={stylex.props(styles.overview).className}>
            {entries.length === 0 ? (
              <EmptyState icon={iconGlyph("bot")} title={t("subagents.empty")} />
            ) : (
              <div role="group" aria-label={t("subagents.title")} inert={Boolean(selectedId)}>
                <SubagentGroup
                  title={t("subagents.active")}
                  entries={entries.filter(({ narrative }) => !agentRunIsFinished(narrative.run))}
                />
                <SubagentGroup
                  title={t("subagents.finished")}
                  entries={entries.filter(({ narrative }) => agentRunIsFinished(narrative.run))}
                />
              </div>
            )}
          </ScrollArea>
        </Activity>
        {entries
          .filter(({ narrative }) => visitedRunIds.has(narrative.run.id))
          .sort((left, right) => left.narrative.run.id.localeCompare(right.narrative.run.id))
          .map((entry) => {
            const run = entry.narrative.run;
            const active = run.id === selectedId;
            return (
              <ContentVisibility visible={active} key={run.id}>
                <SubagentTranscript
                  active={active}
                  fullWidth={fullWidth}
                  entry={entry}
                  summary={delegatedRunSummary(
                    t,
                    run,
                    entry.ordinal,
                    entry.siblingCount,
                    entry.taskLabel,
                    entry.facts,
                  )}
                />
              </ContentVisibility>
            );
          })}
        {!selected && storedFailure && isAgentRunFailure(storedFailure.outcome) && (
          <ScrollArea className={stylex.props(styles.overview).className}>
            <ChildFailureDetails run={storedFailure} outcome={storedFailure.outcome} />
          </ScrollArea>
        )}
        {!selected && selectedId && !storedFailure ? (
          <EmptyState icon={iconGlyph("alert")} tone="danger" title={t("subagents.unavailable")} />
        ) : null}
      </div>
    </SubagentPanelLayout>
  );
}

function ChildFailureDetails({
  run,
  outcome,
}: {
  run: AgentRunView;
  outcome: AgentRunFailureOutcome;
}) {
  const visible = useContentVisible();
  const [reveal, setReveal] = useTranscriptReveal();
  const markRead = useMarkChildFailureRead();
  const targetRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (
      !visible ||
      !setReveal ||
      reveal?.kind !== "childFailure" ||
      reveal.sessionId !== run.sessionId ||
      reveal.runId !== run.id
    )
      return;
    const target = targetRef.current;
    if (!target || isConcealed(target)) return;
    target.scrollIntoView({ block: "nearest", inline: "nearest" });
    target.focus({ preventScroll: true });
    if (target.ownerDocument.activeElement !== target) return;
    markRead(run.sessionId, { runId: run.id, rootRunId: run.rootRunId });
    setReveal((current) => (current === reveal ? null : current));
  }, [visible, reveal, setReveal, run, markRead]);
  return <RootRunOutcome ref={targetRef} runId={run.id} outcome={outcome} />;
}

// Retain the task grouping when a Run moves between active and finished.
function delegations(entries: readonly SubagentEntry[]): SubagentEntry[][] {
  const runs: SubagentEntry[][] = [];
  for (const entry of entries) {
    const last = runs.at(-1);
    if (last?.[0]?.groupId === entry.groupId) last.push(entry);
    else runs.push([entry]);
  }
  return runs;
}

function SubagentGroup({ title, entries }: { title: string; entries: SubagentEntry[] }) {
  const workspaceAccess = useWorkspace();

  if (entries.length === 0) return null;
  const link = (
    { narrative, facts, ordinal, siblingCount, taskLabel, subject }: SubagentEntry,
    taskLabelInParent = false,
  ) => (
    <DelegatedRunLink
      key={narrative.run.id}
      run={narrative.run}
      facts={facts}
      taskLabel={taskLabel}
      taskLabelInParent={taskLabelInParent}
      subject={subject}
      ordinal={ordinal}
      siblingCount={siblingCount}
      onOpen={() => openWorkspaceSubagentRun(workspaceAccess, narrative.run.id)}
    />
  );
  return (
    <div {...stylex.props(styles.group)}>
      <SectionLabel className={stylex.props(styles.title).className}>
        {title} · {entries.length}
      </SectionLabel>
      {delegations(entries).map((members) => {
        const [first] = members;
        if (!first || first.siblingCount === 1 || !first.taskLabel)
          return members.map((entry) => link(entry));
        return (
          <div
            key={first.narrative.run.id}
            role="group"
            aria-label={first.taskLabel}
            {...stylex.props(styles.delegation)}
          >
            <span aria-hidden {...stylex.props(styles.delegationTitle, vocab.muted, typeStep.uiSm)}>
              {first.taskLabel}
            </span>
            {members.map((entry) => link(entry, true))}
          </div>
        );
      })}
    </div>
  );
}

function SubagentTranscript({
  entry,
  summary,
  active,
  fullWidth,
}: {
  entry: SubagentEntry;
  summary: DelegatedRunSummary;
  active: boolean;
  fullWidth: boolean;
}) {
  const t = useT();
  const visible = useContentVisible();
  const [reader, setReader] = useState<{
    list: ReadingListHandle;
    atEnd: boolean | undefined;
  } | null>(null);
  const expandedIds = useExpandedWorkspaceToolIds();
  const onExpandedChange = useSetWorkspaceToolExpanded();
  const { narrative, facts } = entry;
  const rows = useMemo(() => delegatedTranscriptRows(narrative, facts), [narrative, facts]);
  const { id: childRunId, sessionId } = narrative.run;
  const pendingJump = usePendingRequestJump(childRunId);
  const inspecting = useWorkspaceInspection()?.viewId === "subagents";
  const list = reader?.atEnd === undefined ? undefined : reader.list;
  const quoteToolId = useRevealTranscriptSource({ rows, list, childRunId });
  const ctx = useMemo<BlockCtx>(
    () => ({ sessionId, childRunId, expandedIds, onExpandedChange, quoteToolId }),
    [sessionId, childRunId, expandedIds, onExpandedChange, quoteToolId],
  );
  const outcome = narrative.run.outcome;
  const failure = isAgentRunFailure(outcome) ? outcome : null;
  const hasRunDetails = Boolean(failure || summary.detail || outcome?.unresolvedEffects?.length);
  const { messages } = useNotifications();
  const [reveal, setReveal] = useTranscriptReveal();
  const request =
    reveal?.kind === "request" && reveal.childRunId === narrative.run.id ? reveal : null;
  const messageId = request ? transcriptInterruptMessageId(rows, request.itemId) : undefined;
  const motionScale = useMotionScale();
  useEffect(() => {
    if (!active || !visible || !request || !setReveal || !messageId || !list) return;
    const attempt = new AbortController();
    const settle = (shown: boolean) => {
      if (attempt.signal.aborted) return;
      setReveal((current) => (current === request ? null : current));
      if (!shown) messages.notify("info", t("taskOverview.requestUnavailable"));
    };
    void revealTranscriptInterrupt(
      list,
      messageId,
      request.itemId,
      attempt.signal,
      motionScale > 0,
    ).then(settle, () => settle(false));
    return () => attempt.abort();
  }, [active, visible, request, setReveal, messageId, list, messages, t, motionScale]);
  return (
    <TranscriptReadingSurface
      reader={reader?.list ?? null}
      visible={visible}
      fullWidth={fullWidth}
      role="region"
      aria-label={summary.label}
      tabIndex={-1}
      data-slot="subagent-transcript"
      inert={!active}
      aria-hidden={!active || undefined}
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
        footer={<div aria-hidden="true" {...stylex.props(styles.edge)} />}
        header={
          <>
            <div aria-hidden="true" {...stylex.props(styles.edge)} />
            {hasRunDetails && (
              <div {...stylex.props(rc.box, rc.gutter, styles.evidence)}>
                {failure ? (
                  <ChildFailureDetails run={narrative.run} outcome={failure} />
                ) : (
                  <>
                    {summary.detail && (
                      <div {...stylex.props(typeStep.uiSm, toneInk[summary.ink])}>
                        <RecordBody>{summary.detail}</RecordBody>
                      </div>
                    )}
                    <UnresolvedRunEffects outcome={outcome} />
                  </>
                )}
              </div>
            )}
            {narrative.run.status === "running" ? (
              <ReplyWait
                waiting={rows.length === 0 && !hasRunDetails}
                styles={[rc.box, rc.gutter, rc.messageTextStart]}
              />
            ) : (
              rows.length === 0 &&
              !hasRunDetails && (
                <p {...stylex.props(rc.box, rc.gutter, vocab.muted, typeStep.uiSm)}>
                  {t("agent.runTree.material.empty")}
                </p>
              )
            )}
          </>
        }
        rows={rows}
        ctx={ctx}
        sessionId={narrative.run.sessionId}
        isRunning={agentRunIsRunning(narrative.run)}
      />
      <AgentJumpToBottom
        reader={reader}
        placement="reader-footer"
        pending={fullWidth || inspecting ? pendingJump : undefined}
      />
    </TranscriptReadingSurface>
  );
}
