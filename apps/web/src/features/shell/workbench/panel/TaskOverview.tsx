import * as stylex from "@stylexjs/stylex";
import { useMemo, useState } from "react";
import {
  Button,
  Panel,
  PanelSection,
  RecordBody,
  RecordButton,
  RecordGroup,
  RecordSummary,
  vocab,
} from "@flame/ui";
import { usePanelHostDensity } from "@flame/ui/panel";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { fmtTokens } from "@/lib/format";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useActiveSession, useActiveSessionId } from "@/features/agent/public/session";
import {
  useActiveConversationRows,
  useEarlierHistoryCursor,
} from "@/features/agent/public/conversation";
import { useActiveSessionPlan } from "@/features/agent/public/sessionMaterial";
import { useContextUsage } from "@/features/chat/public/contextUsage";
import { approvalHeadline } from "@/features/chat/public/message/rendering";
import { delegatedRunSummary } from "@/features/chat/public/message/subagents";
import { InlineToolResult, useStandaloneToolResult } from "@/features/chat/public/tools/rendering";
import { useActiveGoalMaterial } from "@/features/goal/public/goals";
import { useChangedFiles } from "@/features/workspace/public/queries";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import {
  collapseWorkspaceDock,
  openWorkspaceSubagentRun,
  openWorkspaceViewAtPath,
  openWorkspaceViewInDock,
  selectWorkspaceChat,
  useWorkspaceDock,
} from "@/features/workspace/public/navigation";
import { EnvironmentDetails } from "./SessionEnvironment";
import { taskOverviewEvidence } from "./taskOverviewEvidence";
import { useHistoryLoading } from "./useHistoryLoading";

export const TASK_OVERVIEW_ID = "task-overview";

const RESULT_BATCH = 3;

const styles = stylex.create({
  steps: { listStyle: "none", padding: 0, margin: 0, display: "grid", gap: space.s2 },
  leadingAction: { "--ghost-hang": 1 },
  step: {
    display: "flex",
    alignItems: "baseline",
    justifyContent: "space-between",
    gap: space.s2,
    overflowWrap: "anywhere",
  },
  text: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

export function TaskOverviewAction() {
  const t = useT();
  const workspace = useWorkspace();
  const dock = useWorkspaceDock();
  const open = dock.activeViewId === TASK_OVERVIEW_ID;
  return (
    <Button
      size="sm"
      aria-expanded={open}
      onClick={(event) => {
        if (open) collapseWorkspaceDock(workspace);
        else openWorkspaceViewInDock(workspace, TASK_OVERVIEW_ID, event.currentTarget);
      }}
    >
      {t("taskOverview.title")}
    </Button>
  );
}

export function TaskOverview() {
  const t = useT();
  const workspace = useWorkspace();
  const session = useActiveSession();
  const sessionId = useActiveSessionId();
  const rows = useActiveConversationRows();
  const before = useEarlierHistoryCursor();
  const history = useHistoryLoading(sessionId);
  const plan = useActiveSessionPlan();
  const goal = useActiveGoalMaterial().value;
  const context = useContextUsage();
  const diffViews = useWorkspaceViews().filter((view) => view.material === "diff");
  const changedFiles = useChangedFiles();
  const diff = diffViews.length === 1 && changedFiles?.length ? diffViews[0] : undefined;
  const [, setReveal] = useTranscriptReveal();
  const fullPane = usePanelHostDensity() === "page";
  const resolveRenderer = useStandaloneToolResult();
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
  const folder = session?.workspace;
  const hasEvidence =
    evidence.awaiting.length ||
    goal ||
    steps.length ||
    outputs.length ||
    diff ||
    before ||
    evidence.running.length ||
    folder?.path ||
    context;

  return (
    <Panel label={t("taskOverview.title")}>
      {evidence.awaiting.length > 0 && session && (
        <PanelSection title={t("taskOverview.awaiting")}>
          <RecordGroup variant="list">
            {evidence.awaiting.map(({ block, itemId, messageId, runId }) => (
              <RecordButton
                key={itemId}
                onClick={({ currentTarget }) => {
                  if (runId) {
                    openWorkspaceSubagentRun(workspace, runId, currentTarget);
                    return;
                  }
                  setReveal?.({
                    kind: "interrupt",
                    sessionId: session.id,
                    itemId,
                    messageId,
                    origin: currentTarget.ownerDocument.activeElement,
                  });
                  if (fullPane) selectWorkspaceChat(workspace, "hide-dock");
                }}
              >
                <RecordSummary
                  title={
                    <bdi>
                      {block.kind === "question"
                        ? block.questions[0]?.prompt || t("question.action.open")
                        : approvalHeadline(t, block.tool.name, block.tool.category)}
                    </bdi>
                  }
                />
              </RecordButton>
            ))}
          </RecordGroup>
        </PanelSection>
      )}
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
                <li key={step.id} {...stylex.props(styles.step)}>
                  <bdi>{step.text}</bdi>
                  <span {...stylex.props(typeStep.uiSm, vocab.muted, vocab.hold)}>
                    {t(`taskOverview.step.${step.status}`)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </PanelSection>
      )}
      {(outputs.length > 0 || diff || before) && (
        <PanelSection title={t("taskOverview.results")}>
          {outputs.slice(0, resultLimit).map(({ tool, renderer }) => (
            <InlineToolResult key={tool.id} tool={tool} renderer={renderer} />
          ))}
          {outputs.length > resultLimit && (
            <Button
              size="sm"
              className={stylex.props(styles.leadingAction).className}
              onClick={() => setResultLimit(resultLimit + RESULT_BATCH)}
            >
              {t("taskOverview.moreResults")}
            </Button>
          )}
          {diff && (
            <RecordGroup variant="list">
              <RecordButton
                onClick={({ currentTarget }) =>
                  openWorkspaceViewAtPath(workspace, diff.id, "", currentTarget)
                }
              >
                <RecordSummary title={t("taskOverview.changes")} />
              </RecordButton>
            </RecordGroup>
          )}
          {before && (
            <>
              {history.status === "failed" && (
                <p role="status" {...stylex.props(styles.text, typeStep.uiSm, vocab.muted)}>
                  {t("chat.history.earlierFailed")}
                </p>
              )}
              <Button
                size="sm"
                className={stylex.props(styles.leadingAction).className}
                disabled={history.status === "loading"}
                onClick={() => history.load(false)}
              >
                {t(history.status === "loading" ? "common.loading" : "chat.history.loadEarlier")}
              </Button>
            </>
          )}
        </PanelSection>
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
          <EnvironmentDetails path={folder.path} available={folder.availability === "available"} />
        </PanelSection>
      )}
      {context && (
        <PanelSection title={t("taskOverview.context")}>
          <RecordBody>
            <bdi>{context.percent}%</bdi>
            {" · "}
            {t("context.usage.tooltip", {
              used: fmtTokens(context.usedTokens),
              window: fmtTokens(context.windowTokens),
            })}
          </RecordBody>
        </PanelSection>
      )}
      {!hasEvidence && <p {...stylex.props(styles.text, vocab.muted)}>{t("taskOverview.empty")}</p>}
    </Panel>
  );
}
