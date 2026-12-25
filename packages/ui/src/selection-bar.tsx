import { X } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import { FLOATING_FACE } from "./floating-surface";
import { Icon } from "./font-scale";
import { motion, radius, space, type, weight } from "./tokens.stylex";
import { Tooltip } from "./tooltip";

const appear = stylex.keyframes({
  from: { opacity: 0, translate: `0 ${space.s2}` },
});

const styles = stylex.create({
  bar: {
    position: "sticky",
    // As far from the edge while the body scrolls as at its end.
    insetBlockEnd: "var(--panel-block, 0px)",
    zIndex: 5,
    alignSelf: "center",
    flexShrink: 0,
    marginBlockStart: "auto",
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1,
    maxWidth: "100%",
    paddingBlock: space.s1,
    paddingInlineStart: space.s3,
    paddingInlineEnd: space.s1,
    borderRadius: radius.floatingPanel,
    animationName: appear,
    animationDuration: motion.fast,
    animationTimingFunction: motion.easeOut,
  },
  label: {
    paddingInlineEnd: space.s2,
    fontWeight: weight.medium,
    fontVariantNumeric: "tabular-nums",
  },
});

/**
 * What can be done with what is chosen in the body of a panel. It is the last
 * child of that body and floats over its foot until the choice is taken back.
 */
export function SelectionBar({
  label,
  clearLabel,
  onClear,
  children,
}: {
  /** What is chosen. */
  label: string;
  clearLabel: string;
  onClear(): void;
  /** Buttons, the likeliest first. */
  children: ReactNode;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      {...stylex.props(FLOATING_FACE, styles.bar, type.uiSm)}
    >
      <span {...stylex.props(styles.label)}>{label}</span>
      {children}
      <Tooltip.Button
        aria-label={clearLabel}
        shortcut="Esc"
        variant="ghost"
        size="sm"
        isIconOnly
        onClick={onClear}
      >
        <Icon glyph={X} />
      </Tooltip.Button>
    </div>
  );
}
