import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import type { ComponentProps, ReactNode } from "react";
import { composeClassName } from "../class-name";
import { Icon } from "./font-scale";
import {
  color,
  fontSize,
  motion,
  space,
  surface,
  weight,
} from "../tokens.stylex";
import { Tooltip } from "./tooltip";
import { vocab } from "../vocabulary";

const compact = "@container (width < 480px)";
const styles = stylex.create({
  button: {
    "--button-fg": color.muted,
    minWidth: 0,
    fontSize: { default: null, "@container (width < 380px)": fontSize.uiSm },
    gap: { default: space.s1_5, [compact]: space.s1 },
    paddingInline: { default: space.s2, [compact]: space.s1 },
  },
  warning: {
    "--button-fg": color.warningSoftForeground,
    "--button-bg-hover": surface.warningSoft,
  },
  detail: {
    display: { default: null, "@container (width < 330px)": "none" },
    color: color.muted,
    fontSize: fontSize.uiSm,
    fontWeight: weight.regular,
    maxWidth: "12ch",
  },
  chevron: {
    color: color.foregroundFaint,
    flexShrink: 0,
    transitionProperty: "rotate",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  expanded: { rotate: "180deg" },
});

export interface ToolButtonProps extends Omit<
  ComponentProps<typeof Tooltip.Button>,
  | "children"
  | "size"
  | "variant"
  | "isIconOnly"
  | "aria-label"
  | "aria-labelledby"
  | "title"
> {
  label: string;
  detail?: string;
  actionLabel: string;
  leading?: ReactNode;
  /** What it stands for calls for care. */
  tone?: "warning";
}

export function ToolButton({
  label,
  detail,
  actionLabel,
  leading,
  tone,
  className,
  hint,
  ...props
}: ToolButtonProps) {
  const value = detail ? `${label}, ${detail}` : label;
  const popup = props["aria-haspopup"] && props["aria-haspopup"] !== "false";
  const name =
    value === actionLabel || !popup ? actionLabel : `${value}, ${actionLabel}`;
  const expanded = props["aria-expanded"];
  return (
    <Tooltip.Button
      {...props}
      className={composeClassName(
        stylex.props(styles.button, tone && styles[tone]).className,
        className,
      )}
      aria-label={name}
      hint={hint ?? (popup ? value : actionLabel)}
      variant="ghost"
      size="md"
    >
      {leading}
      <bdi data-slot="tool-button-label" {...stylex.props(vocab.truncate)}>
        {label}
      </bdi>
      {detail && (
        <bdi {...stylex.props(vocab.truncate, styles.detail)}>{detail}</bdi>
      )}
      {popup && !leading && (
        <Icon
          glyph={ChevronDown}
          size="xs"
          {...stylex.props(
            styles.chevron,
            (expanded === true || expanded === "true") && styles.expanded,
          )}
        />
      )}
    </Tooltip.Button>
  );
}
