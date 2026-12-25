import * as stylex from "@stylexjs/stylex";
import {
  useCallback,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type Ref,
} from "react";
import {
  Glance,
  GlanceRow,
  GlanceSection,
  isConcealed,
  Popover,
  Steps,
  Tooltip,
  useCopy,
} from "@flame/ui";
import { layout, radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useLocale, useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/index";
import { StatusDot } from "@/ui/atoms/status-dot";
import { iconGlyph } from "@/ui/icons/index";
import { Slot } from "@/extensions/host/Slot";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import {
  unreadChildFailures,
  useActiveSession,
  useChildFailureReads,
  type AgentSessionSummary,
} from "@/features/agent/public/session";
import {
  describeRunFailure,
  hasRunOutcomeDetails,
  isAgentRunFailure,
  useCurrentRootMaterial,
  usePendingRunInputs,
} from "@/features/agent/public/run";
import { pendingRunInputTitle } from "@/features/agent/public/runPresentation";
import {
  useActiveConversationRows,
  useEarlierHistoryCursor,
} from "@/features/agent/public/conversation";
import { useActiveSessionPlan } from "@/features/agent/public/sessionMaterial";
import { MessageAttachments } from "@/features/chat/public/message/rendering";
import { delegatedRunSummary, SubagentStopButton } from "@/features/chat/public/message/subagents";
import { InlineToolResult, useStandaloneToolResult } from "@/features/chat/public/tools/rendering";
import { useActiveGoalMaterial } from "@/features/goal/public/goals";
import { useRendererTitle } from "@/features/plugins/public/renderers";
import type { CommandMenuAction } from "@/features/command/public/commands";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import {
  openShellOutput,
  ShellStopButton,
  useRunningShells,
} from "@/features/shells/public/shells";
import { openWorkspaceSubagentRun } from "@/features/workspace/public/navigation";
import { useOpenRequest } from "@/features/workspace/public/useOpenRequest";
import { useShowTranscript } from "@/features/workspace/public/useShowTranscript";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { EnvironmentRows } from "./SessionEnvironment";
import { taskOverviewEvidence } from "./taskOverviewEvidence";
import { formatTaskHandoff } from "./taskHandoff";
import { useHistoryLoading } from "./historyLoading";

const styles = stylex.create({
  trigger: { position: "relative" },
  mark: { position: "absolute", insetBlockStart: space.s0_5, insetInlineEnd: space.s0_5 },
  popup: {
    "--layout-menu-inset": space.s1_5,
    "--menu-item-radius": `max(0px, calc(${radius.floatingPanel} - ${layout.menuInset}))`,
    display: "flex",
    flexDirection: "column",
    width: "min(22rem, var(--available-width))",
    maxHeight: "min(40rem, var(--available-height))",
    overflow: "hidden",
    borderRadius: radius.floatingPanel,
  },
  // A step of one line is as high as the other rows.
  steps: {
    "--layout-content-gap": "calc(var(--menu-row-height) - 1lh)",
    paddingInline: space.s2,
    paddingBlock: "calc((var(--menu-row-height) - 1lh) / 2)",
  },
  sources: { paddingInline: space.s2, paddingBlock: space.s1 },
});

export interface TaskOverviewHandle {
  /** Opens the overview, where there is a place to open it from. */
  prepare(): CommandMenuAction | null;
}

/** What a task has come to, over the conversation it belongs to. */
export function TaskOverview({ ref }: { ref?: Ref<TaskOverviewHandle> }) {
  const t = useT();
  const session = useActiveSession();
  const failureReads = useChildFailureReads();
  const waiting = session ? unreadChildFailures(session, failureReads).length > 0 : false;
  const running = useRunningShells().length;
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const glance = useRef<HTMLDivElement>(null);
  const left = useRef(false);
  const leave = useCallback(() => {
    left.current = true;
    setOpen(false);
  }, []);
  const change = (next: boolean) => {
    if (next) left.current = false;
    setOpen(next);
  };
  useImperativeHandle(ref, () => ({
    prepare: () => (trigger.current && !isConcealed(trigger.current) ? () => change(true) : null),
  }));
  const title = t("taskOverview.title");
  const note = waiting
    ? t("workIndex.section.pending")
    : running > 0
      ? t("shells.count", { count: running })
      : undefined;
  return (
    <Popover open={open} onOpenChange={change}>
      <Tooltip.Button
        ref={trigger}
        placement="bottom"
        aria-label={note ? `${title} · ${note}` : title}
        variant="ghost"
        size="sm"
        isIconOnly
        {...stylex.props(styles.trigger)}
      >
        <Icon name="clipboard-list" />
        {/* The header already says when the turn waits. */}
        {note && (
          <StatusDot
            tone={waiting ? "waiting" : "idle"}
            className={stylex.props(styles.mark).className}
          />
        )}
      </Tooltip.Button>
      <Popover.Content
        aria-label={title}
        placement="bottom end"
        offset={6}
        initialFocus={glance}
        finalFocus={() => !left.current}
        className={stylex.props(styles.popup).className}
      >
        {session && (
          <Glance ref={glance} opener={trigger} onLeave={leave}>
            <Overview session={session} />
          </Glance>
        )}
      </Popover.Content>
    </Popover>
  );
}

function Overview({ session }: { session: AgentSessionSummary }) {
  const t = useT();
  const locale = useLocale();
  const workspace = useWorkspace();
  const showTranscript = useShowTranscript();
  const [, setReveal] = useTranscriptReveal();
  const openRequest = useOpenRequest();

  const failureReads = useChildFailureReads();
  const available = useRuntimeCommandsAvailable();
  const inputs = usePendingRunInputs();
  const unread = available && inputs.error;
  const requests = unread
    ? []
    : (inputs.data ?? [])
        .filter(({ sessionId }) => sessionId === session.id)
        .map((input) => ({ input, title: pendingRunInputTitle(t, input) }));
  const childFailures = unreadChildFailures(session, failureReads).map(({ runId, taskLabel }) => ({
    runId,
    title: taskLabel || t("agent.runTree.delegated.one"),
  }));
  const root = useCurrentRootMaterial();
  const failure =
    root.runId && root.status === "finished" && isAgentRunFailure(root.outcome)
      ? { runId: root.runId, outcome: root.outcome }
      : undefined;

  const plan = useActiveSessionPlan();
  const steps = plan?.steps ?? [];
  const goal = useActiveGoalMaterial().value?.current;
  const shells = useRunningShells();

  const rows = useActiveConversationRows();
  const evidence = useMemo(() => taskOverviewEvidence(rows), [rows]);
  const resolveRenderer = useStandaloneToolResult();
  const rendererTitle = useRendererTitle();
  const outputs = useMemo(
    () =>
      evidence.successfulTools.flatMap((tool) => {
        const renderer = resolveRenderer(tool)?.renderer;
        return renderer ? [{ tool, renderer }] : [];
      }),
    [evidence.successfulTools, resolveRenderer],
  );
  const hasEarlier = useEarlierHistoryCursor() !== null;
  const history = useHistoryLoading();

  const copyLabel = t("taskOverview.handoff.copy");
  const copyHandoff = useCopy(
    () =>
      formatTaskHandoff(
        {
          session,
          run: root,
          rows,
          hasEarlier,
          goal: goal?.objective,
          plan,
          pending: [...requests, ...childFailures].map(({ title }) => title),
          pendingUnavailable: !inputs.isCurrent,
          cached: !available,
          outputs: outputs.map(({ tool, renderer }) => ({ tool, title: rendererTitle(renderer) })),
        },
        t,
        locale,
        new Date(),
      ),
    copyLabel,
  );

  return (
    <>
      {(requests.length > 0 || childFailures.length > 0 || failure || unread) && (
        <GlanceSection title={t("workIndex.section.pending")}>
          {requests.map(({ input, title }) => (
            <GlanceRow
              key={input.itemId}
              icon={iconGlyph(input.type === "question" ? "question" : "shield")}
              label={<bdi>{title}</bdi>}
              title={title}
              disabled={!inputs.isCurrent}
              onPress={(origin) => openRequest?.(input, origin)}
            />
          ))}
          {childFailures.map(({ runId, title }) => (
            <GlanceRow
              key={runId}
              icon={iconGlyph("bot")}
              tone="danger"
              label={<bdi>{title}</bdi>}
              title={title}
              meta={t("agent.runTree.status.error")}
              onPress={(origin) => {
                setReveal?.({ kind: "childFailure", sessionId: session.id, runId });
                openWorkspaceSubagentRun(workspace, runId, origin);
              }}
            />
          ))}
          {failure && (
            <GlanceRow
              icon={iconGlyph("circle-alert")}
              tone="danger"
              label={describeRunFailure(t, failure.outcome).headline}
              title={describeRunFailure(t, failure.outcome).headline}
              onPress={
                hasRunOutcomeDetails(failure.outcome) && setReveal
                  ? () => {
                      showTranscript(session.id);
                      setReveal({
                        kind: "runOutcome",
                        sessionId: session.id,
                        runId: failure.runId,
                      });
                    }
                  : undefined
              }
            />
          )}
          {unread && (
            <GlanceRow
              icon={iconGlyph("refresh")}
              tone="warning"
              label={t("workIndex.pending.loadFailed")}
              meta={t("common.retry")}
              isPending={inputs.isFetching}
              stays
              onPress={() => void inputs.refetch()}
            />
          )}
        </GlanceSection>
      )}
      {steps.length > 0 && (
        <GlanceSection title={t("taskOverview.plan")}>
          <Steps resting={root.status !== "running"} {...stylex.props(styles.steps, typeStep.uiMd)}>
            {steps.map(({ id, status, description }) => (
              <Steps.Item key={id} status={status} label={t(`taskOverview.step.${status}`)}>
                {description}
              </Steps.Item>
            ))}
          </Steps>
        </GlanceSection>
      )}
      {(shells.length > 0 || evidence.running.length > 0) && (
        <GlanceSection title={t("taskOverview.running")}>
          {evidence.running.map(({ narrative: { run }, ordinal, siblingCount, taskLabel }) => {
            const { label } = delegatedRunSummary(t, run, ordinal, siblingCount, taskLabel);
            return (
              <GlanceRow
                key={run.id}
                icon={iconGlyph("bot")}
                label={<bdi>{label}</bdi>}
                title={label}
                actions={<SubagentStopButton run={run} runLabel={label} />}
                onPress={(origin) => openWorkspaceSubagentRun(workspace, run.id, origin)}
              />
            );
          })}
          {shells.map((shell) => (
            <GlanceRow
              key={shell.id}
              icon={iconGlyph("terminal")}
              label={<bdi>{shell.title}</bdi>}
              title={shell.title}
              actions={<ShellStopButton shell={shell} />}
              onPress={(origin) => openShellOutput(workspace, shell, origin)}
            />
          ))}
        </GlanceSection>
      )}
      {session.workspace.path && (
        <GlanceSection title={t("taskOverview.folder")}>
          <EnvironmentRows folder={session.workspace} />
          <Slot name="session.summary.changes" />
          <Slot name="session.summary" />
        </GlanceSection>
      )}
      {outputs.length > 0 && (
        <GlanceSection title={t("taskOverview.results")}>
          <Few items={outputs} count={4}>
            {(shown) =>
              shown.map(({ tool, renderer }) => (
                <InlineToolResult key={tool.id} tool={tool} renderer={renderer} />
              ))
            }
          </Few>
        </GlanceSection>
      )}
      {evidence.sources.length > 0 && (
        <GlanceSection title={t("taskOverview.sources")}>
          <Few items={evidence.sources} count={6}>
            {(shown) => (
              <div {...stylex.props(styles.sources)}>
                <MessageAttachments items={shown} pictures="small" />
              </div>
            )}
          </Few>
        </GlanceSection>
      )}
      {(hasEarlier || root.runId) && (
        <GlanceSection>
          {hasEarlier && (
            <GlanceRow
              icon={iconGlyph("history")}
              tone={history.status === "failed" ? "warning" : undefined}
              label={t(
                history.status === "failed"
                  ? "chat.history.earlierFailed"
                  : "chat.history.loadEarlier",
              )}
              meta={history.status === "failed" ? t("common.retry") : undefined}
              isPending={history.status === "loading"}
              stays
              onPress={history.load}
            />
          )}
          {root.runId && (
            <GlanceRow icon={iconGlyph("copy")} label={copyLabel} stays onPress={copyHandoff} />
          )}
        </GlanceSection>
      )}
    </>
  );
}

/** The first of many, and a row that brings the others. */
function Few<Item>({
  items,
  count,
  children,
}: {
  items: readonly Item[];
  count: number;
  children(shown: readonly Item[]): ReactNode;
}) {
  const t = useT();
  const [all, setAll] = useState(false);
  const rest = items.length - count;
  // A row for a single one would take the place that one needs.
  const cut = !all && rest > 1;
  return (
    <>
      {children(cut ? items.slice(0, count) : items)}
      {cut && (
        <GlanceRow
          icon={iconGlyph("chevron-down")}
          label={t("taskOverview.more", { count: rest })}
          stays
          onPress={() => setAll(true)}
        />
      )}
    </>
  );
}
