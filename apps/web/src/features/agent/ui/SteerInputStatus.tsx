import { type ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import { Button, Chip, vocab } from "@flame/ui";
import { space, type as typeStep } from "@flame/ui/tokens.stylex";
import { useAgent } from "@/features/agent/public/agent";
import { type SteerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  text: { overflowWrap: "anywhere", whiteSpace: "normal" },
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
  if (!feedback || feedback === "applied") return null;
  if (feedback === "notApplied") {
    return (
      <div {...stylex.props(styles.delivery)}>
        <span {...stylex.props(styles.text, typeStep.uiSm, vocab.muted)}>
          {t(notAppliedLabel(reason))}
        </span>
        {notAppliedAction}
      </div>
    );
  }
  return (
    <>
      <Chip {...stylex.props(styles.text)}>{t(LABELS[feedback])}</Chip>
      {feedback === "unknown" && (
        <Button variant="ghost" size="sm" onClick={() => agentAccess.retrySteerInput(messageId)}>
          {t("agent.command.retry")}
        </Button>
      )}
    </>
  );
}
