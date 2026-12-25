import { Circle, CircleCheck, CircleHalf } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef } from "react";
import { Icon } from "./font-scale";
import { color, layout, space, weight } from "./tokens.stylex";
import { vocab } from "./vocabulary";

// The ring fills as a step advances, so its state reads without color.
const MARKS = {
  pending: Circle,
  in_progress: CircleHalf,
  completed: CircleCheck,
} as const;

export type StepStatus = keyof typeof MARKS;

const styles = stylex.create({
  list: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: layout.contentGap,
    margin: 0,
    padding: 0,
    listStyle: "none",
  },
  step: { display: "flex", gap: space.s2 },
  mark: { color: color.muted },
  text: { minWidth: 0, overflowWrap: "anywhere" },
  completed: { color: color.muted },
  current: { fontWeight: weight.medium },
  currentMark: { color: `var(--step-current, ${color.accentSoftForeground})` },
  resting: { "--step-current": color.muted },
});

export interface StepsProps extends ComponentPropsWithRef<"ol"> {
  /** Nobody works on the steps now, so the current one only marks the place. */
  resting?: boolean;
}

function StepsRoot({ resting, className, ...props }: StepsProps) {
  const styled = stylex.props(styles.list, resting && styles.resting);
  return (
    <ol
      // WebKit drops the list from the accessibility tree along with its markers.
      role="list"
      data-slot="steps"
      {...props}
      {...styled}
      className={clsx(styled.className, className)}
    />
  );
}

export interface StepProps extends ComponentPropsWithRef<"li"> {
  status: StepStatus;
  /** The status in words. */
  label: string;
}

function Step({ status, label, children, className, ...props }: StepProps) {
  const current = status === "in_progress";
  const styled = stylex.props(
    styles.step,
    status === "completed" && styles.completed,
    current && styles.current,
  );
  return (
    <li
      aria-current={current ? "step" : undefined}
      {...props}
      {...styled}
      className={clsx(styled.className, className)}
    >
      <span
        role="img"
        aria-label={label}
        {...stylex.props(
          vocab.firstLine,
          styles.mark,
          current && styles.currentMark,
        )}
      >
        <Icon glyph={MARKS[status]} size="md" />
      </span>
      <bdi {...stylex.props(styles.text)}>{children}</bdi>
    </li>
  );
}

export const Steps = Object.assign(StepsRoot, { Item: Step });
