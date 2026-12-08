import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { type ReactNode } from "react";
import { color, space } from "@flame/ui/tokens.stylex";
import { Button, type ButtonProps, vocab } from "@flame/ui";
import { Icon } from "@/ui/icons/index";
interface Props extends Omit<ButtonProps, "children" | "size" | "aria-label" | "aria-labelledby"> {
  leading: ReactNode;
  label: string;
  actionLabel: string;
  shrink?: "holds" | "gives";
  labelVisibility?: "always" | "wide";
}

const compactComposer = "@container composer (width < 480px)";

const chipStyles = stylex.create({
  grid: { display: "grid", gridTemplateColumns: "auto minmax(0, auto) auto" },
  compact: {
    gap: { default: null, [compactComposer]: space.s1 },
    paddingInline: {
      default: null,
      [compactComposer]: `calc(${space.s1} - var(--control-edge-width))`,
    },
  },
  iconOnly: {
    gridTemplateColumns: { default: null, [compactComposer]: "auto" },
    justifyItems: { default: null, [compactComposer]: "center" },
    paddingInline: { default: null, [compactComposer]: 0 },
    width: {
      default: null,
      [compactComposer]: "max(var(--control-height-md), var(--control-target-min))",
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
  wide: { display: { default: null, [compactComposer]: "none" } },
});

export function AgentComposerChip({
  variant = "ghost",
  leading,
  label,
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
    chipStyles.compact,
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
        {label}
      </span>
      <Icon
        name="chevron-down"
        size="xs"
        {...stylex.props(chipStyles.chevron, labelVisibility === "wide" && chipStyles.wide)}
      />
    </Button>
  );
}
