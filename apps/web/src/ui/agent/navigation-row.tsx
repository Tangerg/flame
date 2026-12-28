import * as stylex from "@stylexjs/stylex";
import { type ReactNode, type Ref, useLayoutEffect, useRef } from "react";
import { clsx } from "clsx";
import { chevron, Icon, type IconName } from "@/ui/index";
import { ArrivingText } from "@/ui/agent/arriving-text";
import { rowControl } from "@/ui/agent/row-control";
import {
  actionVisibility,
  ButtonPrimitive,
  type ButtonPrimitiveProps,
  GlyphSwap,
  ItemHighlight,
  Tooltip,
  type TooltipActions,
  useClampedText,
  useHoverTrackItem,
  vocab,
} from "@flame/ui";
import {
  color,
  leading,
  motion,
  radius,
  space,
  surface,
  type as typeStep,
} from "@flame/ui/tokens.stylex";
const rowStyles = stylex.create({
  base: {
    display: "flex",
    width: "100%",
    alignItems: "center",
    justifyContent: "flex-start",
    borderRadius: radius.row,
    fontWeight: "var(--row-weight, var(--fw-regular))",
    height: "auto",
    minHeight: "max(var(--density-row-height), var(--control-target-min))",
    gap: "var(--density-row-gap)",
    paddingInline: space.s2,
    borderWidth: 0,
    textAlign: "start",
    // A dense index rests its rows on quieter ink; the row in use reads at full strength.
    color: {
      default: `var(--row-ink, ${color.foreground})`,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.foreground,
      ":is([data-active])": color.foreground,
    },
    "--row-glyph-ink": {
      default: color.muted,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.foreground,
      ":is([data-active])": color.foreground,
    },
    backgroundColor: {
      default: "var(--row-fill, transparent)",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": surface.navHover,
      ":focus-visible": surface.navHover,
      ":is([data-active])": "var(--wash-nav-current)",
      ":is([data-active]):is(:hover:not(:disabled, [aria-disabled=true], [data-disabled]), :focus-visible)":
        "var(--wash-nav-current-hover)",
    },
    transitionProperty: "background-color, color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  tracked: {
    backgroundColor: {
      default: "var(--row-fill, transparent)",
      ":not([data-active]):has(> [data-slot=item-highlight])": "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": "transparent",
      ":focus-visible": surface.navHover,
      ":is([data-active])": "var(--wash-nav-current)",
      ":is([data-active]):is(:hover:not(:disabled, [aria-disabled=true], [data-disabled]), :focus-visible)":
        "var(--wash-nav-current)",
    },
    position: "relative",
    isolation: "isolate",
  },
  stacked: {
    height: "auto",
    alignItems: "flex-start",
    paddingBlock: space.s2,
  },
  nested: { paddingInlineStart: "var(--nested-row-indent)" },
  faint: {
    color: {
      default: color.foregroundFaint,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.foreground,
    },
  },
  failed: { "--row-glyph-ink": color.dangerSoftForeground },
  fade: {
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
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
  stack: { display: "flex", minWidth: 0, flex: 1, flexDirection: "column", gap: "1px" },
  line: { display: "flex", minWidth: 0, alignItems: "center" },
  lineStacked: { lineHeight: leading.body },
  lineAlone: { lineHeight: leading.snug },
  label: { minWidth: 0, flex: 1 },
  clip: { overflow: "hidden", whiteSpace: "nowrap" },
  clipped: {
    maskImage: {
      default: "linear-gradient(to right, #000 calc(100% - 20px), transparent)",
      ":dir(rtl)": "linear-gradient(to left, #000 calc(100% - 20px), transparent)",
    },
  },
  // The action takes the place of everything here, so approaching a row moves nothing in it.
  trailing: {
    display: "inline-flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    marginInlineStart: space.s2,
  },
  // As wide as the leading icon, to put every mark in one column.
  mark: {
    display: "inline-flex",
    justifyContent: "center",
    minInlineSize: "var(--icon-md)",
  },
  actionColumn: {
    flexShrink: 0,
    inlineSize: {
      default: "calc(var(--spacing) * 6 * var(--reveal, 1))",
      "@media (hover: none)": space.s6,
    },
  },
  note: {
    maxInlineSize: "14ch",
    fontVariantNumeric: "tabular-nums",
    color: color.foregroundFaint,
  },
  detail: { minWidth: 0, lineHeight: leading.body, color: color.foregroundFaint },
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

const AT_REST = [actionVisibility.displaced, rowStyles.fade] as const;

const ON_APPROACH = [actionVisibility.shown, rowStyles.fade] as const;

interface AgentRowProps extends Omit<ButtonPrimitiveProps, "children" | "className"> {
  className?: string;
  styles?: stylex.StyleXStyles;
  active?: boolean;
  icon?: IconName;
  /** Set on a row that folds its own list: approaching it turns the icon into a chevron. */
  expanded?: boolean;
  /** Tells apart rows that share a label. */
  note?: string;
  detail?: ReactNode;
  trailing?: ReactNode;
  /** A control that takes the icon's place on approach. */
  leadingAction?: ReactNode;
  /** A control that takes the trailing content's place on approach. */
  action?: ReactNode;
  indent?: "none" | "nested";
  tone?: "row" | "faint" | "failed";
  revealOverflow?: boolean;
  children?: ReactNode;
}

function AgentRowGlyph({
  icon,
  expanded,
  displaced,
  stacked,
}: {
  icon: IconName;
  expanded: boolean | undefined;
  displaced: boolean;
  stacked: boolean;
}) {
  const glyph = <Icon name={icon} size="md" />;
  return (
    <span
      {...stylex.props(
        rowStyles.glyph,
        stacked && rowStyles.glyphStacked,
        displaced && actionVisibility.displaced,
      )}
    >
      {expanded === undefined ? (
        glyph
      ) : (
        <GlyphSwap
          rest={glyph}
          hover={
            <Icon
              name="chevron-down"
              size="md"
              {...stylex.props(chevron.base, !expanded && chevron.shut)}
            />
          }
        />
      )}
    </span>
  );
}

function AgentRowLabel({
  labelRef,
  clipped,
  note,
  trailing,
  hasAction,
  detail,
  children,
}: {
  labelRef: Ref<HTMLSpanElement>;
  clipped: boolean;
  note: string | undefined;
  trailing: ReactNode;
  hasAction: boolean;
  detail: ReactNode;
  children: ReactNode;
}) {
  const plain = typeof children === "string";
  return (
    <span {...stylex.props(rowStyles.stack)}>
      <span {...stylex.props(rowStyles.line, detail ? rowStyles.lineStacked : rowStyles.lineAlone)}>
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
        {note || trailing ? (
          <span
            data-reveal={hasAction ? "rest" : undefined}
            {...stylex.props(rowStyles.trailing, hasAction && AT_REST)}
          >
            {note && (
              <span dir="rtl" {...stylex.props(rowStyles.note, typeStep.uiXs, vocab.truncate)}>
                <bdi dir="auto">{note}</bdi>
              </span>
            )}
            {trailing && <span {...stylex.props(rowStyles.mark)}>{trailing}</span>}
          </span>
        ) : (
          hasAction && <span aria-hidden {...stylex.props(rowStyles.actionColumn)} />
        )}
      </span>{" "}
      {detail != null && (
        <span {...stylex.props(rowStyles.detail, typeStep.uiXs, vocab.truncate)}>{detail}</span>
      )}
    </span>
  );
}

export function AgentRow({
  active,
  icon,
  expanded,
  note,
  detail,
  trailing,
  leadingAction,
  action,
  indent = "none",
  tone = "row",
  revealOverflow = false,
  className,
  styles: callerStyles,
  children,
  type = "button",
  ...props
}: AgentRowProps) {
  const track = useHoverTrackItem();
  const text = typeof children === "string" ? children : undefined;
  const labelRef = useRef<HTMLSpanElement>(null);
  const tooltipActions = useRef<TooltipActions>(null);
  const clipped = useClampedText(labelRef, text);
  useLayoutEffect(() => {
    // Leaving the row can restore its width while the pointer moves into the tooltip.
    if (!clipped && labelRef.current?.closest(".agent-row")?.matches(":hover, :focus-visible"))
      tooltipActions.current?.close();
  }, [clipped, text]);
  const stacked = Boolean(detail);
  const wrapped = Boolean(action || leadingAction);
  const skin = stylex.props(
    rowStyles.base,
    typeStep.uiMd,
    stacked && rowStyles.stacked,
    indent === "nested" && rowStyles.nested,
    tone === "faint" && rowStyles.faint,
    tone === "failed" && rowStyles.failed,
    track ? rowStyles.tracked : null,
    !wrapped && actionVisibility.host,
    callerStyles,
  );
  const button = (
    <ButtonPrimitive
      data-focus-inset=""
      aria-expanded={expanded}
      {...props}
      type={type}
      data-active={active ? "" : undefined}
      onPointerEnter={(event) => {
        props.onPointerEnter?.(event);
        track?.onPointerEnter();
      }}
      style={skin.style}
      className={clsx("agent-row", skin.className, className)}
    >
      {track?.hovered && <ItemHighlight layoutId={track.layoutId} />}
      {icon && (
        <AgentRowGlyph
          icon={icon}
          expanded={expanded}
          displaced={Boolean(leadingAction)}
          stacked={stacked}
        />
      )}
      <AgentRowLabel
        labelRef={labelRef}
        clipped={clipped}
        note={note}
        trailing={trailing}
        hasAction={Boolean(action)}
        detail={detail}
      >
        {children}
      </AgentRowLabel>
    </ButtonPrimitive>
  );
  const row =
    revealOverflow && text !== undefined ? (
      <Tooltip
        canOpen={() => {
          // Revealing More can narrow the title on the first hover or focus.
          const label = labelRef.current;
          return label !== null && label.scrollWidth > label.clientWidth;
        }}
        actionsRef={tooltipActions}
        delay={500}
      >
        {button}
        <Tooltip.Content placement="right" offset={8}>
          <span aria-hidden="true" dir="auto">
            {text}
          </span>
        </Tooltip.Content>
      </Tooltip>
    ) : (
      button
    );

  if (!wrapped) return row;

  return (
    <div {...stylex.props(rowStyles.host, actionVisibility.host)}>
      {leadingAction && (
        <span data-reveal="hover" {...stylex.props(rowStyles.leadingActionSlot, ON_APPROACH)}>
          {leadingAction}
        </span>
      )}
      {row}
      {action && (
        <span
          data-reveal="hover"
          {...stylex.props(rowStyles.actionSlot, rowControl.slot, ON_APPROACH)}
        >
          {action}
        </span>
      )}
    </div>
  );
}
