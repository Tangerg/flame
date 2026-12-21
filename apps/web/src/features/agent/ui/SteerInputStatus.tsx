import { useAgent } from "@/features/agent/public/agent";
import * as stylex from "@stylexjs/stylex";
import { Button, Chip } from "@flame/ui";
import { useT } from "@/lib/i18n/index";

import { type SteerInputFeedback } from "@/features/agent/application/view/steerInputFeedback";
const styles = stylex.create({ text: { overflowWrap: "anywhere", whiteSpace: "normal" } });

// Applied input is simply the user message in the transcript; only other deliveries need a word.
const LABELS = {
  pending: "agent.steer.pending",
  unknown: "agent.command.unknown",
  accepted: "agent.steer.accepted",
  notApplied: "agent.steer.notApplied",
  retired: "agent.steer.retired",
} as const satisfies Record<Exclude<SteerInputFeedback, "applied">, string>;

export function SteerInputStatus({
  feedback,
  messageId,
  reason,
}: {
  feedback?: SteerInputFeedback;
  messageId: string;
  reason?: string;
}) {
  const agentAccess = useAgent();

  const t = useT();
  if (!feedback || feedback === "applied") return null;
  return (
    <>
      <Chip {...stylex.props(styles.text)}>
        {t(
          feedback === "notApplied"
            ? reason === "cancelled"
              ? "agent.steer.cancelled"
              : reason === "recovery_failed"
                ? "agent.steer.recoveryFailed"
                : reason === "history_replaced"
                  ? "agent.steer.historyReplaced"
                  : LABELS.notApplied
            : LABELS[feedback],
        )}
      </Chip>
      {feedback === "unknown" && (
        <Button variant="ghost" size="sm" onClick={() => agentAccess.retrySteerInput(messageId)}>
          {t("agent.command.retry")}
        </Button>
      )}
    </>
  );
}
