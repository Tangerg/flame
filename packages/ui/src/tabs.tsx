import { Tabs as BaseTabs } from "@base-ui/react/tabs";
import { clsx } from "clsx";
import {
  createContext,
  use,
  useLayoutEffect,
  useMemo,
  useRef,
  type ComponentPropsWithRef,
  type ReactNode,
  type RefObject,
} from "react";
import { composeClassName } from "./class-name";
import {
  IconChevronDown,
  IconChevronLeft,
  IconChevronRight,
  IconChevronUp,
} from "./icons";
import { ScrollShadow } from "./scroll-shadow";
import { tabsVariants, type TabsVariants } from "./tabs.styles";

interface TabsState {
  slots: ReturnType<typeof tabsVariants>;
  orientation: "horizontal" | "vertical";
  /** The tab whose indicator was last shown, where the next indicator slides in from. */
  indicatorTab: RefObject<HTMLElement | null>;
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
}

function TabsRoot({
  align,
  className,
  orientation = "horizontal",
  variant,
  ...props
}: TabsProps) {
  const indicatorTab = useRef<HTMLElement | null>(null);
  const slots = useMemo(
    () => tabsVariants({ align, variant }, orientation === "vertical"),
    [align, orientation, variant],
  );
  const state = useMemo(
    () => ({ slots, orientation, indicatorTab }),
    [slots, orientation],
  );
  return (
    <TabsContext value={state}>
      <BaseTabs.Root
        data-slot="tabs"
        orientation={orientation}
        {...props}
        className={composeClassName(slots.base(), className)}
      />
    </TabsContext>
  );
}

function TabsListContainer(props: ComponentPropsWithRef<"div">) {
  return (
    <ListContainerContext value={props}>{props.children}</ListContainerContext>
  );
}

export interface TabsListProps extends BaseTabs.List.Props {
  children: ReactNode;
}

function TabsList({
  activateOnFocus = true,
  className,
  ...props
}: TabsListProps) {
  const { orientation, slots } = useTabs();
  const container = use(ListContainerContext);
  const scroller = useRef<HTMLDivElement | null>(null);
  const vertical = orientation === "vertical";
  const listClassName = composeClassName(
    slots.tabList(Boolean(container)),
    className,
  );

  if (!container) {
    return (
      <BaseTabs.List
        data-slot="tabs-list"
        activateOnFocus={activateOnFocus}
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
    el.scrollTo({ behavior: "smooth", [vertical ? "top" : "left"]: next });
  };

  return (
    <BaseTabs.List
      data-slot="tabs-list"
      activateOnFocus={activateOnFocus}
      {...props}
      className={listClassName}
      render={(listProps) => (
        <div
          data-slot="tabs-list-container"
          {...containerProps}
          className={clsx(slots.tabListContainer(), containerClassName)}
        >
          <ScrollShadow
            ref={scroller}
            hideScrollBar
            className={slots.scroller()}
            orientation={orientation}
            size={64}
          >
            <div {...listProps} />
          </ScrollShadow>
          <button
            aria-label={vertical ? "Scroll tabs up" : "Scroll tabs left"}
            data-tabs-scroll="prev"
            className={slots.scrollPrev()}
            tabIndex={-1}
            type="button"
            onClick={() => scrollBy(-1)}
          >
            {vertical ? <IconChevronUp /> : <IconChevronLeft />}
          </button>
          <button
            aria-label={vertical ? "Scroll tabs down" : "Scroll tabs right"}
            data-tabs-scroll="next"
            className={slots.scrollNext()}
            tabIndex={-1}
            type="button"
            onClick={() => scrollBy(1)}
          >
            {vertical ? <IconChevronDown /> : <IconChevronRight />}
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
        (state) => slots.tab(state, Boolean(container)),
        className,
      )}
    />
  );
}

function TabsIndicator({ className, ...props }: ComponentPropsWithRef<"span">) {
  const { slots, indicatorTab } = useTabs();
  const selected = use(TabSelectedContext);
  const container = use(ListContainerContext);
  const ref = useRef<HTMLSpanElement>(null);

  // Each selected tab mounts its own indicator, so the new one starts from the previous tab's
  // box and transitions into place, as React Aria's SelectionIndicator does for HeroUI.
  useLayoutEffect(() => {
    const indicator = ref.current;
    const tab = indicator?.parentElement;
    if (!indicator || !tab) return;
    const previous = indicatorTab.current;
    indicatorTab.current = tab;
    if (!previous?.isConnected || previous === tab) return;
    const from = previous.getBoundingClientRect();
    const to = tab.getBoundingClientRect();
    const { style } = indicator;
    style.transition = "none";
    style.translate = `${from.left - to.left}px ${from.top - to.top}px`;
    style.width = `${from.width}px`;
    style.height = `${from.height}px`;
    indicator.getBoundingClientRect();
    for (const property of ["transition", "translate", "width", "height"]) {
      style.removeProperty(property);
    }
  }, [indicatorTab, selected]);

  if (!selected) return null;
  return (
    <span
      ref={ref}
      aria-hidden="true"
      data-slot="tabs-indicator"
      {...props}
      className={clsx(slots.tabIndicator(Boolean(container)), className)}
    />
  );
}

export type TabsPanelProps = BaseTabs.Panel.Props;

function TabsPanel({ className, ...props }: TabsPanelProps) {
  const { slots } = useTabs();
  return (
    <BaseTabs.Panel
      data-slot="tabs-panel"
      {...props}
      className={composeClassName(
        (state) => slots.tabPanel(state.transitionStatus === "ending"),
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
