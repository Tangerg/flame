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

export type TabsProps = BaseTabs.Root.Props;

function TabsRoot(props: TabsProps) {
  const previous = useRef<IndicatorPosition | null>(null);
  return (
    <PreviousIndicatorContext value={previous}>
      <BaseTabs.Root data-slot="tabs" {...props} />
    </PreviousIndicatorContext>
  );
}

export type TabsListProps = ComponentPropsWithRef<typeof BaseTabs.List>;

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
        // Actions beside a tab (such as a reorder button) own their own arrow keys.
        if (
          event.target !== event.currentTarget &&
          event.target instanceof Element &&
          !event.target.closest('[role="tab"]')
        ) {
          event.preventBaseUIHandler();
        }
      }}
    />
  );
}

export type TabProps = Omit<BaseTabs.Tab.Props, "render"> & {
  /** Draws it as another control, which takes these props as its own. */
  render?: (
    tab: ComponentPropsWithRef<"button">,
    state: { active: boolean },
  ) => ReactElement;
};

function Tab({ render = plainTab, ...props }: TabProps) {
  return (
    <BaseTabs.Tab
      data-slot="tabs-tab"
      {...props}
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
  const previousIndicator = use(PreviousIndicatorContext);
  const ref = useRef<HTMLSpanElement>(null);
  useImperativeHandle(externalRef, () => ref.current!, []);

  useLayoutEffect(() => {
    const indicator = ref.current;
    const list = indicator?.closest<HTMLElement>('[role="tablist"]');
    if (!indicator || !list || !previousIndicator) return;
    const previous = previousIndicator.current;
    previousIndicator.current = null;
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
      previousIndicator.current = position;
      queueMicrotask(() => {
        if (previousIndicator.current === position) {
          previousIndicator.current = null;
        }
      });
    };
  }, [previousIndicator]);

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

export type TabsPanelProps = ComponentPropsWithRef<typeof BaseTabs.Panel>;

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
