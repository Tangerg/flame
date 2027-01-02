import { Circle, CircleCheck, CircleHalf } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import type { ComponentPropsWithRef, Ref } from "react";
import { Icon } from "../basic/font-scale";
import { color, layout, space, type, weight } from "../tokens.stylex";
import { vocab } from "../vocabulary";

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
  rows: {
    gap: "calc(var(--menu-row-height) - 1lh)",
    paddingInline: space.s2,
    paddingBlock: "calc((var(--menu-row-height) - 1lh) / 2)",
  },
  step: { display: "flex", gap: space.s2 },
  mark: { color: color.muted },
  text: { minWidth: 0, overflowWrap: "anywhere" },
  completed: { color: color.muted },
  current: { fontWeight: weight.medium },
  currentMark: { color: `var(--step-current, ${color.accentSoftForeground})` },
  resting: { "--step-current": color.muted },
});

export interface StepItem {
  id?: string;
  status: StepStatus;
  description: string;
}

/** Which step is under way, or else comes next. It is -1 once all are done. */
export function currentStep(items: readonly StepItem[]): number {
  const active = items.findIndex(({ status }) => status === "in_progress");
  return active < 0
    ? items.findIndex(({ status }) => status === "pending")
    : active;
}

export interface StepsProps extends Omit<
  ComponentPropsWithRef<"ol">,
  "children"
> {
  items: readonly StepItem[];
  statusLabel(status: StepStatus): string;
  resting?: boolean;
  /** Has the height and inset of the rows of a menu or a `Glance` around it. */
  asRows?: boolean;
  /** The step that is under way, or else comes next. */
  currentRef?: Ref<HTMLLIElement>;
}

export function Steps({
  items,
  statusLabel,
  resting,
  asRows,
  currentRef,
  className,
  ...props
}: StepsProps) {
  if (!items.length) return null;
  const reached = currentStep(items);
  const styled = stylex.props(
    styles.list,
    type.uiMd,
    asRows && styles.rows,
    resting && styles.resting,
  );
  return (
    <ol
      role="list"
      data-slot="steps"
      {...props}
      {...styled}
      className={clsx(styled.className, className)}
    >
      {items.map(({ id, status, description }, index) => {
        const current = status === "in_progress";
        return (
          <li
            key={id || index}
            ref={index === reached ? currentRef : undefined}
            aria-current={current ? "step" : undefined}
            {...stylex.props(
              styles.step,
              status === "completed" && styles.completed,
              current && styles.current,
            )}
          >
            <span
              role="img"
              aria-label={statusLabel(status)}
              {...stylex.props(
                vocab.firstLine,
                styles.mark,
                current && styles.currentMark,
              )}
            >
              <Icon glyph={MARKS[status]} size="md" />
            </span>
            <bdi {...stylex.props(styles.text)}>{description}</bdi>
          </li>
        );
      })}
    </ol>
  );
}
