import * as stylex from "@stylexjs/stylex";
import { Spinner } from "@flame/ui";
import { color, corner, space } from "@flame/ui/tokens.stylex";
import { Icon } from "@/ui/index";
import { useT } from "@/lib/i18n/index";
import type { WorkSignal } from "@/features/navigation/public/workIndex";

const styles = stylex.create({
  mark: { display: "inline-grid", placeItems: "center", flexShrink: 0, color: color.muted },
  waiting: { color: color.warningSoftForeground },
  failure: { color: color.dangerSoftForeground },
  spinner: { inlineSize: "var(--icon-sm)", blockSize: "var(--icon-sm)" },
  unread: { inlineSize: space.s1_5, blockSize: space.s1_5, backgroundColor: color.accent },
});

export const SIGNAL_LABEL = {
  waiting: "session.status.waiting",
  failure: "session.status.failure",
  childFailure: "session.status.childFailure",
  review: "session.status.review",
  running: "session.status.running",
  result: "session.status.newResult",
} as const satisfies Record<WorkSignal, string>;

function Glyph({ signal }: { signal: WorkSignal }) {
  switch (signal) {
    case "waiting":
      return <Icon name="question" size="sm" />;
    case "failure":
    case "childFailure":
      return <Icon name="circle-alert" size="sm" />;
    case "running":
      return <Spinner color="current" size="sm" {...stylex.props(styles.spinner)} />;
    case "review":
    case "result":
      return <span {...stylex.props(styles.unread, corner.pill)} />;
    default:
      return signal satisfies never;
  }
}

export function WorkMark({ signal }: { signal: WorkSignal }) {
  const t = useT();
  return (
    <span
      role="img"
      aria-label={t(SIGNAL_LABEL[signal])}
      {...stylex.props(
        styles.mark,
        signal === "waiting" && styles.waiting,
        (signal === "failure" || signal === "childFailure") && styles.failure,
      )}
    >
      <Glyph signal={signal} />
    </span>
  );
}
