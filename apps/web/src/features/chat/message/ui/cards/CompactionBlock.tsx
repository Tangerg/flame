import * as stylex from "@stylexjs/stylex";
import { ActivityLine } from "@flame/ui";
import { Fold } from "@flame/icons/react";
import type { CompactionBlock as Compaction } from "@/features/agent/public/contentBlock";
import { useT } from "@/lib/i18n/index";
import { Elapsed } from "@/ui/atoms/index";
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

const REQUESTED = {
  running: "compaction.running",
  complete: "compaction.done",
  incomplete: "compaction.undone",
} as const;

export function CompactionBlock({ block }: { block: Compaction }) {
  const t = useT();
  const { status, requested } = block;
  return (
    <ActivityLine
      icon={Fold}
      active={status === "running"}
      label={t(requested ? REQUESTED[status] : "compaction.compacted")}
      detail={requested?.direction}
      status={status === "running" && <Elapsed since={block.since} />}
    >
      {status === "complete" && (
        <div data-copyable="" {...stylex.props(cb.summary, typeStep.uiSm)}>
          {block.summary}
        </div>
      )}
    </ActivityLine>
  );
}
