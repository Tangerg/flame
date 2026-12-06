import * as stylex from "@stylexjs/stylex";
import { StatusDot } from "@/ui/atoms/status-dot";
import { durationText } from "@/lib/format";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { useElapsedMillis } from "@/lib/useElapsedMillis";
import { useT } from "@/lib/i18n/index";
import { Tooltip, vocab } from "@flame/ui";
import { color, space, type as typeStep } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  label: {
    display: "inline-flex",
    alignItems: "center",
    minWidth: 0,
    gap: space.s1_5,
    color: color.fgMuted,
  },
});

export function RunStatus() {
  const t = useT();
  const { running, startedAt, maxModelCalls, outcome } = useCurrentRootMaterial();
  const elapsed = useElapsedMillis(running ? startedAt : null);
  if (!running && maxModelCalls === null) return null;

  const reachedLimit = outcome?.type === "failed" && outcome.error.code === "model_call_limit";
  const parts: string[] = [];
  if (running) {
    parts.push(t("session.status.running"));
    if (startedAt !== null) parts.push(durationText(t, startedAt, startedAt + elapsed));
  }
  if (maxModelCalls !== null) parts.push(t("agent.run.modelCallLimit", { limit: maxModelCalls }));
  if (reachedLimit) parts.push(t("rpcError.model_call_limit"));
  const label = parts.join(" · ");
  return (
    <Tooltip label={label}>
      <span data-slot="run-status" {...stylex.props(styles.label, typeStep.uiSm)}>
        <StatusDot tone={running ? "running" : reachedLimit ? "err" : "idle"} />
        <span {...stylex.props(vocab.figures, vocab.truncate)}>{label}</span>
      </span>
    </Tooltip>
  );
}
