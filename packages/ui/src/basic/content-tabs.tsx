import { ChevronLeft, ChevronRight } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, type CSSProperties, type ReactNode } from "react";
import { controlStyles } from "../control.styles";
import { themeMs } from "../theme-motion";
import { color, motion, space, type } from "../tokens.stylex";
import { Icon } from "./font-scale";
import { ScrollShadow } from "./scroll-shadow";
import { segmentStyles } from "./segment.styles";
import { Tabs, type TabsListProps } from "./tabs";

const fade = 40;
const timeline = "--content-tabs";
const appear = stylex.keyframes({
  from: { opacity: 0, visibility: "hidden" },
  to: { opacity: 1, visibility: "visible" },
});

const styles = stylex.create({
  root: {
    display: "flex",
    flexDirection: "column",
    alignItems: "flex-start",
    gap: space.s2,
    minWidth: 0,
    maxWidth: "100%",
  },
  track: { padding: 0, timelineScope: timeline },
  scroller: {
    borderRadius: "inherit",
    scrollTimelineName: timeline,
    scrollTimelineAxis: "inline",
  },
  // The thumb passes behind every name, so the tabs share this stacking context.
  list: {
    isolation: "isolate",
    display: "inline-flex",
    gap: space.s0_5,
    padding: space.s0_5,
  },
  tab: { whiteSpace: "nowrap" },
  arrow: {
    position: "absolute",
    insetBlock: 0,
    display: "grid",
    placeItems: "center",
    width: fade / 2,
    color: {
      default: color.muted,
      ":hover": { default: null, "@media (hover: hover)": color.foreground },
    },
    cursor: "var(--cursor-interactive)",
    rotate: { ":dir(rtl)": "180deg" },
    transitionProperty: "color",
    transitionDuration: motion.color,
    // Without anything to scroll the timeline rests, and so does the arrow.
    opacity: 0,
    visibility: "hidden",
    animationName: appear,
    animationTimeline: timeline,
    animationTimingFunction: "linear",
    animationFillMode: "both",
    animationDuration: "auto !important",
  },
  back: { insetInlineStart: 0, animationRange: `0px ${fade}px` },
  forward: {
    insetInlineEnd: 0,
    animationRange: `calc(100% - ${fade}px) 100%`,
    animationDirection: "reverse",
  },
  panel: { width: "100%", minWidth: 0 },
});

export interface ContentTabsProps<Value extends string | number> {
  label: string;
  value: Value;
  onValueChange(value: NoInfer<Value>): void;
  items: readonly {
    value: Value;
    label: string;
    disabled?: boolean;
    content: ReactNode;
  }[];
  pending?: ReactNode;
  style?: CSSProperties;
}

const skipWaiting: TabsListProps["onKeyDown"] = (event) => {
  const { key, currentTarget, target } = event;
  if (
    event.defaultPrevented ||
    event.shiftKey ||
    event.ctrlKey ||
    event.altKey ||
    event.metaKey ||
    !(target instanceof HTMLButtonElement) ||
    !["ArrowLeft", "ArrowRight", "Home", "End"].includes(key)
  ) {
    return;
  }
  const tabs = Array.from(
    currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]'),
  );
  const rtl = getComputedStyle(currentTarget).direction === "rtl";
  const step =
    key === "End" || key === (rtl ? "ArrowRight" : "ArrowLeft") ? -1 : 1;
  let index =
    key === "Home" ? -1 : key === "End" ? tabs.length : tabs.indexOf(target);
  for (let i = 0; i < tabs.length; i++) {
    index = (index + step + tabs.length) % tabs.length;
    const tab = tabs[index]!;
    if (tab.matches(':disabled,[aria-disabled="true"]')) continue;
    if (i === 0) return;
    event.preventDefault();
    event.preventBaseUIHandler();
    tab.focus();
    return;
  }
};

/** Views of one content, of which one shows at a time. */
export function ContentTabs<Value extends string | number>({
  label,
  value,
  onValueChange,
  items,
  pending,
  style,
}: ContentTabsProps<Value>) {
  const scroller = useRef<HTMLDivElement>(null);
  const active =
    items.find((item) => item.value === value && !item.disabled) ??
    items.find((item) => !item.disabled);
  function turn(step: 1 | -1) {
    const el = scroller.current;
    if (!el) return;
    // RTL scrolls from 0 at the start edge toward negative offsets.
    const sign = getComputedStyle(el).direction === "rtl" ? -1 : 1;
    const reach = el.scrollWidth - el.clientWidth;
    const next = el.scrollLeft * sign + step * el.clientWidth * 0.8;
    el.scrollTo({
      left: sign * Math.min(reach, Math.max(0, next)),
      behavior: themeMs("med") ? "smooth" : "instant",
    });
  }
  return (
    <Tabs
      {...stylex.props(styles.root)}
      style={style}
      value={active?.value ?? null}
      onValueChange={(next) => {
        const item = items.find(
          (item) => item.value === next && !item.disabled,
        );
        if (item) onValueChange(item.value);
      }}
    >
      <div {...stylex.props(segmentStyles.track, styles.track)}>
        <ScrollShadow
          ref={scroller}
          orientation="horizontal"
          hideScrollBar
          clear
          size={fade}
          {...stylex.props(styles.scroller)}
        >
          <Tabs.List
            aria-label={label}
            onKeyDown={
              items.some((item) => item.disabled) ? skipWaiting : undefined
            }
            {...stylex.props(styles.list)}
          >
            {items.map((item) => (
              <Tabs.Tab
                key={item.value}
                value={item.value}
                disabled={item.disabled}
                {...stylex.props(
                  segmentStyles.segment,
                  styles.tab,
                  controlStyles.ringInside,
                  type.uiMd,
                  item === active && segmentStyles.chosen,
                  item.disabled && [
                    segmentStyles.disabled,
                    controlStyles.disabled,
                  ],
                )}
              >
                <Tabs.Indicator {...stylex.props(segmentStyles.thumb)} />
                {item.label}
              </Tabs.Tab>
            ))}
          </Tabs.List>
        </ScrollShadow>
        <button
          type="button"
          tabIndex={-1}
          aria-hidden="true"
          onClick={() => turn(-1)}
          {...stylex.props(styles.arrow, styles.back)}
        >
          <Icon glyph={ChevronLeft} size="xs" />
        </button>
        <button
          type="button"
          tabIndex={-1}
          aria-hidden="true"
          onClick={() => turn(1)}
          {...stylex.props(styles.arrow, styles.forward)}
        >
          <Icon glyph={ChevronRight} size="xs" />
        </button>
      </div>
      {active
        ? items.map((item) => (
            <Tabs.Panel
              key={item.value}
              value={item.value}
              {...stylex.props(styles.panel)}
            >
              {item.content}
            </Tabs.Panel>
          ))
        : pending}
    </Tabs>
  );
}
