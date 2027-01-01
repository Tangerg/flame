import {
  Alert,
  CircleAlert,
  CircleCheck,
  CircleInfo,
  ExternalLink,
  X,
} from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import { use, type ComponentPropsWithRef, type ReactNode } from "react";
import { CARD_SURFACE } from "../control-surface";
import { useNoticeActionFocus, type NoticeReturn } from "../notice-focus";
import { SurfaceContext } from "../surface-context";
import type { Tone } from "../tone";
import { toneInk } from "../tone-ink";
import {
  color,
  fontSize,
  room,
  space,
  surface,
  weight,
} from "../tokens.stylex";
import { Button, type ButtonProps } from "./button";
import { buttonClassName } from "./button.styles";
import { Icon, type IconGlyph } from "./font-scale";
import { recordMark } from "./records.stylex";

const UNDER_ITS_RECORD = `:is(${recordMark.list} > *)`;

const line = "1.5rem";

// One line of text and the action both center on the icon. An action that has
// no room beside the text goes under it, not under the icon.
const styles = stylex.create({
  root: {
    "--ghost-hang-end": 1,
    display: "flex",
    alignItems: "flex-start",
    gap: space.s2,
    width: { default: "100%", [UNDER_ITS_RECORD]: "auto" },
    marginInline: { default: null, [UNDER_ITS_RECORD]: room.rowInset },
    marginBlock: { default: null, [UNDER_ITS_RECORD]: space.s2 },
    color: color.foreground,
    fontSize: fontSize.uiMd,
    lineHeight: "var(--control-line-height-sm)",
  },
  plane: {
    paddingInline: { default: space.s4, [UNDER_ITS_RECORD]: 0 },
    paddingBlock: { default: space.s3, [UNDER_ITS_RECORD]: space.s1 },
    backgroundColor: {
      default: surface.card,
      [UNDER_ITS_RECORD]: "transparent",
    },
    boxShadow: { default: "var(--surface-shadow)", [UNDER_ITS_RECORD]: "none" },
  },
  plain: { paddingBlock: space.s1 },
  mark: {
    display: "grid",
    placeItems: "center",
    flexShrink: 0,
    height: line,
  },
  body: {
    display: "flex",
    flex: "1 1 0",
    flexWrap: "wrap",
    alignItems: "flex-start",
    columnGap: space.s4,
    rowGap: space.s2,
    minWidth: 0,
  },
  text: {
    flex: "1 1 0",
    minWidth: "min(10rem, 100%)",
    overflowWrap: "anywhere",
  },
  title: { margin: 0, fontWeight: weight.medium, lineHeight: line },
  message: { paddingBlock: space.s0_5 },
  explanation: { color: color.muted },
  control: { marginBlock: `calc((${line} - var(--control-height-sm)) / 2)` },
});

const GLYPHS = {
  default: CircleInfo,
  accent: CircleInfo,
  success: CircleCheck,
  warning: Alert,
  danger: CircleAlert,
} satisfies Record<Tone, IconGlyph>;

export interface NoticeCommand {
  label: string;
  onClick: NonNullable<ButtonProps["onClick"]>;
  isPending?: boolean;
  disabled?: boolean;
}

interface NoticeControlProps {
  finalFocus?: NoticeReturn;
}

export type NoticeAction = NoticeControlProps &
  (
    | (NoticeCommand & { href?: undefined })
    /** Goes on in the browser. */
    | { label: string; href: string }
  );

export type NoticeDismissal = NoticeControlProps & NoticeCommand;

export interface NoticeProps extends Omit<
  ComponentPropsWithRef<"div">,
  "title"
> {
  status?: Tone;
  /** Names the situation when the text explains it further. */
  title?: ReactNode;
  /** The way forward. */
  action?: NoticeAction;
  /** Closes the notice, whatever becomes of its cause. */
  dismiss?: NoticeDismissal;
}

/**
 * Says what happened in the place it concerns. Its status decides how it is announced. On a
 * page it has a plane of its own; on a card, in a dialog, or under its row it has none.
 */
export function Notice({
  status = "default",
  title,
  action,
  dismiss,
  className,
  children,
  ...props
}: NoticeProps) {
  const onSurface = use(SurfaceContext);
  const ink = status !== "default" && toneInk[status];
  return (
    <div
      data-slot="notice"
      // A problem interrupts assistive technology; any other status waits its turn.
      role={status === "danger" || status === "warning" ? "alert" : "status"}
      {...props}
      className={clsx(
        stylex.props(
          styles.root,
          onSurface ? styles.plain : [CARD_SURFACE.face, styles.plane],
        ).className,
        className,
      )}
    >
      <span {...stylex.props(styles.mark, ink)}>
        <Icon glyph={GLYPHS[status]} />
      </span>
      <div {...stylex.props(styles.body)}>
        <div {...stylex.props(styles.text)}>
          {title && <p {...stylex.props(styles.title, ink)}>{title}</p>}
          {children && (
            <div {...stylex.props(title ? styles.explanation : styles.message)}>
              {children}
            </div>
          )}
        </div>
        {action && <NoticeControl {...action} />}
      </div>
      {dismiss && <Dismissal {...dismiss} />}
    </div>
  );
}

function Dismissal({ label, finalFocus, ...command }: NoticeDismissal) {
  const ref = useNoticeActionFocus(finalFocus);
  return (
    <Button
      ref={ref}
      variant="ghost"
      size="sm"
      isIconOnly
      aria-label={label}
      {...command}
      {...stylex.props(styles.control)}
    >
      <Icon glyph={X} size="sm" />
    </Button>
  );
}

export function NoticeControl({ label, finalFocus, ...action }: NoticeAction) {
  const ref = useNoticeActionFocus(finalFocus);
  const placement = stylex.props(styles.control);
  if (action.href === undefined) {
    return (
      <Button ref={ref} variant="tertiary" size="sm" {...action} {...placement}>
        {label}
      </Button>
    );
  }
  return (
    <a
      ref={ref}
      href={action.href}
      target="_blank"
      rel="noopener noreferrer"
      className={clsx(
        buttonClassName({ variant: "tertiary", size: "sm" }),
        placement.className,
      )}
    >
      {label}
      <Icon glyph={ExternalLink} size="sm" />
    </a>
  );
}
