import * as stylex from "@stylexjs/stylex";
import { ActivityLine } from "@flame/ui";
import { Fold } from "@flame/icons/react";
import { useT } from "@/lib/i18n/index";
import { color, leading, type as typeStep } from "@flame/ui/tokens.stylex";
const cb = stylex.create({
  summary: {
    maxWidth: "640px",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    textAlign: "left",
    lineHeight: leading.prose,
    color: color.muted,
  },
});

export function CompactionBlock({ summary }: { summary: string }) {
  const t = useT();
  return (
    <ActivityLine icon={Fold} label={t("compaction.compacted")}>
      <div data-copyable="" {...stylex.props(cb.summary, typeStep.uiSm)}>
        {summary}
      </div>
    </ActivityLine>
  );
}
