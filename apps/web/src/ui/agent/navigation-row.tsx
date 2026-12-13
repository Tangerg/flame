import * as stylex from "@stylexjs/stylex";
import { type ReactNode, type Ref, useLayoutEffect, useRef } from "react";
import { clsx } from "clsx";
import { Icon, type IconName } from "@/ui/index";
import { reveal } from "@/ui/index";
import {
  ButtonPrimitive,
  type ButtonPrimitiveProps,
  Tooltip,
  type TooltipActions,
  useClampedText,
} from "@flame/ui";
import { ItemHighlight, useHoverTrackItem, vocab } from "@flame/ui";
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
    color: {
      default: color.foreground,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.foreground,
    },
    backgroundColor: {
      default: "transparent",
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
      default: "transparent",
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
  glyph: { flexShrink: 0, color: color.muted },
  glyphStacked: { marginTop: "1px" },
  stack: { display: "flex", minWidth: 0, flex: 1, flexDirection: "column", gap: "1px" },
  line: { display: "flex", minWidth: 0, alignItems: "center", gap: space.s2 },
  lineStacked: { lineHeight: leading.body },
  lineAlone: { lineHeight: leading.snug },
  label: { minWidth: 0, flex: 1 },
  trailing: { flexShrink: 0 },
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
  quiet: {
    color: {
      default: color.muted,
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": color.foreground,
      ":is([data-active])": color.foreground,
    },
  },
  search: {
    minHeight:
      "max(var(--control-height-lg), var(--density-row-height), var(--control-target-min))",
    borderRadius: radius.card,
    backgroundColor: {
      default: "var(--fill)",
      ":hover:not(:disabled, [aria-disabled=true], [data-disabled])": {
        default: "var(--fill)",
        "@media (hover: hover)": "var(--fill-hover)",
      },
      ":focus-visible": "var(--fill)",
    },
  },
});

const ROW_GROUP = [reveal.host] as const;

const RESTING_GLYPH = [reveal.displaced, rowStyles.fade] as const;

const HOVER_ACTION = [reveal.shown, rowStyles.fade] as const;

interface AgentRowProps extends Omit<ButtonPrimitiveProps, "children" | "className"> {
  className?: string;
  styles?: stylex.StyleXStyles;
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
  const skin = stylex.props(
    rowSkin({
      stacked: Boolean(detail),
      indent: leadingAction ? "nested" : indent,
      actioned: revealsAction,
      look,
    }),
    track ? rowStyles.tracked : null,
    keepActionInset && rowStyles.actionInset,
    callerStyles,
  );
  const button = (
    <ButtonPrimitive
      data-focus-inset={look === "search" ? undefined : ""}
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
    </ButtonPrimitive>
  );
  const row = overflowText ? (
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
          {overflowText}
        </span>
      </Tooltip.Content>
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
