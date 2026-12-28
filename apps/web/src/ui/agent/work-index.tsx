import * as stylex from "@stylexjs/stylex";
import { type ReactNode } from "react";
import { clsx } from "clsx";
import { actionVisibility, ButtonPrimitive, HoverTrack, useHoverTrackItem } from "@flame/ui";
import { color, font, motion, radius, space, type, weight } from "@flame/ui/tokens.stylex";
import { chevron, Icon } from "@/ui/index";
import { rowControl } from "@/ui/agent/row-control";
import { ScrollArea } from "@/ui/atoms/scroll-area";
const styles = stylex.create({
  scroll: {
    paddingInline: "var(--density-navigation-gutter)",
    paddingBottom: "calc(var(--spacing) * 5)",
    paddingTop: "calc(var(--spacing) * 2)",
  },
  sections: { display: "flex", flexDirection: "column" },
  group: { display: "flex", flexDirection: "column", gap: "var(--density-navigation-group-gap)" },
  item: { minWidth: 0, display: { default: "block", ":empty": "none" } },
  heading: {
    display: "flex",
    alignItems: "center",
    gap: space.s1,
    minHeight: "max(var(--density-row-height), var(--control-target-min))",
    paddingInlineEnd: space.s1,
  },
  title: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    margin: 0,
    fontFamily: font.sans,
    fontWeight: weight.regular,
  },
  fold: {
    display: "flex",
    minWidth: 0,
    flex: 1,
    alignItems: "center",
    gap: space.s1,
    minHeight: "max(var(--control-height-sm), var(--control-target-min))",
    paddingInline: space.s2,
    borderRadius: radius.row,
    fontWeight: "inherit",
    textAlign: "start",
    color: { default: color.foregroundFaint, ":hover": color.foreground },
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  count: { fontVariantNumeric: "tabular-nums" },
  indicator: {
    transitionProperty: "rotate, opacity",
  },
  footer: {
    display: "flex",
    alignItems: "center",
    gap: "calc(var(--spacing) * 1)",
    paddingInlineStart: "var(--density-navigation-gutter)",
    // The last button's icon falls on the same column as the marks in the rows above.
    paddingInlineEnd:
      "calc(var(--density-navigation-gutter) + var(--spacing) * 4 - var(--control-height-sm) / 2)",
    paddingBottom: "calc(var(--spacing) * 2.5)",
    paddingTop: "calc(var(--spacing) * 2)",
  },
});

export function AgentWorkIndexBody({ children }: { children: ReactNode }) {
  return (
    <ScrollArea className={clsx("agent-index-scroll", stylex.props(styles.scroll).className)}>
      <HoverTrack styles={styles.sections}>{children}</HoverTrack>
    </ScrollArea>
  );
}

export function AgentWorkIndexSection({ children }: { children: ReactNode }) {
  return (
    <div className={clsx("agent-index-section", stylex.props(styles.item).className)}>
      {children}
    </div>
  );
}

export function AgentWorkIndexHeading({
  open,
  controls,
  count,
  action,
  onToggle,
  children,
}: {
  open: boolean;
  controls: string;
  count?: number;
  action?: ReactNode;
  onToggle(): void;
  children: string;
}) {
  // Reaching the heading ends the highlight on the row the pointer came from.
  const track = useHoverTrackItem();
  return (
    <div
      onPointerEnter={track?.onPointerEnter}
      {...stylex.props(styles.heading, rowControl.slot, actionVisibility.host)}
    >
      <h2 {...stylex.props(styles.title, type.uiSm)}>
        <ButtonPrimitive
          data-focus-inset=""
          aria-expanded={open}
          aria-controls={controls}
          onClick={onToggle}
          {...stylex.props(styles.fold, type.uiSm)}
        >
          {children}
          {count !== undefined && <span {...stylex.props(styles.count)}>{count}</span>}
          <Icon
            name="chevron-down"
            size="xs"
            {...stylex.props(
              chevron.base,
              styles.indicator,
              open ? actionVisibility.shown : chevron.shut,
            )}
          />
        </ButtonPrimitive>
      </h2>
      {action}
    </div>
  );
}

export function AgentWorkIndexGroupList({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  return (
    <div
      data-slot="work-index-group"
      className={clsx(stylex.props(styles.group).className, className)}
    >
      {children}
    </div>
  );
}

export function AgentWorkIndexFooter({ children }: { children: ReactNode }) {
  return <div {...stylex.props(styles.footer)}>{children}</div>;
}
