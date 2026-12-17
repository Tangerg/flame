import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { color, fontSize, motion, space, weight } from "@flame/ui/tokens.stylex";
import { Button, type ButtonProps, vocab } from "@flame/ui";
import { Icon } from "@/ui/icons/index";

interface Props extends Omit<ButtonProps, "children" | "size" | "aria-label" | "aria-labelledby"> {
  label: string;
  detail?: string;
  actionLabel: string;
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
  detail: {
    display: { default: null, "@container composer (width < 330px)": "none" },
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

export function AgentComposerChip({
  variant = "ghost",
  label,
  detail,
  actionLabel,
  className,
  title,
  ...props
}: Props) {
  const skin = stylex.props(styles.chip);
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
      <span data-slot="composer-chip-label" {...stylex.props(vocab.truncate)}>
        {label}
      </span>
      {detail && <span {...stylex.props(vocab.truncate, styles.detail)}>{detail}</span>}
      <Icon
        name="chevron-down"
        size="xs"
        {...stylex.props(
          styles.chevron,
          (props["aria-expanded"] === true || props["aria-expanded"] === "true") && styles.expanded,
        )}
      />
    </Button>
  );
}
