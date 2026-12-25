import * as stylex from "@stylexjs/stylex";
import { ChevronDown } from "@flame/icons/react";
import { useState, type ReactNode } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { Disclosure } from "./disclosure";
import { FileName } from "./file-name";
import { Icon, type IconGlyph } from "./font-scale";
import { Spinner } from "./spinner";
import { color, leading, motion, radius, space, type } from "./tokens.stylex";
import { Tooltip } from "./tooltip";
import { toneInk } from "./tone-ink";
import { vocab } from "./vocabulary";

const styles = stylex.create({
  line: {
    "--activity-ink": color.muted,
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    width: "fit-content",
    maxWidth: "100%",
    minWidth: 0,
    minHeight: "max(var(--control-height-sm), var(--control-target-min))",
    color: color.muted,
    lineHeight: leading.snug,
  },
  opens: {
    "--activity-ink": {
      default: color.muted,
      ":hover": { default: null, "@media (hover: hover)": color.foreground },
      ':is([aria-expanded="true"])': color.foreground,
    },
    padding: 0,
    borderWidth: 0,
    borderRadius: radius.xs,
    font: "inherit",
    textAlign: "start",
    backgroundColor: "transparent",
  },
  mark: { flexShrink: 0 },
  label: {
    flexShrink: 0,
    maxWidth: "60%",
    color: "var(--activity-ink)",
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  alone: { flexShrink: 1, maxWidth: "none" },
  detail: { minWidth: 0, flexShrink: 1 },
  file: { display: "flex", color: color.foreground },
  status: { flexShrink: 0 },
  chevron: {
    flexShrink: 0,
    transitionProperty: "rotate",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  open: { rotate: "180deg" },
  // Under the label, not under the mark.
  body: {
    minWidth: 0,
    paddingInlineStart: `calc(var(--icon-md, 16px) + ${space.s2})`,
    paddingBlock: `${space.s1} ${space.s2}`,
    color: color.muted,
  },
});

const isCut = (line: Element) =>
  [...line.querySelectorAll("span, bdi")].some(
    ({ scrollWidth, clientWidth }) => scrollWidth > clientWidth,
  );

export interface ActivityLineProps {
  /** What goes on now has none: a spinner turns in its place. */
  icon?: IconGlyph;
  /** What was done. */
  label: string;
  /** What it was done to, such as a command. */
  detail?: string;
  /** Sets the detail in the type of code. */
  isCode?: boolean;
  /** The file it was done to, in place of a detail. It goes by its name. */
  path?: string;
  /** How it stands, unless that is as usual. */
  status?: string;
  tone?: "default" | "warning" | "danger";
  /** What the line opens. */
  children?: ReactNode;
}

/** One line for something an agent did on the way to its reply. */
export function ActivityLine({
  icon,
  label,
  detail,
  isCode,
  path,
  status,
  tone = "default",
  children,
}: ActivityLineProps) {
  const [isOpen, setOpen] = useState(false);
  const line = (
    <>
      {icon ? (
        <Icon glyph={icon} {...stylex.props(styles.mark, toneInk[tone])} />
      ) : (
        <Spinner size="sm" color="current" {...stylex.props(styles.mark)} />
      )}
      <span
        {...stylex.props(
          styles.label,
          vocab.truncate,
          !detail && !path && styles.alone,
        )}
      >
        {label}
      </span>
      {path && (
        <span {...stylex.props(styles.detail, styles.file)}>
          <FileName path={path} />
        </span>
      )}
      {detail && (
        <span
          dir="auto"
          {...stylex.props(
            styles.detail,
            vocab.truncate,
            isCode && [vocab.mono, type.code],
          )}
        >
          {detail}
        </span>
      )}
      {status && (
        <span {...stylex.props(styles.status, toneInk[tone])}>{status}</span>
      )}
    </>
  );
  const whole = [label, path ?? detail].filter(Boolean).join(" ");
  return (
    <Disclosure.Root
      open={isOpen}
      onOpenChange={setOpen}
      disabled={!children}
      data-slot="activity"
    >
      <Tooltip canOpen={isCut}>
        {children ? (
          <Disclosure.Trigger
            render={<ButtonPrimitive />}
            {...stylex.props(styles.line, styles.opens, type.uiMd)}
          >
            {line}
            <Icon
              glyph={ChevronDown}
              size="xs"
              {...stylex.props(styles.chevron, isOpen && styles.open)}
            />
          </Disclosure.Trigger>
        ) : (
          <div data-copyable="" {...stylex.props(styles.line, type.uiMd)}>
            {line}
          </div>
        )}
        <Tooltip.Content placement="top start">
          <span aria-hidden="true" dir="auto">
            {whole}
          </span>
        </Tooltip.Content>
      </Tooltip>
      {children && (
        <Disclosure.Content>
          <div {...stylex.props(styles.body)}>{children}</div>
        </Disclosure.Content>
      )}
    </Disclosure.Root>
  );
}
