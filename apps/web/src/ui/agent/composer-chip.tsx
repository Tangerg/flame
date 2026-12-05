import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { color } from "@flame/ui/tokens.stylex";
import { Button, type ButtonProps, vocab } from "@flame/ui";
import { Icon } from "@/ui/icons/index";
interface Props extends Omit<ButtonProps, "children" | "size" | "aria-label" | "aria-labelledby"> {
  leading: ReactNode;
  label: string;
  actionLabel: string;
  shrink?: "holds" | "gives";
  labelVisibility?: "always" | "wide";
}

const chipStyles = stylex.create({
  grid: { display: "grid", gridTemplateColumns: "auto minmax(0, auto) auto" },
  leading: { display: "flex", alignItems: "center" },
  chevron: { color: color.fgFaint },
  holds: { flexShrink: 0 },
  gives: { flexShrink: 1, minWidth: 0 },
  wrapLabel: {
    display: { default: null, "@container composer (width < 480px)": "-webkit-box" },
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
    whiteSpace: { default: "nowrap", "@container composer (width < 480px)": "normal" },
    overflowWrap: "anywhere",
    textAlign: "start",
  },
  wide: { display: { default: "none", "@container composer (min-width: 480px)": "block" } },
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
  return (
    <Button
      variant={variant}
      size="md"
      chip
      title={title ?? label}
      styles={[chipStyles.grid, shrink === "gives" ? chipStyles.gives : chipStyles.holds]}
      className={className}
      {...props}
      aria-label={label === actionLabel ? label : `${label}, ${actionLabel}`}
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
      <Icon name="chevron-down" size="composer" {...stylex.props(chipStyles.chevron)} />
    </Button>
  );
}
