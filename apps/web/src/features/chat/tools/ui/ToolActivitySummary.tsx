import * as stylex from "@stylexjs/stylex";
import { type ToolActivityCounts } from "@/features/agent/public/messagePresentation";
import { useT } from "@/lib/i18n/index";
import { StatusDot } from "@/ui/index";
import { toneInk, vocab } from "@flame/ui";
import { space, type } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  flow: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    minInlineSize: 0,
    columnGap: space.s2,
    rowGap: space.s0_5,
    whiteSpace: "normal",
    overflowWrap: "anywhere",
  },
  detail: { color: "var(--row-detail-ink)" },
  status: { display: "inline-flex", alignItems: "center", gap: space.s1, whiteSpace: "nowrap" },
});

export function ToolActivitySummary({
  label,
  detail,
  status,
}: {
  label: string;
  detail?: string;
  status: ToolActivityCounts | null;
}) {
  return (
    <span {...stylex.props(styles.flow)}>
      <span>{label}</span>
      {detail && <span {...stylex.props(styles.detail, type.uiXs)}>{detail}</span>}
      {status && <ToolActivityStatus status={status} />}
    </span>
  );
}

export function ToolActivityStatus({ status }: { status: ToolActivityCounts }) {
  const t = useT();
  return (
    <span {...stylex.props(styles.flow, type.uiXs, vocab.figures)}>
      {status.running > 0 && (
        <span {...stylex.props(styles.status, toneInk.accent)}>
          <StatusDot tone="running" />
          {t("tools.group.running", { count: status.running })}
        </span>
      )}
      {status.issues > 0 && (
        <span {...stylex.props(styles.status, toneInk.danger)}>
          {t("tools.group.issues", { count: status.issues })}
        </span>
      )}
      {status.denied > 0 && (
        <span {...stylex.props(styles.status, vocab.muted)}>
          {t("tools.group.denied", { count: status.denied })}
        </span>
      )}
    </span>
  );
}
