import * as stylex from "@stylexjs/stylex";
import { AnimatePresence, motion } from "motion/react";
import { useEffect, useState } from "react";
import { Button, Tooltip, useContentVisible } from "@flame/ui";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { builtinToolName, toolActionLabel } from "@/features/agent/public/messagePresentation";
import {
  type CurrentRootMaterial,
  describeSessionProblem,
  hasRunOutcomeDetails,
  isAgentRunFailure,
  runFailureProblem,
  useCurrentRootMaterial,
  useRunCancellationPending,
  useRunningTools,
} from "@/features/agent/public/run";
import {
  agentRunPresentationState,
  agentRunStatusLabel,
} from "@/features/agent/public/runPresentation";
import { durationText } from "@/lib/format";
import { useT } from "@/lib/i18n/index";
import { useMotion } from "@/lib/motion";
import { useElapsedMillis } from "@/lib/useElapsedMillis";
import { RunMark } from "@/ui/agent/run-mark";
import { useTranscriptReveal } from "@/ui/agent/transcript-reader";

const styles = stylex.create({
  label: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1,
    flexShrink: 0,
    whiteSpace: "nowrap",
    color: color.muted,
  },
  readout: { paddingInline: space.s2, fontWeight: weight.medium },
  failure: { color: color.dangerSoftForeground },
});

export function RunStatus({ sessionId }: { sessionId: string }) {
  const root = useCurrentRootMaterial();
  const visible = useContentVisible();
  return visible && root.runId ? (
    <RunReadout key={root.runId} sessionId={sessionId} root={root} />
  ) : null;
}

function RunReadout({ sessionId, root }: { sessionId: string; root: CurrentRootMaterial }) {
  const t = useT();
  const [, setReveal] = useTranscriptReveal();
  const { disclosureTransition, disclosureExitTransition } = useMotion();
  const { runId, running, status, startedAt, maxModelCalls, outcome } = root;
  const stopping = useRunCancellationPending(runId);
  const tools = useRunningTools(running && !stopping ? runId : null);
  const elapsed = useElapsedMillis(running && !stopping ? startedAt : null);
  const details = hasRunOutcomeDetails(outcome);
  // A receipt belongs only to a turn seen live, never to restored history.
  const [showReceipt, setShowReceipt] = useState(status !== "finished");
  const complete = status === "finished" && outcome?.type === "completed" && !details;
  useEffect(() => {
    if (!complete || !showReceipt) return;
    const timer = window.setTimeout(() => setShowReceipt(false), 1400);
    return () => window.clearTimeout(timer);
  }, [complete, showReceipt]);

  if (!runId || status === "idle") return null;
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

  if (status === "finished" && details && !stopping) {
    return (
      <Tooltip>
        <Button
          onClick={() => setReveal?.({ kind: "runOutcome", sessionId, runId })}
          variant="ghost"
          size="sm"
          {...stylex.props(styles.label, state === "error" && styles.failure)}
        >
          {agentRunStatusLabel(t, state)}
          <RunMark
            phase={state === "error" ? "failed" : state === "canceled" ? "stopped" : "unconfirmed"}
          />
        </Button>
        <Tooltip.Content placement="bottom">{tooltip}</Tooltip.Content>
      </Tooltip>
    );
  }

  const phase =
    stopping || status === "waiting"
      ? "waiting"
      : complete
        ? "completed"
        : tools.length
          ? "working"
          : "thinking";
  let label = agentRunStatusLabel(t, state);
  if (stopping) label = t("composer.action.stopping");
  else if (complete) label = t("announce.finished");
  else if (tools[0]) {
    label =
      tools.length === 1 && builtinToolName(tools[0])
        ? toolActionLabel(t, tools[0], "doing").value
        : t("session.status.working");
  }

  return (
    <AnimatePresence>
      {(stopping || status !== "finished" || (complete && showReceipt)) && (
        <motion.span
          initial={{ opacity: 0, y: 2 }}
          animate={{ opacity: 1, y: 0 }}
          transition={disclosureTransition}
          exit={{ opacity: 0, y: -2, transition: disclosureExitTransition }}
          style={{ display: "flex" }}
        >
          <Tooltip>
            <span
              data-slot="run-status"
              {...stylex.props(styles.label, styles.readout, typeStep.uiMd)}
            >
              <motion.span
                key={label}
                initial={{ opacity: 0.5, y: 2 }}
                animate={{ opacity: 1, y: 0 }}
                transition={disclosureTransition}
              >
                {label}
              </motion.span>
              <RunMark phase={phase} />
            </span>
            <Tooltip.Content placement="bottom">{tooltip}</Tooltip.Content>
          </Tooltip>
        </motion.span>
      )}
    </AnimatePresence>
  );
}
