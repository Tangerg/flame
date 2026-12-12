import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { type ReactNode } from "react";
import { color, space } from "@flame/ui/tokens.stylex";
import { Button, type ButtonProps, vocab } from "@flame/ui";
import { Icon } from "@/ui/icons/index";
interface Props extends Omit<ButtonProps, "children" | "size" | "aria-label" | "aria-labelledby"> {
  leading: ReactNode;
  label: string;
  compactLabel?: string;
  actionLabel: string;
  shrink?: "holds" | "gives";
  labelVisibility?: "always" | "wide";
}

const compactComposer = "@container composer (width < 480px)";
const mediumComposer = "@container composer (480px <= width < 560px)";
const narrowComposer = "@container composer (width < 560px)";
const chipColumns = "auto minmax(0, auto) auto";
const chipPadding = space.s2_5;

const chipStyles = stylex.create({
  grid: {
    display: "grid",
    gridTemplateColumns: chipColumns,
    gap: { default: space.s1_5, [narrowComposer]: space.s1 },
    paddingBlock: space.s0_5,
    paddingInline: {
      default: chipPadding,
      [mediumComposer]: space.s1_5,
      [compactComposer]: space.s1,
    },
  },
  iconOnly: {
    gridTemplateColumns: { default: chipColumns, [narrowComposer]: "auto" },
    justifyItems: { default: null, [narrowComposer]: "center" },
    paddingInline: { default: chipPadding, [narrowComposer]: 0 },
    width: {
      default: null,
      [narrowComposer]: "max(var(--control-height-md), var(--control-target-min))",
    },
  },
  leading: { display: "flex", alignItems: "center" },
  chevron: { color: color.foregroundFaint },
  holds: { flexShrink: 0 },
  gives: { flexShrink: 1, minWidth: 0 },
  wrapLabel: {
    display: { default: null, [compactComposer]: "-webkit-box" },
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
    whiteSpace: { default: "nowrap", [compactComposer]: "normal" },
    overflowWrap: "anywhere",
    textAlign: "start",
  },
  wide: { display: { default: null, [narrowComposer]: "none" } },
  compact: { display: { default: "none", [narrowComposer]: "inline" } },
});

export function AgentComposerChip({
  variant = "ghost",
  leading,
  label,
  compactLabel,
  actionLabel,
  className,
  shrink = "holds",
  title,
  labelVisibility = "always",
  ...props
}: Props) {
  const skin = stylex.props(
    chipStyles.grid,
    shrink === "gives" ? chipStyles.gives : chipStyles.holds,
    labelVisibility === "wide" && chipStyles.iconOnly,
  );
  return (
    <Button
      title={title ?? label}
      style={skin.style}
      className={clsx(skin.className, className)}
      {...props}
      aria-label={label === actionLabel ? label : `${label}, ${actionLabel}`}
      variant={variant}
      size="md"
    >
      <span {...stylex.props(chipStyles.leading)}>{leading}</span>
      <span
        data-slot="composer-chip-label"
        {...stylex.props(
          vocab.truncate,
          shrink === "gives" && chipStyles.wrapLabel,
          labelVisibility === "wide" && chipStyles.wide,
        )}
      >
        {compactLabel ? (
          <>
            <span {...stylex.props(chipStyles.wide)}>{label}</span>
            <span {...stylex.props(chipStyles.compact)}>{compactLabel}</span>
          </>
        ) : (
          label
        )}
      </span>
      <Icon
        name="chevron-down"
        size="xs"
        {...stylex.props(chipStyles.chevron, labelVisibility === "wide" && chipStyles.wide)}
      />
    </Button>
  );
}
