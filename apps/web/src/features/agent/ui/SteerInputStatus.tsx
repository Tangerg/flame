import type { ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button, vocab } from "@flame/ui";
import { motion, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import { useRuntimeAway } from "@/features/connection/public/serviceStatus";
import type { SteerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
import { useT } from "@/lib/i18n/index";

const appear = stylex.keyframes({ from: { opacity: 0 } });

const styles = stylex.create({
  text: { overflowWrap: "anywhere", whiteSpace: "normal" },
  // Most are taken in sooner than this can be read.
  late: {
    animationName: appear,
    animationDuration: motion.med,
    animationDelay: "400ms",
    animationFillMode: "backwards",
  },
  delivery: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    gap: space.s2,
    maxInlineSize: "100%",
  },
});

// Applied input is simply the user message in the transcript; only other deliveries need a word.
const LABELS = {
  pending: "agent.steer.pending",
  unknown: "agent.command.unknown",
  accepted: "agent.steer.accepted",
  retired: "agent.steer.retired",
} as const;

function notAppliedLabel(reason?: string) {
  switch (reason) {
    case "cancelled":
      return "agent.steer.cancelled";
    case "recovery_failed":
      return "agent.steer.recoveryFailed";
    case "history_replaced":
      return "agent.steer.historyReplaced";
    default:
      return "agent.steer.notApplied";
  }
}

export function SteerInputStatus({
  feedback,
  messageId,
  reason,
  notAppliedAction,
}: {
  feedback?: SteerInputFeedback;
  messageId: string;
  reason?: string;
  notAppliedAction?: ReactNode;
}) {
  const agentAccess = useAgent();
  const t = useT();
  const away = useRuntimeAway();
  if (!feedback || feedback === "applied") return null;
  // What the conversation waits for is said once, for everything it holds.
  if (feedback === "pending" && away) return null;
  return (
    <div {...stylex.props(styles.delivery)}>
      <span
        key={feedback}
        {...stylex.props(
          styles.text,
          feedback === "pending" && styles.late,
          typeStep.uiSm,
          vocab.muted,
        )}
      >
        {t(feedback === "notApplied" ? notAppliedLabel(reason) : LABELS[feedback])}
      </span>
      {feedback === "notApplied" && notAppliedAction}
      {feedback === "unknown" && (
        <Button variant="ghost" size="sm" onClick={() => agentAccess.retrySteerInput(messageId)}>
          {t("agent.command.retry")}
        </Button>
      )}
    </div>
  );
}
