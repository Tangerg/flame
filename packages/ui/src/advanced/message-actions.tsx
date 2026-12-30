import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react";
import { actionVisibility } from "../action-visibility";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { motion, space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";

const room = "@container (min-width: 18rem)";
const fine = "@media (hover: hover) and (pointer: fine)";
const secondary =
  ':where(*):not(:has([aria-pressed="true"])) button:not([data-slot="message-actions"] > :first-child)';
const appear = stylex.keyframes({ from: { opacity: 0 } });
const outdent = "calc((var(--control-height-sm) - var(--icon-sm)) / -2)";

const styles = stylex.create({
  sent: {
    display: "flex",
    flexDirection: "column",
    alignItems: "end",
    maxInlineSize: "100%",
    gap: space.s2,
    isolation: "isolate",
  },
  alongside: {
    display: { default: "flex", [room]: "grid" },
    gridTemplateAreas: '"actions message"',
    gridTemplateColumns: "fit-content(28cqi) minmax(0, max-content)",
    justifyItems: "end",
  },
  editing: { alignItems: "stretch", width: "100%" },
  content: {
    gridArea: "message",
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-end",
    gap: space.s2,
    minWidth: 0,
  },
  row: {
    display: "flex",
    flexWrap: "wrap",
    flexShrink: 0,
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  pinned: {
    animationName: appear,
    animationDuration: motion.fast,
    animationTimingFunction: motion.easeState,
    [fine]: {
      opacity: { [secondary]: "var(--reveal, 1)" },
      pointerEvents: { [secondary]: "var(--reveal-events, auto)" },
    },
  },
  start: { marginInlineStart: outdent },
  end: {
    gridArea: "actions",
    justifyContent: "flex-end",
    maxInlineSize: "100%",
    marginBlockEnd: { default: 0, [room]: space.s1 },
    marginInlineEnd: { default: outdent, [room]: 0 },
  },
});

const Active = createContext(false);

/** Read action details only while pinned, pointed at or focused. */
export function useMessageActionsActive() {
  return use(Active);
}

export interface MessageActionsProps {
  children: ReactNode;
  pinned?: boolean;
  align?: "start" | "end";
}

function MessageActionsRoot({
  children,
  pinned = false,
  align = "start",
}: MessageActionsProps) {
  const [pointed, setPointed] = useState(false);
  const [focused, setFocused] = useState(false);
  return (
    <Tooltip.ButtonGroup
      data-slot="message-actions"
      placement={align === "end" ? "top end" : "top"}
      onPointerEnter={() => setPointed(true)}
      onPointerLeave={() => setPointed(false)}
      onFocus={() => setFocused(true)}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget))
          setFocused(false);
      }}
      {...stylex.props(
        styles.row,
        pinned ? styles.pinned : actionVisibility.shown,
        align === "end" ? styles.end : styles.start,
      )}
    >
      <Active value={pinned || pointed || focused}>{children}</Active>
    </Tooltip.ButtonGroup>
  );
}

export interface MessageActionButtonProps extends Pick<
  ComponentProps<typeof Tooltip.Button>,
  "ref" | "onClick" | "disabled" | "isPending"
> {
  label: string;
  icon: IconGlyph;
}

function MessageActionButton({
  icon,
  label,
  ...props
}: MessageActionButtonProps) {
  return (
    <Tooltip.Button
      {...props}
      aria-label={label}
      variant="ghost"
      isIconOnly
      size="sm"
    >
      <Icon glyph={icon} />
    </Tooltip.Button>
  );
}

export const MessageActions = Object.assign(MessageActionsRoot, {
  Button: MessageActionButton,
});

export function SentMessageRow({
  children,
  actions,
  editing,
}: {
  children: ReactNode;
  actions?: ReactNode;
  editing?: boolean;
}) {
  return (
    <div
      {...stylex.props(
        actionVisibility.host,
        styles.sent,
        !!actions && !editing && styles.alongside,
        editing && styles.editing,
      )}
    >
      <div {...stylex.props(styles.content)}>{children}</div>
      {actions && !editing && (
        <MessageActions align="end">{actions}</MessageActions>
      )}
    </div>
  );
}
