import { useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";
import { handoffFocus } from "@flame/ui";
import type { IconName } from "@/ui/icons/index";

export interface AgentDockTab {
  id: string;
  title: string;
  icon?: IconName;
  fileLabel?: { name: string; directory?: string; path: string; pinned?: boolean };
  badge?: ReactNode;
  description?: string;
  pin?: { label: string; action: () => void };
  active?: boolean;
  onClose: () => void;
  closeLabel: string;
  onCloseOthers?: () => void;
  closeOthersLabel?: string;
  onCloseAll?: () => void;
  closeAllLabel?: string;
}

function tabOverflow(element: HTMLElement, available = element.clientWidth) {
  // A departing indicator or a dragged tab can temporarily extend scrollWidth.
  const last = element.querySelector<HTMLElement>("[data-dock-tab-row]:last-child");
  if (!last) return 0;
  // Position and width round separately. Counting the extra pixel makes the switcher
  // widen an otherwise fitting strip, disappear, then reappear on the next resize.
  const overflow = last.offsetLeft + last.offsetWidth - available;
  return overflow > 1 ? overflow : 0;
}

function reflectDockTabOverflow(element: HTMLElement): void {
  const maxScrollLeft = tabOverflow(element);
  element.toggleAttribute("data-overflow-start", element.scrollLeft > 1);
  element.toggleAttribute("data-overflow-end", maxScrollLeft - element.scrollLeft > 1);
}

/** The current tab of the Dock that holds the element. */
export function activeDockTab(element: HTMLElement | null) {
  return (
    element
      ?.closest(".agent-context-dock")
      ?.querySelector<HTMLElement>('[data-dock-tab-row][data-active] [role="tab"]') ?? null
  );
}

export function revealActiveDockTab(origin: HTMLElement | null) {
  const strip = origin
    ?.closest(".agent-dock-tab-strip")
    ?.querySelector<HTMLElement>(".agent-dock-tabs");
  if (strip) strip.scrollLeft = activeTabOffset(strip);
}

function activeTabOffset(element: HTMLElement) {
  const start = element.scrollLeft;
  const activeRow = element.querySelector<HTMLElement>(
    "[data-dock-tab-row][data-active]:not([data-dnd-dragging])",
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

export function DockTabStrip({
  viewport,
  tabs,
  overflowMenu,
  children,
}: {
  viewport: RefObject<HTMLDivElement | null>;
  tabs: readonly AgentDockTab[];
  overflowMenu: ReactNode;
  children: ReactNode;
}) {
  const stripRef = useRef<HTMLDivElement>(null);
  const scrollFrame = useRef(0);
  const selectedId = tabs.find((tab) => tab.active)?.id;
  const tabStructure = JSON.stringify(
    tabs.map(({ id, title, fileLabel }) => [id, title, fileLabel?.pinned]),
  );

  useLayoutEffect(() => {
    const root = viewport.current;
    const strip = stripRef.current;
    if (!root || !strip || strip.hidden) return;
    if (root.ownerDocument.activeElement === root) handoffFocus(root, activeDockTab(root));
    const interrupt = () => cancelAnimationFrame(scrollFrame.current);
    const reflect = () => {
      interrupt();
      // Count the switcher's space as available so it disappears as soon as the tabs fit.
      strip.toggleAttribute("data-overflow", tabOverflow(root, strip.clientWidth) > 0);
      // A drop keeps the part of the strip the user just scrolled to.
      if (!root.querySelector("[data-dragging]")) root.scrollLeft = activeTabOffset(root);
      reflectDockTabOverflow(root);
    };
    const observer = new ResizeObserver(reflect);
    observer.observe(strip);
    observer.observe(root);
    const scrolled = () => reflectDockTabOverflow(root);
    const wheel = (event: WheelEvent) => {
      interrupt();
      if (event.ctrlKey || event.shiftKey || event.deltaX || !event.deltaY) return;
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
      root.removeEventListener("scroll", scrolled);
      root.removeEventListener("pointerdown", interrupt);
      root.removeEventListener("wheel", wheel);
    };
  }, [viewport, tabStructure]);

  useLayoutEffect(() => {
    const root = viewport.current;
    if (!root || !selectedId) return;
    const from = root.scrollLeft;
    const to = activeTabOffset(root);
    if (from === to) return;
    // Match the indicator's actual curve, including an interrupted switch. A separate
    // smooth scroll lets the highlight pass the selected tab and leave the viewport.
    const slide = root
      .querySelector('[data-slot="tabs-indicator"]')
      ?.getAnimations()
      .find(
        (animation) =>
          animation instanceof CSSTransition && animation.transitionProperty === "translate",
      );
    const follow = () => {
      const progress = slide?.effect?.getComputedTiming().progress ?? 1;
      root.scrollLeft = from + (to - from) * progress;
      if (progress < 1) scrollFrame.current = requestAnimationFrame(follow);
    };
    follow();
    return () => cancelAnimationFrame(scrollFrame.current);
  }, [viewport, selectedId]);

  return (
    <div ref={stripRef} hidden={!tabs.length} className="agent-dock-tab-strip">
      {/* Keep focus here while navigation chooses the successor of a closed tab. */}
      <div ref={viewport} tabIndex={-1} className="agent-dock-tabs">
        {children}
      </div>
      {overflowMenu}
    </div>
  );
}
