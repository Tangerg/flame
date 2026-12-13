import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { type ReactNode } from "react";
import { color, space } from "@flame/ui/tokens.stylex";
import { Button, type ButtonProps, vocab } from "@flame/ui";
import { Icon } from "@/ui/icons/index";

interface Props extends Omit<ButtonProps, "children" | "size" | "aria-label" | "aria-labelledby"> {
  leading: ReactNode;
  label: string;
  detail?: string;
  actionLabel: string;
  kind: "model" | "approval";
}

const compact = "@container composer (width < 480px)";
const styles = stylex.create({
  chip: {
    minWidth: 0,
    fontSize: { default: null, "@container composer (width < 380px)": "var(--fs-ui-sm)" },
    gap: { default: space.s1_5, [compact]: space.s1 },
    paddingBlock: space.s0_5,
    paddingInline: { default: space.s2, [compact]: space.s1 },
  },
  approval: { flexShrink: 0, maxWidth: "44%" },
  icon: { display: "inline-flex" },
  modelIcon: { display: { default: "inline-flex", [compact]: "none" } },
  detail: {
    display: { default: null, [compact]: "none" },
    color: color.muted,
    maxWidth: "12ch",
  },
  chevron: {
    color: color.foregroundFaint,
    display: { default: null, "@container composer (width < 380px)": "none" },
  },
});

export function AgentComposerChip({
  variant = "ghost",
  kind,
  leading,
  label,
  detail,
  actionLabel,
  className,
  title,
  ...props
}: Props) {
  const approval = kind === "approval";
  const skin = stylex.props(styles.chip, approval && styles.approval);
  const value = detail ? `${label}, ${detail}` : label;
  return (
    <Button
      title={title ?? value}
      style={skin.style}
      className={clsx(skin.className, className)}
      {...props}
      aria-label={value === actionLabel ? value : `${value}, ${actionLabel}`}
      variant={variant}
      size="md"
    >
      <span {...stylex.props(approval ? styles.icon : styles.modelIcon)}>{leading}</span>
      <span data-slot="composer-chip-label" {...stylex.props(vocab.truncate)}>
        {label}
      </span>
      {detail && <span {...stylex.props(vocab.truncate, styles.detail)}>{detail}</span>}
      {!approval && <Icon name="chevron-down" size="xs" {...stylex.props(styles.chevron)} />}
    </Button>
  );
}
