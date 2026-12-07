import * as stylex from "@stylexjs/stylex";
import { type ReactNode, type Ref, useLayoutEffect, useRef } from "react";
import { clsx } from "clsx";
import { Icon, type IconName } from "@/ui/index";
import { reveal } from "@/ui/index";
import { Button, type ButtonProps } from "@flame/ui";
import { ItemHighlight, useHoverTrackItem, vocab } from "@flame/ui";
import { Tooltip, type TooltipActions, useClampedText } from "@flame/ui/tooltip";
import { color, leading, motion, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
const rowStyles = stylex.create({
  base: {
    height: "auto",
    minHeight: "max(var(--density-row-height), var(--control-target-min))",
    gap: "var(--density-row-gap)",
    paddingInline: space.s2,
    borderWidth: 0,
    textAlign: "start",
    color: {
      default: color.fg,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.fg,
    },
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": surface.navHover,
      ":focus-visible": surface.navHover,
      ":is([data-active])": surface.navCurrent,
      ":is([data-active]):is(:hover:not(:disabled, [aria-disabled=true], [data-disabled]), :focus-visible)":
        surface.navCurrentHover,
    },
    transitionProperty: "background-color, color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  tracked: {
    backgroundColor: {
      default: "transparent",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": "transparent",
      ":focus-visible": surface.navHover,
      ":is([data-active])": surface.navCurrent,
      ":is([data-active]):is(:hover:not(:disabled, [aria-disabled=true], [data-disabled]), :focus-visible)":
        surface.navCurrent,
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
  actioned: {
    paddingInlineEnd: {
      default: "calc(var(--spacing) * (2 + 6 * var(--reveal, 1)))",
      "@media (hover: none)": space.s8,
    },
  },
  actionInset: { paddingInlineEnd: space.s8 },
  fade: {
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeState,
  },
  glyph: { flexShrink: 0, color: color.fg },
  glyphStacked: { marginTop: "1px" },
  stack: { display: "flex", minWidth: 0, flex: 1, flexDirection: "column", gap: "1px" },
  line: { display: "flex", minWidth: 0, alignItems: "center", gap: space.s2 },
  lineStacked: { lineHeight: leading.body },
  lineAlone: { lineHeight: leading.snug },
  label: { minWidth: 0, flex: 1 },
  trailing: { flexShrink: 0 },
  detail: { minWidth: 0, lineHeight: leading.body, color: color.fgFaint },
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
  quiet: {
    color: {
      default: color.fgMuted,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.fg,
      ":is([data-active])": color.fg,
    },
  },
  search: {
    backgroundColor: {
      default: surface.hover,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": surface.navCurrent,
    },
  },
});

const ROW_GROUP = [reveal.host] as const;

const RESTING_GLYPH = [reveal.displaced, rowStyles.fade] as const;

const HOVER_ACTION = [reveal.shown, rowStyles.fade] as const;

interface AgentRowProps extends Omit<ButtonProps, "children" | "variant" | "size" | "press"> {
  active?: boolean;
  icon?: IconName;
  detail?: ReactNode;
  trailing?: ReactNode;
  keepTrailing?: boolean;
  leadingAction?: ReactNode;
  action?: ReactNode;
  indent?: "none" | "nested";
  look?: "row" | "quiet" | "search";
  revealOverflow?: boolean;
  children?: ReactNode;
}

function rowSkin({
  stacked,
  indent,
  actioned,
  look,
}: {
  stacked: boolean;
  indent: NonNullable<AgentRowProps["indent"]>;
  actioned: boolean;
  look: NonNullable<AgentRowProps["look"]>;
}) {
  return [
    rowStyles.base,
    typeStep.uiMd,
    stacked && rowStyles.stacked,
    indent === "nested" && rowStyles.nested,
    actioned && rowStyles.actioned,
    look !== "row" && rowStyles.quiet,
    look === "search" && rowStyles.search,
  ];
}

function AgentRowLabel({
  wrapLabel,
  labelRef,
  trailing,
  displaceTrailing,
  detail,
  children,
}: {
  wrapLabel: boolean;
  labelRef?: Ref<HTMLSpanElement>;
  trailing: ReactNode;
  displaceTrailing: boolean;
  detail: ReactNode;
  children: ReactNode;
}) {
  return (
    <span {...stylex.props(rowStyles.stack)}>
      <span {...stylex.props(rowStyles.line, detail ? rowStyles.lineStacked : rowStyles.lineAlone)}>
        <span
          ref={labelRef}
          dir={typeof children === "string" ? "auto" : undefined}
          {...stylex.props(rowStyles.label, !wrapLabel && vocab.truncate)}
        >
          {children}
        </span>{" "}
        {trailing && (
          <span
            data-reveal={displaceTrailing ? "rest" : undefined}
            className={
              stylex.props(rowStyles.trailing, displaceTrailing && RESTING_GLYPH).className
            }
          >
            {trailing}
          </span>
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
  detail,
  trailing,
  keepTrailing = false,
  leadingAction,
  action,
  indent = "none",
  look = "row",
  revealOverflow = false,
  className,
  styles: callerStyles,
  children,
  type = "button",
  ...props
}: AgentRowProps) {
  const trackItem = useHoverTrackItem();
  const track = look === "search" ? null : trackItem;
  const revealsAction = Boolean(action);
  const keepActionInset = revealsAction && keepTrailing && Boolean(trailing);
  const overflowText = revealOverflow && typeof children === "string" ? children : undefined;
  const labelRef = useRef<HTMLSpanElement>(null);
  const tooltipActions = useRef<TooltipActions>(null);
  const clipped = useClampedText(labelRef, overflowText ?? "");
  useLayoutEffect(() => {
    // Leaving the row can restore its width while the pointer moves into the tooltip.
    if (!clipped && labelRef.current?.closest(".agent-row")?.matches(":hover, :focus-visible"))
      tooltipActions.current?.close();
  }, [clipped, overflowText]);
  const button = (
    <Button
      data-focus-inset={look === "search" ? undefined : ""}
      {...props}
      type={type}
      variant="ghost"
      size="sm"
      shape="row"
      active={active}
      onPointerEnter={(event) => {
        props.onPointerEnter?.(event);
        track?.onPointerEnter();
      }}
      styles={[
        rowSkin({
          stacked: Boolean(detail),
          indent: leadingAction ? "nested" : indent,
          actioned: revealsAction,
          look,
        }),
        track ? rowStyles.tracked : null,
        keepActionInset && rowStyles.actionInset,
        callerStyles,
      ]}
      className={clsx("agent-row", className)}
    >
      {track?.hovered && <ItemHighlight layoutId={track.layoutId} />}
      {icon && !leadingAction && (
        <Icon
          name={icon}
          size="md"
          {...stylex.props(rowStyles.glyph, detail ? rowStyles.glyphStacked : null)}
        />
      )}
      <AgentRowLabel
        wrapLabel={look === "search"}
        labelRef={overflowText ? labelRef : undefined}
        trailing={trailing}
        displaceTrailing={revealsAction && !keepActionInset}
        detail={detail}
      >
        {children}
      </AgentRowLabel>
    </Button>
  );
  const row = overflowText ? (
    <Tooltip
      label={
        <span aria-hidden="true" dir="auto">
          {overflowText}
        </span>
      }
      canOpen={() => {
        // Revealing More can narrow the title on the first hover or focus.
        const label = labelRef.current;
        return label !== null && label.scrollWidth > label.clientWidth;
      }}
      actionsRef={tooltipActions}
      side="right"
      sideOffset={8}
      delayDuration={500}
    >
      {button}
    </Tooltip>
  ) : (
    button
  );

  if (!action && !leadingAction) return row;

  return (
    <div className={stylex.props(rowStyles.host, ROW_GROUP).className}>
      {leadingAction && <span {...stylex.props(rowStyles.leadingActionSlot)}>{leadingAction}</span>}
      {row}
      {action && (
        <span
          data-reveal="hover"
          className={stylex.props(rowStyles.actionSlot, HOVER_ACTION).className}
        >
          {action}
        </span>
      )}
    </div>
  );
}
