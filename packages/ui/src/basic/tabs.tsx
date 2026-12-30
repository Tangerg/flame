import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
} from "@flame/icons/react";
import { Tabs as BaseTabs } from "@base-ui/react/tabs";
import { clsx } from "clsx";
import {
  createContext,
  use,
  useImperativeHandle,
  useLayoutEffect,
  useMemo,
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type RefObject,
} from "react";
import { composeClassName } from "../class-name";
import { isImeKey } from "../keyboard";
import { ScrollShadow } from "./scroll-shadow";
import { tabsVariants, type TabsVariants } from "./tabs.styles";

interface TabsState {
  slots: ReturnType<typeof tabsVariants> | null;
  orientation: "horizontal" | "vertical";
  previousIndicator: RefObject<IndicatorPosition | null>;
}

interface IndicatorPosition {
  element: HTMLSpanElement;
  list: HTMLElement;
  left: number;
  right: number;
  top: number;
  width: string;
  height: string;
}

const TabsContext = createContext<TabsState | null>(null);
const ListContainerContext = createContext<ComponentPropsWithRef<"div"> | null>(
  null,
);
const TabSelectedContext = createContext(false);

function useTabs(): TabsState {
  const tabs = use(TabsContext);
  if (!tabs) throw new Error("tabs parts must render inside Tabs");
  return tabs;
}

export interface TabsProps extends BaseTabs.Root.Props, TabsVariants {
  children: ReactNode;
  unstyled?: boolean;
}

function TabsRoot({
  align,
  className,
  orientation = "horizontal",
  variant,
  unstyled = false,
  ...props
}: TabsProps) {
  const previousIndicator = useRef<IndicatorPosition | null>(null);
  const slots = useMemo(
    () =>
      unstyled
        ? null
        : tabsVariants({ align, variant }, orientation === "vertical"),
    [align, orientation, unstyled, variant],
  );
  const state = useMemo(
    () => ({ slots, orientation, previousIndicator }),
    [slots, orientation],
  );
  return (
    <TabsContext value={state}>
      <BaseTabs.Root
        data-slot="tabs"
        orientation={orientation}
        {...props}
        className={composeClassName(slots?.base(), className)}
      />
    </TabsContext>
  );
}

function TabsListContainer(props: ComponentPropsWithRef<"div">) {
  return (
    <ListContainerContext value={props}>{props.children}</ListContainerContext>
  );
}

export interface TabsListProps extends ComponentPropsWithRef<
  typeof BaseTabs.List
> {
  children: ReactNode;
}

function TabsList({
  activateOnFocus = true,
  className,
  onKeyDown,
  ...props
}: TabsListProps) {
  const { orientation, slots } = useTabs();
  const container = use(ListContainerContext);
  const scroller = useRef<HTMLDivElement | null>(null);
  const vertical = orientation === "vertical";
  const listClassName = composeClassName(
    slots?.tabList(Boolean(container)),
    className,
  );

  // Actions beside a tab (such as a reorder button) own their own arrow keys.
  const handleKeyDown: NonNullable<TabsListProps["onKeyDown"]> = (event) => {
    if (isImeKey(event.nativeEvent)) {
      event.preventBaseUIHandler();
      return;
    }
    onKeyDown?.(event);
    if (
      event.target !== event.currentTarget &&
      event.target instanceof Element &&
      !event.target.closest('[role="tab"]')
    ) {
      event.preventBaseUIHandler();
    }
  };

  if (!container) {
    return (
      <BaseTabs.List
        data-slot="tabs-list"
        activateOnFocus={activateOnFocus}
        onKeyDown={handleKeyDown}
        {...props}
        className={listClassName}
      />
    );
  }

  const {
    children: _children,
    className: containerClassName,
    ...containerProps
  } = container;
  const scrollBy = (direction: 1 | -1) => {
    const el = scroller.current;
    if (!el) return;
    const size = vertical ? el.clientHeight : el.clientWidth;
    const max = Math.max(
      0,
      (vertical ? el.scrollHeight : el.scrollWidth) - size,
    );
    // RTL scrolls from 0 at the start edge toward negative offsets.
    const rtl = !vertical && getComputedStyle(el).direction === "rtl";
    const current = vertical ? el.scrollTop : el.scrollLeft;
    // Clamping lands a press near the edge flush on it instead of past the content, which
    // can cut a smooth scroll short.
    const next = Math.min(
      rtl ? 0 : max,
      Math.max(
        rtl ? -max : 0,
        current + direction * size * 0.8 * (rtl ? -1 : 1),
      ),
    );
    if (next === current) return;
    const reduceMotion =
      el.closest('[data-motion="off"], [data-reduce-motion="true"]') ||
      matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollTo({
      behavior: reduceMotion ? "instant" : "smooth",
      [vertical ? "top" : "left"]: next,
    });
  };

  return (
    <BaseTabs.List
      data-slot="tabs-list"
      activateOnFocus={activateOnFocus}
      onKeyDown={handleKeyDown}
      {...props}
      className={listClassName}
      render={(listProps) => (
        <div
          data-slot="tabs-list-container"
          {...containerProps}
          className={clsx(slots?.tabListContainer(), containerClassName)}
        >
          <ScrollShadow
            ref={scroller}
            hideScrollBar
            className={slots?.scroller()}
            orientation={orientation}
            data-scroll-shadow-mode="controlled"
            size={40}
          >
            <div {...listProps} />
          </ScrollShadow>
          <button
            aria-hidden="true"
            data-tabs-scroll="prev"
            className={slots?.scrollPrev()}
            tabIndex={-1}
            type="button"
            onClick={() => scrollBy(-1)}
          >
            {vertical ? <ChevronUp /> : <ChevronLeft />}
          </button>
          <button
            aria-hidden="true"
            data-tabs-scroll="next"
            className={slots?.scrollNext()}
            tabIndex={-1}
            type="button"
            onClick={() => scrollBy(1)}
          >
            {vertical ? <ChevronDown /> : <ChevronRight />}
          </button>
        </div>
      )}
    />
  );
}

export type TabProps = BaseTabs.Tab.Props;

function Tab({ className, ...props }: TabProps) {
  const { slots } = useTabs();
  const container = use(ListContainerContext);
  return (
    <BaseTabs.Tab
      data-slot="tabs-tab"
      {...props}
      // Base UI marks the current tab `data-active`; HeroUI styles it as selected.
      render={(tabProps, state) => (
        <button {...tabProps} data-selected={state.active ? "" : undefined}>
          <TabSelectedContext value={state.active}>
            {tabProps.children}
          </TabSelectedContext>
        </button>
      )}
      className={composeClassName(
        (state) => slots?.tab(state, Boolean(container)),
        className,
      )}
    />
  );
}

function TabsIndicator(props: ComponentPropsWithRef<"span">) {
  const selected = use(TabSelectedContext);
  return selected ? <SelectedTabIndicator {...props} /> : null;
}

function SelectedTabIndicator({
  className,
  ref: externalRef,
  ...props
}: ComponentPropsWithRef<"span">) {
  const { slots, previousIndicator } = useTabs();
  const container = use(ListContainerContext);
  const ref = useRef<HTMLSpanElement>(null);
  useImperativeHandle(externalRef, () => ref.current!, []);

  useLayoutEffect(() => {
    const indicator = ref.current;
    const list = indicator?.closest<HTMLElement>('[role="tablist"]');
    if (!indicator || !list) return;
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
      className={clsx(slots?.tabIndicator(Boolean(container)), className)}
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

function TabsPanel({ className, ...props }: TabsPanelProps) {
  const { slots } = useTabs();
  return (
    <BaseTabs.Panel
      data-slot="tabs-panel"
      {...props}
      className={composeClassName(
        (state) => slots?.tabPanel(state.transitionStatus === "ending"),
        className,
      )}
    />
  );
}

export const Tabs = Object.assign(TabsRoot, {
  Root: TabsRoot,
  ListContainer: TabsListContainer,
  List: TabsList,
  Tab,
  Indicator: TabsIndicator,
  Panel: TabsPanel,
});
