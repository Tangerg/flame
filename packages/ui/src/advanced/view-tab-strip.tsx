import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";
import { useContentVisible } from "../content-visibility";
import { handoffFocus } from "../focus";
import { indicatorSlide } from "../basic/tabs";
import { hasScrollRange } from "../scroll-reach";
import { space } from "../tokens.stylex";

const fade = ":is([data-overflow-start], [data-overflow-end])";
const mask =
  "linear-gradient(to right, transparent calc(var(--tab-fade-start, 0px) / 3), #000 var(--tab-fade-start, 0px), #000 calc(100% - var(--tab-fade-end, 0px)), transparent calc(100% - var(--tab-fade-end, 0px) / 3))";
const styles = stylex.create({
  strip: {
    display: { default: "flex", ":is([hidden])": "none" },
    minWidth: 0,
    alignItems: "center",
    gap: space.s1,
  },
  viewport: {
    display: "flex",
    minWidth: 0,
    flex: "0 1 auto",
    alignItems: "center",
    paddingBlock: space.s1,
    overflowX: "auto",
    overscrollBehaviorInline: "contain",
    overflowAnchor: "none",
    scrollPaddingInline: space.s3,
    scrollbarWidth: "none",
    "--tab-fade-start": {
      default: null,
      ":is([data-overflow-start])": space.s3,
    },
    "--tab-fade-end": { default: null, ":is([data-overflow-end])": space.s3 },
    WebkitMaskImage: { default: null, [fade]: mask },
    maskImage: { default: null, [fade]: mask },
    "::-webkit-scrollbar": { display: "none" },
  },
  switcher: {
    flexShrink: 0,
    display: {
      default: "flex",
      ':is([data-slot="view-tab-strip"]:not([data-overflow]) > *):not(:has(:focus-visible, [aria-expanded="true"]))':
        "none",
    },
  },
});

/** Goes on each tab of the strip, which finds it by this. */
export function stripTab(
  id: string,
  { isActive, isDragged }: { isActive: boolean; isDragged: boolean },
) {
  return {
    "data-view-tab": id,
    "data-active": isActive ? "" : undefined,
    "data-dragging": isDragged ? "" : undefined,
  };
}

/** The id of the tab that an element stands in. */
export function closestViewTab(element: Element): string | undefined {
  return element.closest<HTMLElement>("[data-view-tab]")?.dataset.viewTab;
}

/** What scrolls the tab that an element stands in. */
export function closestTabViewport(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>('[data-slot="view-tab-viewport"]');
}

/** The control of the active tab within an element. */
export function activeTabIn(element: Element): HTMLElement | null {
  return element.querySelector<HTMLElement>(
    '[data-view-tab][data-active] [role="tab"]',
  );
}

function tabOverflow(element: HTMLElement, available = element.clientWidth) {
  // A departing indicator or a dragged tab can temporarily extend scrollWidth.
  const last = element.querySelector<HTMLElement>("[data-view-tab]:last-child");
  if (!last) return 0;
  // Offset and width round separately. Counting a single extra pixel can
  // repeatedly show and hide the switcher as it changes the strip's width.
  const content = last.offsetLeft + last.offsetWidth;
  return hasScrollRange(content, available) ? content - available : 0;
}

function reflectOverflow(element: HTMLElement): void {
  const maxScrollLeft = tabOverflow(element);
  element.toggleAttribute("data-overflow-start", element.scrollLeft > 1);
  element.toggleAttribute(
    "data-overflow-end",
    maxScrollLeft - element.scrollLeft > 1,
  );
}

export function revealActiveTab(origin: HTMLElement | null) {
  const strip = origin
    ?.closest('[data-slot="view-tab-strip"]')
    ?.querySelector<HTMLElement>('[data-slot="view-tab-viewport"]');
  if (strip) strip.scrollLeft = activeTabOffset(strip);
}

function activeTabOffset(element: HTMLElement) {
  const start = element.scrollLeft;
  const activeRow = element.querySelector<HTMLElement>(
    "[data-view-tab][data-active]:not([data-dnd-dragging])",
  );
  if (!activeRow || !element.clientWidth) return start;
  const { offsetLeft, offsetWidth } = activeRow;
  const edgeHint = Math.min(
    Number.parseFloat(getComputedStyle(element).scrollPaddingInlineStart),
    Math.max(0, (element.clientWidth - offsetWidth) / 2),
  );
  const left = offsetLeft - edgeHint;
  const right = offsetLeft + offsetWidth + edgeHint - element.clientWidth;
  const target = Math.min(left, Math.max(start, right));
  return Math.max(0, Math.min(tabOverflow(element), target));
}

export function ViewTabStrip({
  viewport: viewportRef,
  tabs,
  selectedId,
  overflowMenu,
  children,
}: {
  viewport: RefObject<HTMLDivElement | null>;
  tabs: readonly { id: string }[];
  selectedId: string | null;
  overflowMenu: ReactNode;
  children: ReactNode;
}) {
  const stripRef = useRef<HTMLDivElement>(null);
  const scrollFrame = useRef(0);
  const visible = useContentVisible();
  const tabOrder = JSON.stringify(tabs.map(({ id }) => id));

  useLayoutEffect(() => {
    const root = viewportRef.current;
    const strip = stripRef.current;
    if (!visible || !root || !strip || strip.hidden) return;
    if (root.ownerDocument.activeElement === root) {
      handoffFocus(root, activeTabIn(root));
    }
    const interrupt = () => cancelAnimationFrame(scrollFrame.current);
    const reflect = () => {
      interrupt();
      // Count the switcher's space as available so it disappears as soon as the tabs fit.
      strip.toggleAttribute(
        "data-overflow",
        tabOverflow(root, strip.clientWidth) > 0,
      );
      // A drop keeps the part of the strip the user just scrolled to.
      if (!root.querySelector("[data-dragging]")) {
        root.scrollLeft = activeTabOffset(root);
      }
      reflectOverflow(root);
    };
    // The switcher changes the viewport and tab widths. Apply the new
    // layout outside the observer's own delivery cycle.
    let layoutFrame = 0;
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(layoutFrame);
      layoutFrame = requestAnimationFrame(reflect);
    });
    observer.observe(strip);
    observer.observe(root);
    for (const tab of root.querySelectorAll("[data-view-tab]")) {
      observer.observe(tab);
    }
    const scrolled = () => reflectOverflow(root);
    const wheel = (event: WheelEvent) => {
      interrupt();
      if (event.ctrlKey || event.shiftKey || event.deltaX || !event.deltaY) {
        return;
      }
      if (!tabOverflow(root)) return;
      const unit =
        event.deltaMode === WheelEvent.DOM_DELTA_PAGE
          ? root.clientWidth
          : event.deltaMode === WheelEvent.DOM_DELTA_LINE
            ? root.clientHeight
            : 1;
      event.preventDefault();
      root.scrollLeft += event.deltaY * unit;
    };
    root.addEventListener("scroll", scrolled, { passive: true });
    root.addEventListener("pointerdown", interrupt);
    root.addEventListener("wheel", wheel, { passive: false });
    reflect();
    return () => {
      observer.disconnect();
      cancelAnimationFrame(layoutFrame);
      root.removeEventListener("scroll", scrolled);
      root.removeEventListener("pointerdown", interrupt);
      root.removeEventListener("wheel", wheel);
    };
  }, [viewportRef, tabOrder, visible]);

  useLayoutEffect(() => {
    const root = viewportRef.current;
    if (!root || !selectedId) return;
    const from = root.scrollLeft;
    const to = activeTabOffset(root);
    if (from === to) return;
    // Match the indicator's actual curve, including an interrupted switch. A separate
    // smooth scroll lets the highlight pass the selected tab and leave the viewport.
    const slide = indicatorSlide(root);
    const follow = () => {
      const progress = slide?.effect?.getComputedTiming().progress ?? 1;
      root.scrollLeft = from + (to - from) * progress;
      if (progress < 1) scrollFrame.current = requestAnimationFrame(follow);
    };
    follow();
    return () => cancelAnimationFrame(scrollFrame.current);
  }, [viewportRef, selectedId]);

  return (
    <div
      ref={stripRef}
      hidden={!tabs.length}
      data-slot="view-tab-strip"
      {...stylex.props(styles.strip)}
    >
      {/* Keep focus here while navigation chooses the successor of a closed tab. */}
      <div
        ref={viewportRef}
        tabIndex={-1}
        data-slot="view-tab-viewport"
        {...stylex.props(styles.viewport)}
      >
        {children}
      </div>
      <div {...stylex.props(styles.switcher)}>{overflowMenu}</div>
    </div>
  );
}
