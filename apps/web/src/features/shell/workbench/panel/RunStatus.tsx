import * as stylex from "@stylexjs/stylex";
import { StatusDot } from "@/ui/atoms/status-dot";
import { durationText } from "@/lib/format";
import {
  describeSessionProblem,
  isAgentRunFailure,
  runFailureProblem,
  useCurrentRootMaterial,
} from "@/features/agent/public/run";
import {
  agentRunPresentationState,
  type AgentRunPresentationState,
} from "@/features/agent/public/runPresentation";
import { openWorkspaceViewInDock } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useElapsedMillis } from "@/lib/useElapsedMillis";
import { useT } from "@/lib/i18n/index";
import { Button, Tooltip } from "@flame/ui";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { TASK_OVERVIEW_ID } from "./TaskOverview";

const styles = stylex.create({
  label: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1_5,
    flexShrink: 0,
    whiteSpace: "nowrap",
    color: color.fgMuted,
  },
  readout: { paddingInline: space.s2, fontWeight: weight.medium },
});

const statusKeys = {
  running: "session.status.running",
  waiting: "session.status.waiting",
  error: "agent.runOutcome.failed",
  canceled: "agent.runOutcome.canceled",
  unconfirmed: "agent.runOutcome.ended",
  finished: "agent.runOutcome.ended",
} as const satisfies Record<AgentRunPresentationState, string>;

export function RunStatus({ sessionId }: { sessionId: string }) {
  const t = useT();
  const workspace = useWorkspace();
  const [, setReveal] = useTranscriptReveal();
  const { runId, running, status, startedAt, maxModelCalls, outcome } = useCurrentRootMaterial();
  const elapsed = useElapsedMillis(running ? startedAt : null);
  if (!runId || status === "idle") return null;

  const state = agentRunPresentationState({ status, outcome });
  const failure = isAgentRunFailure(outcome)
    ? describeSessionProblem(t, runFailureProblem(outcome)).headline
    : null;
  const gotoOverview = state === "waiting";
  const hasOutcomeDetails =
    status === "finished" &&
    (failure !== null || outcome?.type === "canceled" || !!outcome?.unresolvedEffects?.length);
  const tooltip = [
    running && startedAt !== null ? durationText(t, startedAt, startedAt + elapsed) : null,
    maxModelCalls !== null ? t("agent.run.modelCallLimit", { limit: maxModelCalls }) : null,
    failure,
  ]
    .filter(Boolean)
    .join(" · ");
  const content = (
    <>
      <StatusDot tone={running ? "running" : gotoOverview ? "waiting" : failure ? "err" : "idle"} />
      {t(statusKeys[state])}
    </>
  );
  return (
    <Tooltip label={tooltip} side="bottom">
      {gotoOverview || hasOutcomeDetails ? (
        <Button
          size="sm"
          styles={styles.label}
          onClick={(event) => {
            if (gotoOverview) {
              openWorkspaceViewInDock(workspace, TASK_OVERVIEW_ID, event.currentTarget);
            } else {
              setReveal?.({ kind: "runOutcome", sessionId, runId });
            }
          }}
        >
          {content}
        </Button>
      ) : (
        <span data-slot="run-status" {...stylex.props(styles.label, styles.readout, typeStep.uiMd)}>
          {content}
        </span>
      )}
    </Tooltip>
  );
}
