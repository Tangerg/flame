import * as stylex from "@stylexjs/stylex";
import {
  createContext,
  use,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react";
import { actionVisibility } from "../action-visibility";
import { approach } from "../approach.stylex";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { space } from "../tokens.stylex";
import { vocab } from "../vocabulary";
import { Tooltip } from "../basic/tooltip";

const fine = "@media (hover: hover) and (pointer: fine)";
const secondary =
  ':where(*):not(:has([aria-pressed="true"])) button:not([data-slot="message-actions"] > :first-child)';
const outdent = "calc((var(--control-height-sm) - var(--icon-sm)) / -2)";

const styles = stylex.create({
  sent: {
    display: "grid",
    gridTemplateAreas: '"actions message"',
    gridTemplateColumns: `fit-content(calc(28% + ${space.s2})) fit-content(max(75%, 24rem))`,
    alignItems: "end",
    justifyContent: "end",
    inlineSize: "100%",
    isolation: "isolate",
  },
  editing: { display: "block" },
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
  },
  pinned: {
    [fine]: {
      opacity: { [secondary]: approach.shown },
      pointerEvents: { [secondary]: approach.events },
    },
  },
  start: { marginInlineStart: outdent },
  end: {
    gridArea: "actions",
    justifyContent: "flex-end",
    minWidth: 0,
    marginBlockEnd: space.s1,
    marginInlineEnd: space.s2,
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
}

function ActionRow({
  children,
  pinned = false,
  align,
}: MessageActionsProps & { align: "start" | "end" }) {
  const [pointed, setPointed] = useState(false);
  const [focused, setFocused] = useState(false);
  return (
    <Tooltip.ButtonGroup
      data-slot="message-actions"
      data-on-approach="text"
      placement={align === "end" ? "top end" : "top"}
      onPointerEnter={() => setPointed(true)}
      onPointerLeave={() => setPointed(false)}
      onFocus={() => setFocused(true)}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) {
          setFocused(false);
        }
      }}
      {...stylex.props(
        styles.row,
        pinned
          ? [actionVisibility.told, styles.pinned, vocab.appear]
          : actionVisibility.shown,
        styles[align],
      )}
    >
      <Active value={pinned || pointed || focused}>{children}</Active>
    </Tooltip.ButtonGroup>
  );
}

function MessageActionsRoot(props: MessageActionsProps) {
  return <ActionRow {...props} align="start" />;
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
      data-approach="text"
      {...stylex.props(styles.sent, editing && styles.editing)}
    >
      <div {...stylex.props(styles.content)}>{children}</div>
      {actions && !editing && <ActionRow align="end">{actions}</ActionRow>}
    </div>
  );
}
