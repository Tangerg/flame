import * as stylex from "@stylexjs/stylex";
import { StatusDot } from "@/ui/atoms/status-dot";
import { durationText } from "@/lib/format";
import {
  describeSessionProblem,
  hasRunOutcomeDetails,
  isAgentRunFailure,
  runFailureProblem,
  useCurrentRootMaterial,
  useRunCancellationPending,
} from "@/features/agent/public/run";
import {
  agentRunPresentationState,
  type AgentRunPresentationState,
} from "@/features/agent/public/runPresentation";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";
import { useElapsedMillis } from "@/lib/useElapsedMillis";
import { useT } from "@/lib/i18n/index";
import { Button, Tooltip } from "@flame/ui";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  label: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1_5,
    flexShrink: 0,
    whiteSpace: "nowrap",
    color: color.muted,
  },
  readout: { paddingInline: space.s2, fontWeight: weight.medium },
});

const statusKeys = {
  running: "session.status.running",
  waiting: "session.status.waiting",
  error: "agent.runOutcome.failed",
  canceled: "session.status.stopped",
  unconfirmed: "agent.runOutcome.ended",
  finished: "agent.runOutcome.ended",
} as const satisfies Record<AgentRunPresentationState, string>;

export function RunStatus({ sessionId }: { sessionId: string }) {
  const t = useT();
  const [, setReveal] = useTranscriptReveal();
  const { runId, running, status, startedAt, maxModelCalls, outcome } = useCurrentRootMaterial();
  const stopping = useRunCancellationPending(runId);
  const elapsed = useElapsedMillis(running && !stopping ? startedAt : null);
  if (!runId || status === "idle" || (status === "waiting" && !stopping)) return null;
  if (status === "finished" && !stopping && !hasRunOutcomeDetails(outcome)) return null;

  const state = agentRunPresentationState({ status, outcome });
  const failure = isAgentRunFailure(outcome)
    ? describeSessionProblem(t, runFailureProblem(outcome)).headline
    : null;
  const tooltip = [
    running && !stopping && startedAt !== null
      ? durationText(t, startedAt, startedAt + elapsed)
      : null,
    maxModelCalls !== null ? t("agent.run.modelCallLimit", { limit: maxModelCalls }) : null,
    failure,
  ]
    .filter(Boolean)
    .join(" · ");
  const content = (
    <>
      <StatusDot tone={running && !stopping ? "running" : failure ? "err" : "idle"} />
      {t(stopping ? "composer.action.stopping" : statusKeys[state])}
    </>
  );
  return (
    <Tooltip>
      {status === "finished" && !stopping ? (
        <Button
          onClick={() => setReveal?.({ kind: "runOutcome", sessionId, runId })}
          variant="ghost"
          size="sm"
          {...stylex.props(styles.label)}
        >
          {content}
        </Button>
      ) : (
        <span data-slot="run-status" {...stylex.props(styles.label, styles.readout, typeStep.uiMd)}>
          {content}
        </span>
      )}
      <Tooltip.Content placement="bottom">{tooltip}</Tooltip.Content>
    </Tooltip>
  );
}
