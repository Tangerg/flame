import * as stylex from "@stylexjs/stylex";
import {
  isValidElement,
  type ReactElement,
  type ReactNode,
  type Ref,
  useId,
  useRef,
  useLayoutEffect,
} from "react";
import { clsx } from "clsx";
import { actionVisibility } from "../action-visibility";
import { approach } from "../approach.stylex";
import { ArrivingText } from "./arriving-text";
import { ButtonPrimitive, type ButtonPrimitiveProps } from "./button-primitive";
import { Disclosure } from "./disclosure";
import { Icon, type IconGlyph } from "./font-scale";
import { GlyphSwap } from "./glyph-swap";
import { ItemHighlight, useHoverTrackItem } from "./item-highlight";
import {
  NavActionButton,
  NavToggleButton,
  type NavAction,
  type NavToggle,
} from "./nav-controls";
import { navDescription, NavPreview, type NavRowPreview } from "./nav-preview";
import { useNow } from "../now";
import { recordControl } from "./record-focus";
import {
  color,
  leading,
  motion,
  radius,
  room,
  space,
  surface,
  type,
  weight,
} from "../tokens.stylex";
import { useClampedText } from "./text-clipping";
import { Tooltip, type TooltipHandle } from "./tooltip";
import { vocab } from "../vocabulary";

// A menu about the row is open: its own, that of a command in it, or one at the pointer.
const MENU_OPEN =
  ":is([aria-haspopup][aria-expanded=true], :has([aria-haspopup][aria-expanded=true]), [data-popup-open] [data-approach])";

const ROW = '[data-slot="nav-row"]';

/** The rows of a navigation within an element. */
export function navRowsIn(element: Element): HTMLButtonElement[] {
  return [...element.querySelectorAll<HTMLButtonElement>(ROW)];
}

const rowStyles = stylex.create({
  held: {
    [room.rowInk]: { default: null, [MENU_OPEN]: color.foreground },
    [room.rowFill]: { default: null, [MENU_OPEN]: surface.hover },
  },
  base: {
    display: "flex",
    width: "100%",
    alignItems: "center",
    justifyContent: "flex-start",
    borderRadius: radius.row,
    fontWeight: weight.regular,
    height: "auto",
    minHeight: "max(var(--density-row-height), var(--control-target-min))",
    gap: "var(--density-row-gap)",
    paddingInline: space.s2,
    borderWidth: 0,
    textAlign: "start",

    color: {
      default: room.rowInk,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])":
        color.foreground,
      ":is([data-active])": color.foreground,
    },
    "--row-glyph-ink": {
      default: color.muted,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])":
        color.foreground,
      ":is([data-active])": color.foreground,
    },
    backgroundColor: {
      default: room.rowFill,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled], [data-active])":
        surface.hover,
      ":focus-visible:where(:not([data-active]))": surface.hover,
      ":is([data-active])": surface.current,
    },
    transitionProperty: "background-color, color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  tracked: {
    backgroundColor: {
      default: room.rowFill,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled], [data-active])":
        "transparent",
      ":focus-visible:where(:not([data-active]))": surface.hover,
      ":is([data-active])": surface.current,
    },
    position: "relative",
    isolation: "isolate",
  },
  // The highlight of the track is its fill.
  highlighted: {
    backgroundColor: {
      default: "transparent",
      ":focus-visible:where(:not([data-active]))": surface.hover,
      ":is([data-active])": surface.current,
    },
  },
  stacked: {
    height: "auto",
    alignItems: "flex-start",
    paddingBlock: space.s2,
  },
  nested: {
    paddingInlineStart:
      "calc(2 * var(--spacing) + var(--icon-md) + var(--density-row-gap))",
  },
  faint: {
    color: {
      default: color.foregroundFaint,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])":
        color.foreground,
    },
  },
  failed: { "--row-glyph-ink": color.dangerSoftForeground },
  repeated: {
    "--row-glyph-ink": color.foreground,
    color: color.foreground,
    fontWeight: weight.medium,
  },
  glyph: {
    display: "flex",
    flexShrink: 0,
    color: "var(--row-glyph-ink)",
    transitionProperty: "color, opacity",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  glyphStacked: { marginTop: "1px" },
  stack: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    flexDirection: "column",
    gap: "1px",
  },
  line: { display: "flex", minWidth: 0, alignItems: "center" },
  lineStacked: { lineHeight: leading.body },
  lineAlone: { lineHeight: leading.snug },
  label: { minWidth: 0, flex: 1 },
  clip: { overflow: "hidden", whiteSpace: "nowrap" },
  clipped: {
    maskImage: {
      default: "linear-gradient(to right, #000 calc(100% - 20px), transparent)",
      ":dir(rtl)":
        "linear-gradient(to left, #000 calc(100% - 20px), transparent)",
    },
  },

  trailing: {
    display: "inline-flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    marginInlineStart: space.s2,
  },

  mark: {
    display: "inline-flex",
    justifyContent: "center",
    minInlineSize: "var(--icon-md)",
  },
  actionColumn: {
    flexShrink: 0,
    inlineSize: `calc(${space.s6} * ${approach.shown})`,
  },
  note: {
    maxInlineSize: "14ch",
    fontVariantNumeric: "tabular-nums",
    color: color.foregroundFaint,
  },
  detail: {
    minWidth: 0,
    lineHeight: leading.body,
    color: color.foregroundFaint,
  },
  host: { position: "relative", userSelect: "none" },
  leadingActionSlot: {
    position: "absolute",
    insetBlock: 0,
    insetInlineStart: space.s2,
    inlineSize: "var(--icon-md)",
    zIndex: 1,
    display: "flex",
    alignItems: "center",
    justifyContent: "center",
  },
  actionSlot: {
    position: "absolute",
    insetBlock: 0,
    insetInlineEnd: space.s1,
    display: "grid",
    placeItems: "center",
  },
});

export type NavRowProps = Omit<
  ButtonPrimitiveProps,
  "children" | "className" | "aria-expanded"
> & {
  className?: string;
  /**
   * Set where it leads to the open page, and to `repeated` where another row in view does so
   * too and has the fill.
   */
  active?: boolean | "repeated";
  note?: string;
  detail?: ReactNode;
  trailing?: ReactNode;
  /** Comes in at its end on approach: the keys for it, or the sign of a menu. */
  hint?: ReactNode;
  action?: NavAction | ReactElement | false;
  indent?: "none" | "nested";
  tone?: "row" | "faint" | "failed";
  preview?: NavRowPreview;
  children?: ReactNode;
} & (
    | { icon: IconGlyph; toggle?: NavToggle; expanded?: never }
    | { icon?: IconGlyph; toggle?: never; expanded?: boolean }
  );

function RowGlyph({
  icon,
  expanded,
  displaced,
  stacked,
}: {
  icon: IconGlyph;
  expanded: boolean | undefined;
  displaced: boolean;
  stacked: boolean;
}) {
  const glyph = <Icon glyph={icon} />;
  return (
    <span
      data-on-approach=""
      {...stylex.props(
        displaced && actionVisibility.displaced,
        rowStyles.glyph,
        stacked && rowStyles.glyphStacked,
      )}
    >
      {expanded === undefined ? (
        glyph
      ) : (
        <GlyphSwap
          rest={glyph}
          hover={<Disclosure.Indicator expanded={expanded} leading size="md" />}
        />
      )}
    </span>
  );
}

function RowLabel({
  labelRef,
  clipped,
  note,
  trailing,
  hint,
  hasAction,
  detail,
  children,
}: {
  labelRef: Ref<HTMLSpanElement>;
  clipped: boolean;
  note: string | undefined;
  trailing: ReactNode;
  hint: ReactNode;
  hasAction: boolean;
  detail: ReactNode;
  children: ReactNode;
}) {
  const plain = typeof children === "string";
  return (
    <span {...stylex.props(rowStyles.stack)}>
      <span
        {...stylex.props(
          rowStyles.line,
          detail ? rowStyles.lineStacked : rowStyles.lineAlone,
        )}
      >
        <span
          ref={labelRef}
          dir={plain ? "auto" : undefined}
          {...stylex.props(
            rowStyles.label,
            plain ? rowStyles.clip : vocab.truncate,
            clipped && rowStyles.clipped,
          )}
        >
          {plain ? <ArrivingText>{children}</ArrivingText> : children}
        </span>{" "}
        {note || trailing || hint ? (
          <span
            data-on-approach=""
            {...stylex.props(
              rowStyles.trailing,
              hasAction && actionVisibility.displaced,
            )}
          >
            {note && (
              <span
                {...stylex.props(
                  rowStyles.note,
                  type.uiXs,
                  vocab.truncateStart,
                )}
              >
                {note}
              </span>
            )}
            {trailing && (
              <span {...stylex.props(rowStyles.mark)}>{trailing}</span>
            )}
            {hint && (
              <span
                data-on-approach=""
                {...stylex.props(rowStyles.mark, actionVisibility.shown)}
              >
                {hint}
              </span>
            )}
          </span>
        ) : (
          hasAction && (
            <span
              aria-hidden
              data-on-approach=""
              {...stylex.props(actionVisibility.told, rowStyles.actionColumn)}
            />
          )
        )}
      </span>{" "}
      {detail != null && (
        <span {...stylex.props(rowStyles.detail, type.uiXs, vocab.truncate)}>
          {detail}
        </span>
      )}
    </span>
  );
}

export function NavRow({
  active,
  icon,
  expanded,
  note,
  detail,
  trailing,
  hint,
  toggle,
  action,
  indent = "none",
  tone = "row",
  preview: details,
  className,
  children,
  type: buttonType = "button",
  ...props
}: NavRowProps) {
  const track = useHoverTrackItem();
  const text = typeof children === "string" ? children : undefined;
  const descriptionId = useId();
  const today = useNow("day");
  const description = details && navDescription(details, today);
  const preview = description ? details : undefined;
  const labelRef = useRef<HTMLSpanElement>(null);
  const tooltip = useRef<TooltipHandle>(null);
  const clipped = useClampedText(labelRef, text);
  useLayoutEffect(() => {
    if (
      !preview &&
      !clipped &&
      labelRef.current?.closest(ROW)?.matches(":hover, :focus-visible")
    ) {
      tooltip.current?.close();
    }
  }, [preview, clipped, text]);
  const stacked = Boolean(detail);
  const wrapped = Boolean(action || toggle);
  const skin = stylex.props(
    rowStyles.base,
    type.uiMd,
    stacked && rowStyles.stacked,
    indent === "nested" && rowStyles.nested,
    tone === "faint" && rowStyles.faint,
    tone === "failed" && rowStyles.failed,
    active === "repeated" && rowStyles.repeated,
    track && rowStyles.tracked,
    track?.hovered && rowStyles.highlighted,
    !wrapped && rowStyles.held,
  );
  const button = (
    <ButtonPrimitive
      data-focus-inset=""
      aria-expanded={expanded}
      {...props}
      aria-describedby={
        description
          ? [props["aria-describedby"], descriptionId].filter(Boolean).join(" ")
          : props["aria-describedby"]
      }
      type={buttonType}
      data-active={active === true ? "" : undefined}
      onPointerEnter={(event) => {
        props.onPointerEnter?.(event);
        track?.onPointerEnter();
      }}
      data-slot="nav-row"
      {...recordControl}
      data-approach={wrapped ? undefined : ""}
      className={clsx(skin.className, className)}
    >
      {track?.hovered && <ItemHighlight layoutId={track.layoutId} />}
      {icon && (
        <RowGlyph
          icon={icon}
          expanded={expanded}
          displaced={Boolean(toggle)}
          stacked={stacked}
        />
      )}
      <RowLabel
        labelRef={labelRef}
        clipped={clipped}
        note={note}
        trailing={trailing}
        hint={hint}
        hasAction={Boolean(action)}
        detail={detail}
      >
        {children}
      </RowLabel>
      {description && (
        <span hidden id={descriptionId}>
          {description}
        </span>
      )}
    </ButtonPrimitive>
  );
  const row =
    preview || text !== undefined ? (
      <Tooltip
        canOpen={() => {
          if (preview) return true;
          const label = labelRef.current;
          return label !== null && label.scrollWidth > label.clientWidth;
        }}
        handle={tooltip}
        delay={500}
      >
        {button}
        <Tooltip.Content placement={preview ? "right start" : "right"}>
          {preview ? (
            <NavPreview title={text} preview={preview} />
          ) : (
            <span aria-hidden dir="auto">
              {text}
            </span>
          )}
        </Tooltip.Content>
      </Tooltip>
    ) : (
      button
    );

  if (!wrapped) return row;

  return (
    <div data-approach="" {...stylex.props(rowStyles.host, rowStyles.held)}>
      {toggle && (
        <span
          data-on-approach=""
          {...stylex.props(rowStyles.leadingActionSlot, actionVisibility.shown)}
        >
          <NavToggleButton toggle={toggle} />
        </span>
      )}
      {row}
      {action && (
        <span
          data-on-approach=""
          {...stylex.props(rowStyles.actionSlot, actionVisibility.shown)}
        >
          {isValidElement(action) ? (
            action
          ) : (
            <NavActionButton action={action} />
          )}
        </span>
      )}
    </div>
  );
}
