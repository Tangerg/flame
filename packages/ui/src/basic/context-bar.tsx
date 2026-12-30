import { ChevronDown } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, type ComponentProps, type ReactNode } from "react";
import { composeClassName } from "../class-name";
import { Icon, type IconGlyph } from "./font-scale";
import { color, motion, radius, space, type, weight } from "../tokens.stylex";
import { useClampedText } from "./text-clipping";
import { Tooltip } from "./tooltip";
import { vocab } from "../vocabulary";

const appear = stylex.keyframes({ from: { opacity: 0 } });

const styles = stylex.create({
  row: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    minWidth: 0,
    gap: space.s1,
  },
  inset: { paddingInline: space.s1, paddingBlock: space.s1 },
  items: { flex: "1 1 12ch", containerType: "inline-size" },
  entry: {
    minWidth: 0,
    maxWidth: {
      default: "min(20rem, calc((100% - var(--spacing)) / 2))",
      ":only-child": "100%",
      "@container (width < 22rem)": "100%",
    },
    gap: space.s1_5,
    paddingInline: space.s2,
  },
  item: {
    display: "flex",
    alignItems: "center",
    minHeight: "var(--control-height-sm)",
    color: color.muted,
    borderRadius: radius.sm,
    // What is read from the folder may come after the bar.
    animationName: appear,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeState,
  },
  trigger: {
    "--button-fg": color.muted,
    fontWeight: weight.regular,
  },
  choose: { "--button-fg": color.accentSoftForeground },
});

export interface ContextBarProps {
  label: string;
  children: ReactNode;
  actions?: ReactNode;
  inset?: boolean;
}

function Bar({ label, children, actions, inset }: ContextBarProps) {
  return (
    <div
      role="group"
      aria-label={label}
      data-slot="context-bar"
      {...stylex.props(styles.row, inset && styles.inset)}
    >
      <div {...stylex.props(styles.row, styles.items)}>{children}</div>
      {actions && <div {...stylex.props(styles.row)}>{actions}</div>}
    </div>
  );
}

interface ItemProps {
  icon: IconGlyph;
  label: string;
  value: string;
  fullValue?: string;
}

function Item({ icon, label, value, fullValue }: ItemProps) {
  const text = useRef<HTMLElement>(null);
  const detail = fullValue && fullValue !== value ? fullValue : undefined;
  const clipped = useClampedText(text, detail ? undefined : value);
  const inspect = !!detail || clipped;
  return (
    <Tooltip disabled={!inspect}>
      <span
        data-slot="context-item"
        role={inspect ? "group" : undefined}
        aria-label={inspect ? label : undefined}
        tabIndex={inspect ? 0 : undefined}
        data-focus-inset=""
        {...stylex.props(styles.entry, styles.item, type.uiSm)}
      >
        <Icon glyph={icon} size="sm" {...stylex.props(vocab.hold)} />
        {!inspect && <span className="sr-only">{label} </span>}
        <bdi ref={text} {...stylex.props(vocab.truncate)}>
          {value}
        </bdi>
      </span>
      <Tooltip.Content>
        <bdi>{detail ?? value}</bdi>
      </Tooltip.Content>
    </Tooltip>
  );
}

interface TriggerProps extends Omit<
  ComponentProps<typeof Tooltip.Button>,
  "size" | "variant" | "isIconOnly" | "hint" | "shortcut"
> {
  icon: IconGlyph;
  prompt?: boolean;
}

function Trigger({
  icon,
  prompt,
  title,
  children,
  className,
  ...props
}: TriggerProps) {
  return (
    <Tooltip.Button
      {...props}
      hint={title}
      variant="ghost"
      size="sm"
      className={composeClassName(
        stylex.props(
          styles.entry,
          styles.trigger,
          type.uiSm,
          prompt && styles.choose,
        ).className,
        className,
      )}
    >
      <Icon glyph={icon} size="sm" {...stylex.props(vocab.hold)} />
      {typeof children === "string" ? (
        <bdi {...stylex.props(vocab.truncate)}>{children}</bdi>
      ) : (
        children
      )}
      {props["aria-haspopup"] === "menu" && (
        <Icon
          glyph={ChevronDown}
          size="xs"
          {...stylex.props(vocab.hold, vocab.muted)}
        />
      )}
    </Tooltip.Button>
  );
}

export const ContextBar = Object.assign(Bar, { Item, Trigger });
