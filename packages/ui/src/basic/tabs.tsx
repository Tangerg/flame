import { Tabs as BaseTabs } from "@base-ui/react/tabs";
import * as stylex from "@stylexjs/stylex";
import { clsx } from "clsx";
import {
  createContext,
  use,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  type ComponentPropsWithRef,
  type KeyboardEvent,
  type ReactElement,
  type RefObject,
} from "react";
import { isImeKey } from "../keyboard";
import { motion } from "../tokens.stylex";

const styles = stylex.create({
  indicator: {
    "@layer components": {
      position: "absolute",
      insetInlineStart: 0,
      top: 0,
      width: "100%",
      height: "100%",
      borderRadius: "inherit",
      zIndex: -1,
      pointerEvents: "none",
      // Forced colors drop fills and shadows, and draw this outline instead.
      outline: "2px solid transparent",
      outlineOffset: -2,
      transitionProperty: "translate, width, height",
      transitionDuration: motion.med,
      transitionTimingFunction: motion.easeOut,
    },
  },
});

interface IndicatorPosition {
  element: HTMLSpanElement;
  list: HTMLElement;
  left: number;
  right: number;
  top: number;
  width: string;
  height: string;
}

const PreviousIndicatorContext =
  createContext<RefObject<IndicatorPosition | null> | null>(null);
const SelectedContext = createContext(false);

export interface TabsProps<Value extends string | number> extends Omit<
  ComponentPropsWithRef<"div">,
  "defaultValue"
> {
  /** `null` while no tab is selected. */
  value: Value | null;
  onValueChange?(value: Value): void;
  orientation?: "horizontal" | "vertical";
}

function TabsRoot<Value extends string | number>(props: TabsProps<Value>) {
  const previous = useRef<IndicatorPosition | null>(null);
  return (
    <PreviousIndicatorContext value={previous}>
      <BaseTabs.Root data-slot="tabs" {...props} />
    </PreviousIndicatorContext>
  );
}

export interface TabsListProps extends ComponentPropsWithRef<"div"> {
  /** The arrow keys select the tab that they come to. */
  activateOnFocus?: boolean;
  /** From the last tab the arrow keys go on to the first one. */
  loopFocus?: boolean;
}

function TabsList({ onKeyDown, ...props }: TabsListProps) {
  return (
    <BaseTabs.List
      data-slot="tabs-list"
      activateOnFocus
      {...props}
      onKeyDown={(event) => {
        if (isImeKey(event.nativeEvent)) {
          event.preventBaseUIHandler();
          return;
        }
        onKeyDown?.(event);
        const { target, currentTarget } = event;
        // Actions beside a tab (such as a reorder button) own their own arrow keys.
        const isBesideTab =
          target !== currentTarget &&
          target instanceof Element &&
          !target.closest('[role="tab"]');
        if (isBesideTab || passDisabledTabs(event)) {
          event.preventBaseUIHandler();
        }
      }}
    />
  );
}

/** Base UI stops at a disabled tab, which has nothing to show. */
function passDisabledTabs(event: KeyboardEvent<HTMLDivElement>): boolean {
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
    return false;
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
    if (i === 0) return false;
    event.preventDefault();
    tab.focus();
    return true;
  }
  return false;
}

export interface TabProps extends Omit<
  ComponentPropsWithRef<"button">,
  "value"
> {
  value: string | number;
  /** A press may turn into a drag, so the tab is selected once it is let go. */
  isDraggable?: boolean;
  /** Draws it as another control, which takes these props as its own. */
  render?(
    tab: ComponentPropsWithRef<"button">,
    state: { active: boolean },
  ): ReactElement;
}

function Tab({ isDraggable, onFocus, render = plainTab, ...props }: TabProps) {
  return (
    <BaseTabs.Tab
      data-slot="tabs-tab"
      {...props}
      onFocus={(event) => {
        onFocus?.(event);
        if (isDraggable && event.currentTarget.matches(":active")) {
          event.preventBaseUIHandler();
        }
      }}
      render={(tab, state) => (
        <SelectedContext value={state.active}>
          {render(tab, state)}
        </SelectedContext>
      )}
    />
  );
}

function plainTab(tab: ComponentPropsWithRef<"button">) {
  return <button {...tab} />;
}

/** Lies under the selected tab and slides there from the one before. */
function TabsIndicator(props: ComponentPropsWithRef<"span">) {
  return use(SelectedContext) ? <SelectedTabIndicator {...props} /> : null;
}

function SelectedTabIndicator({
  className,
  ref: externalRef,
  ...props
}: ComponentPropsWithRef<"span">) {
  const previousRef = use(PreviousIndicatorContext);
  const ref = useRef<HTMLSpanElement>(null);
  useImperativeHandle(externalRef, () => ref.current!, []);

  useLayoutEffect(() => {
    const indicator = ref.current;
    const list = indicator?.closest<HTMLElement>('[role="tablist"]');
    if (!indicator || !list || !previousRef) return;
    const previous = previousRef.current;
    previousRef.current = null;
    const css = getComputedStyle(indicator);
    if (
      previous?.list === list &&
      previous.element !== indicator &&
      css.transitionProperty !== "none"
    ) {
      const to = indicatorPosition(indicator, list, css);
      const x =
        css.direction === "rtl"
          ? previous.right - to.right
          : previous.left - to.left;
      const { style } = indicator;
      const authoredStyle = style.cssText;
      style.transitionProperty = "none";
      style.translate = `${x}px ${previous.top - to.top}px`;
      if (previous.width !== to.width) style.width = previous.width;
      if (previous.height !== to.height) style.height = previous.height;
      indicator.getBoundingClientRect();
      style.cssText = authoredStyle;
    }

    return () => {
      // Capture the painted indicator before detaching it, including an interrupted move.
      // The list origin keeps the transfer stable when the scroller brings the new tab into view.
      if (!indicator.isConnected || !indicator.getClientRects().length) return;
      const position = indicatorPosition(
        indicator,
        list,
        getComputedStyle(indicator),
      );
      previousRef.current = position;
      queueMicrotask(() => {
        if (previousRef.current === position) previousRef.current = null;
      });
    };
  }, [previousRef]);

  return (
    <span
      ref={ref}
      aria-hidden="true"
      data-slot="tabs-indicator"
      {...props}
      className={clsx(stylex.props(styles.indicator).className, className)}
    />
  );
}

/** How the indicator moves among some tabs, while it does. */
export function indicatorSlide(tabs: Element): CSSTransition | undefined {
  return tabs
    .querySelector('[data-slot="tabs-indicator"]')
    ?.getAnimations()
    .find(
      (animation): animation is CSSTransition =>
        animation instanceof CSSTransition &&
        animation.transitionProperty === "translate",
    );
}

function indicatorPosition(
  element: HTMLSpanElement,
  list: HTMLElement,
  css: CSSStyleDeclaration,
): IndicatorPosition {
  const box = element.getBoundingClientRect();
  const origin = list.getBoundingClientRect();
  return {
    element,
    list,
    left: box.left - origin.left,
    right: box.right - origin.left,
    top: box.top - origin.top,
    width: css.width,
    height: css.height,
  };
}

export interface TabsPanelProps extends ComponentPropsWithRef<"div"> {
  value: string | number;
  /** Keeps what stands in it while another tab is selected. */
  keepMounted?: boolean;
}

function TabsPanel(props: TabsPanelProps) {
  return <BaseTabs.Panel data-slot="tabs-panel" {...props} />;
}

/** The behavior of tabs, in the look of the component that shows them. */
export const Tabs = Object.assign(TabsRoot, {
  List: TabsList,
  Tab,
  Indicator: TabsIndicator,
  Panel: TabsPanel,
});
