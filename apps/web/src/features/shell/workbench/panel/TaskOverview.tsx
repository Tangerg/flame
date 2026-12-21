import * as stylex from "@stylexjs/stylex";
import { useCallback, useMemo, useState } from "react";
import {
  Button,
  Disclosure,
  Metadata,
  Panel,
  PanelSection,
  RecordButton,
  RecordGroup,
  RecordSummary,
  Tooltip,
  handoffFocus,
  useCopy,
  vocab,
} from "@flame/ui";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useLocale, useT } from "@/lib/i18n/index";
import { fmtTokens } from "@/lib/format";
import { Icon } from "@/ui/index";
import { type IconName } from "@/ui/icons/index";
import { DataError } from "@/ui/atoms/data-error";
import { StatusDot } from "@/ui/atoms/status-dot";
import { Slot } from "@/extensions/host/Slot";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import {
  unreadChildFailures,
  useActiveSession,
  useChildFailureReads,
} from "@/features/agent/public/session";
import {
  describeSessionProblem,
  hasRunOutcomeDetails,
  isAgentRunFailure,
  runFailureProblem,
  useCurrentRootMaterial,
  usePendingRunInputs,
} from "@/features/agent/public/run";
import {
  agentRunPresentationState,
  agentRunStatusLabel,
  pendingRunInputTitle,
} from "@/features/agent/public/runPresentation";
import {
  useActiveConversationRows,
  useEarlierHistoryCursor,
} from "@/features/agent/public/conversation";
import { useActiveSessionPlan } from "@/features/agent/public/sessionMaterial";
import { type PlanStep } from "@/features/agent/public/sessionView";
import { useContextUsage } from "@/features/chat/public/contextUsage";
import {
  AttachmentBlock,
  ImageBlock,
  ReferenceBlock,
} from "@/features/chat/public/message/rendering";
import { delegatedRunSummary } from "@/features/chat/public/message/subagents";
import { InlineToolResult, useStandaloneToolResult } from "@/features/chat/public/tools/rendering";
import { useActiveGoalMaterial } from "@/features/goal/public/goals";
import { useRendererTitle } from "@/features/plugins/public/renderers";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useOpenRequest } from "@/features/workspace/public/useOpenRequest";
import { useShowTranscript } from "@/features/workspace/public/useShowTranscript";
import {
  collapseWorkspaceDock,
  openWorkspaceSubagentRun,
  openWorkspaceViewInDock,
  useWorkspaceDock,
} from "@/features/workspace/public/navigation";
import { EnvironmentDetails } from "./SessionEnvironment";
import { taskOverviewEvidence, type TaskSource } from "./taskOverviewEvidence";
import { formatTaskHandoff } from "./taskHandoff";
import { useHistoryLoading } from "./historyLoading";

export const TASK_OVERVIEW_ID = "task-overview";
export const TASK_OVERVIEW_ICON = "clipboard-list";

const RESULT_BATCH = 3;

function sourceRow({ id, block, imageNumber }: TaskSource) {
  if (block.kind === "attachment") return <AttachmentBlock key={id} file={block} />;
  return block.kind === "image" ? (
    <ImageBlock key={id} mime={block.mime} data={block.data} imageNumber={imageNumber} record />
  ) : (
    <ReferenceBlock key={id} label={block.label} text={block.text} record />
  );
}

const styles = stylex.create({
  summary: {
    "--layout-section-gap": space.s4,
    "--layout-content-gap": space.s2,
    "--layout-row-padding": space.s2,
    "--disclosure-row-padding": space.s1,
  },
  trigger: { position: "relative" },
  attention: { position: "absolute", insetBlockStart: space.s0_5, insetInlineEnd: space.s0_5 },
  steps: { listStyle: "none", padding: 0, margin: 0, display: "grid", gap: space.s2 },
  leadingAction: { "--ghost-hang": 1 },
  history: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s2,
  },
  usage: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    justifyContent: "space-between",
    columnGap: space.s3,
    rowGap: space.s1,
    margin: 0,
  },
  usageValue: { margin: 0, minInlineSize: 0, overflowWrap: "anywhere" },
  step: { display: "flex", alignItems: "flex-start", gap: space.s2, overflowWrap: "anywhere" },
  stepDone: { color: color.muted },
  stepMark: { color: color.muted },
  stepMarkActive: { color: color.accentSoftForeground },
  text: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

// The plan reader's marks, so one Plan reads the same above the draft and in the overview.
const STEP_MARKS = {
  completed: "circle-check",
  in_progress: "circle-dot",
  pending: "circle",
} as const satisfies Record<PlanStep["status"], IconName>;

export function TaskOverviewAction({ onReturn }: { onReturn?: () => void }) {
  const t = useT();
  const workspace = useWorkspace();
  const dock = useWorkspaceDock();
  const session = useActiveSession();
  const childFailureReads = useChildFailureReads();
  const hasChildFailure = Boolean(
    session && unreadChildFailures(session, childFailureReads).length,
  );
  const open = dock.open && dock.activeViewId === TASK_OVERVIEW_ID;
  const title = t("taskOverview.title");
  const label = hasChildFailure ? `${title} · ${t("workIndex.section.pending")}` : title;
  return (
    <Tooltip.Button
      placement="bottom"
      aria-label={label}
      aria-expanded={open}
      onClick={(event) => {
        if (!open) openWorkspaceViewInDock(workspace, TASK_OVERVIEW_ID, event.currentTarget);
        else if (onReturn) onReturn();
        else collapseWorkspaceDock(workspace);
      }}
      variant={open ? "tertiary" : "ghost"}
      size="sm"
      isIconOnly
      {...stylex.props(styles.trigger)}
    >
      <Icon name={TASK_OVERVIEW_ICON} size="md" />
      {/* The header's run status already says when the turn waits. */}
      {hasChildFailure && (
        <StatusDot tone="waiting" className={stylex.props(styles.attention).className} />
      )}
    </Tooltip.Button>
  );
}

export function TaskOverview() {
  const t = useT();
  const locale = useLocale();
  const workspace = useWorkspace();
  const session = useActiveSession();
  const childFailureReads = useChildFailureReads();
  const childFailures = session ? unreadChildFailures(session, childFailureReads) : [];
  const inputs = usePendingRunInputs();
  const available = useRuntimeCommandsAvailable();
  const inputFailure = available ? inputs.error : null;
  const pendingInputs = inputFailure
    ? []
    : (inputs.data?.filter(({ sessionId }) => sessionId === session?.id) ?? []);
  const root = useCurrentRootMaterial();
  const rows = useActiveConversationRows();
  const hasEarlier = useEarlierHistoryCursor() !== null;
  const history = useHistoryLoading();
  const historyControl = useCallback((button: HTMLButtonElement | null) => {
    if (!button) return;
    return () => {
      handoffFocus(button, button.closest<HTMLElement>('[role="tabpanel"], [role="region"]'));
    };
  }, []);
  const plan = useActiveSessionPlan();
  const goal = useActiveGoalMaterial().value?.current;
  const context = useContextUsage();
  const [, setReveal] = useTranscriptReveal();
  const openRequest = useOpenRequest();
  const showTranscript = useShowTranscript();
  const resolveRenderer = useStandaloneToolResult();
  const rendererTitle = useRendererTitle();
  const evidence = useMemo(() => taskOverviewEvidence(rows), [rows]);
  const [resultLimit, setResultLimit] = useState(RESULT_BATCH);
  const outputs = useMemo(
    () =>
      evidence.successfulTools.flatMap((tool) => {
        const renderer = resolveRenderer(tool)?.renderer;
        return renderer ? [{ tool, renderer }] : [];
      }),
    [evidence.successfulTools, resolveRenderer],
  );

  const steps = plan?.steps ?? [];
  const requests = pendingInputs.map((input) => ({ input, title: pendingRunInputTitle(t, input) }));
  const failures = childFailures.map(({ runId, taskLabel }) => ({
    runId,
    title: t("taskOverview.childFailure", {
      task: taskLabel || t("agent.runTree.delegated.one"),
    }),
  }));
  const copyLabel = t("taskOverview.handoff.copy");
  const copyHandoff = useCopy(
    () =>
      session
        ? formatTaskHandoff(
            {
              session,
              run: root,
              rows,
              hasEarlier,
              goal: goal?.objective,
              plan,
              pending: [...requests, ...failures].map(({ title }) => title),
              pendingUnavailable: !inputs.isCurrent,
              cached: !available,
              outputs: outputs.map(({ tool, renderer }) => ({
                tool,
                title: rendererTitle(renderer),
              })),
            },
            t,
            locale,
            new Date(),
          )
        : "",
    copyLabel,
  );
  const canCopy =
    !!session &&
    (!!root.runId || !!goal || steps.length > 0 || requests.length > 0 || failures.length > 0);
  const folder = session?.workspace;
  const latestFinishedRun =
    session && root.runId && root.status === "finished"
      ? { sessionId: session.id, runId: root.runId, outcome: root.outcome }
      : null;
  const outcome = latestFinishedRun?.outcome;
  const outcomeTitle =
    outcome?.type === "completed" && outcome.unresolvedEffects?.length
      ? t("agent.unresolved.summary")
      : agentRunStatusLabel(
          t,
          agentRunPresentationState({ status: "finished", outcome: outcome ?? null }),
        );
  const outcomeReason = isAgentRunFailure(outcome)
    ? describeSessionProblem(t, runFailureProblem(outcome)).headline
    : outcome?.type === "canceled"
      ? outcome.detail
      : undefined;
  const hasEvidence =
    pendingInputs.length ||
    inputFailure ||
    childFailures.length ||
    goal ||
    steps.length ||
    evidence.sources.length ||
    outputs.length ||
    hasEarlier ||
    evidence.running.length ||
    folder?.path ||
    latestFinishedRun ||
    context;
  const readStatus = !available
    ? t(hasEvidence ? "taskOverview.handoff.cached" : "runtime.connection.unavailable")
    : session && !inputs.isCurrent && !inputFailure
      ? t("taskOverview.pendingRefreshing")
      : undefined;

  return (
    <Panel label={t("taskOverview.title")} className={stylex.props(styles.summary).className}>
      <Metadata role="status" aria-atomic="true" className={readStatus ? undefined : "sr-only"}>
        {readStatus}
      </Metadata>
      {session && (pendingInputs.length > 0 || childFailures.length > 0 || inputFailure) && (
        <PanelSection
          title={t(
            childFailures.length || inputFailure
              ? "workIndex.section.pending"
              : "taskOverview.awaiting",
          )}
        >
          <RecordGroup variant="list" hidden={!pendingInputs.length && !childFailures.length}>
            {requests.map(({ input, title }) => (
              <RecordButton
                key={input.itemId}
                disabled={!inputs.isCurrent}
                onClick={({ currentTarget }) => openRequest?.(input, currentTarget)}
              >
                <RecordSummary title={<bdi>{title}</bdi>} />
              </RecordButton>
            ))}
            {failures.map(({ runId, title }) => (
              <RecordButton
                key={runId}
                onClick={({ currentTarget }) => {
                  setReveal?.({ kind: "childFailure", sessionId: session.id, runId });
                  openWorkspaceSubagentRun(workspace, runId, currentTarget);
                }}
              >
                <RecordSummary title={<bdi>{title}</bdi>} />
              </RecordButton>
            ))}
          </RecordGroup>
          {inputFailure && (
            <DataError
              failure={inputFailure}
              title={t("workIndex.pending.loadFailed")}
              sub=""
              size="compact"
              align="start"
              onRetry={() => void inputs.refetch()}
            />
          )}
        </PanelSection>
      )}
      {latestFinishedRun &&
        (hasRunOutcomeDetails(outcome) && setReveal ? (
          <RecordGroup variant="list">
            <RecordButton
              onClick={() => {
                showTranscript(latestFinishedRun.sessionId);
                setReveal({
                  kind: "runOutcome",
                  sessionId: latestFinishedRun.sessionId,
                  runId: latestFinishedRun.runId,
                });
              }}
            >
              <RecordSummary
                title={outcomeTitle}
                description={
                  outcomeReason && outcomeReason !== t("runError.unknown") ? (
                    <bdi>{outcomeReason}</bdi>
                  ) : undefined
                }
              />
            </RecordButton>
          </RecordGroup>
        ) : (
          <Metadata>{outcomeTitle}</Metadata>
        ))}
      {(goal || steps.length > 0) && (
        <PanelSection title={t("taskOverview.plan")}>
          {goal && (
            <p dir="auto" {...stylex.props(styles.text)}>
              {goal.objective}
            </p>
          )}
          {steps.length > 0 && (
            <ul {...stylex.props(styles.steps)}>
              {steps.map((step) => (
                <li
                  key={step.id}
                  {...stylex.props(styles.step, step.status === "completed" && styles.stepDone)}
                >
                  <span
                    role="img"
                    aria-label={t(`taskOverview.step.${step.status}`)}
                    {...stylex.props(
                      vocab.firstLine,
                      styles.stepMark,
                      step.status === "in_progress" && styles.stepMarkActive,
                    )}
                  >
                    <Icon name={STEP_MARKS[step.status]} size="md" />
                  </span>
                  <bdi>{step.description}</bdi>
                </li>
              ))}
            </ul>
          )}
        </PanelSection>
      )}
      <Slot name="session.summary.changes" />
      <Slot name="session.summary" />
      {evidence.sources.length > 0 && (
        <PanelSection title={t("taskOverview.sources")}>
          <RecordGroup variant="list">
            {evidence.sources.slice(0, RESULT_BATCH).map(sourceRow)}
          </RecordGroup>
          {evidence.sources.length > RESULT_BATCH && (
            <Disclosure>
              <Disclosure.Heading>
                <Disclosure.Trigger>
                  {t("taskOverview.moreSources")}
                  <Disclosure.Indicator />
                </Disclosure.Trigger>
              </Disclosure.Heading>
              <Disclosure.Content>
                <Disclosure.Body>
                  <RecordGroup variant="list">
                    {evidence.sources.slice(RESULT_BATCH).map(sourceRow)}
                  </RecordGroup>
                </Disclosure.Body>
              </Disclosure.Content>
            </Disclosure>
          )}
        </PanelSection>
      )}
      {outputs.length > 0 && (
        <PanelSection title={t("taskOverview.results")}>
          {outputs.slice(0, resultLimit).map(({ tool, renderer }) => (
            <InlineToolResult key={tool.id} tool={tool} renderer={renderer} />
          ))}
          {outputs.length > resultLimit && (
            <Button
              className={stylex.props(styles.leadingAction).className}
              onClick={() => setResultLimit(resultLimit + RESULT_BATCH)}
              variant="ghost"
              size="sm"
            >
              {t("taskOverview.moreResults")}
            </Button>
          )}
        </PanelSection>
      )}
      {hasEarlier && (
        <div {...stylex.props(styles.history)}>
          <Button
            {...stylex.props(styles.leadingAction)}
            ref={historyControl}
            disabled={history.status === "loading"}
            onClick={history.load}
            variant="ghost"
            size="sm"
          >
            {t("chat.history.loadEarlier")}
          </Button>
          <Metadata role="status">
            {t(
              history.status === "failed"
                ? "chat.history.earlierFailed"
                : history.status === "loading"
                  ? "common.loading"
                  : "taskOverview.loadedHistory",
            )}
          </Metadata>
        </div>
      )}
      {evidence.running.length > 0 && (
        <PanelSection title={t("taskOverview.running")}>
          <RecordGroup variant="list">
            {evidence.running.map(({ narrative, ordinal, siblingCount, taskLabel }) => (
              <RecordButton
                key={narrative.run.id}
                onClick={({ currentTarget }) =>
                  openWorkspaceSubagentRun(workspace, narrative.run.id, currentTarget)
                }
              >
                <RecordSummary
                  title={
                    <bdi>
                      {
                        delegatedRunSummary(t, narrative.run, ordinal, siblingCount, taskLabel)
                          .label
                      }
                    </bdi>
                  }
                />
              </RecordButton>
            ))}
          </RecordGroup>
        </PanelSection>
      )}
      {folder?.path && (
        <PanelSection title={t("session.environment.label")}>
          <EnvironmentDetails
            workspaceId={folder.id}
            path={folder.path}
            available={folder.availability === "available"}
          />
        </PanelSection>
      )}
      {context && (
        <dl {...stylex.props(styles.usage, typeStep.uiSm)}>
          <dt {...stylex.props(vocab.muted)}>{t("taskOverview.context")}</dt>
          <dd {...stylex.props(styles.usageValue, vocab.figures)}>
            <bdi
              title={t("context.usage.statusLeft", {
                percent: context.percent,
                remaining: context.remainingPercent,
              })}
            >
              {context.percent}%
            </bdi>
            <span {...stylex.props(vocab.muted)}>
              {" · "}
              {t("context.usage.tooltip", {
                used: fmtTokens(context.usedTokens),
                window: fmtTokens(context.windowTokens),
              })}
            </span>
          </dd>
        </dl>
      )}
      {!hasEvidence && !readStatus && (
        <p {...stylex.props(styles.text, vocab.muted)}>{t("taskOverview.empty")}</p>
      )}
      {canCopy && (
        <div>
          <Button
            variant="ghost"
            size="sm"
            onClick={copyHandoff}
            {...stylex.props(styles.leadingAction)}
          >
            <Icon name="copy" size="sm" />
            {copyLabel}
          </Button>
        </div>
      )}
    </Panel>
  );
}
