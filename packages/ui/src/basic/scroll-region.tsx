import * as stylex from "@stylexjs/stylex";
import { clsx as cn } from "clsx";
import {
  createElement,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  type ComponentPropsWithRef,
  type KeyboardEvent,
  type KeyboardEventHandler,
  type Ref,
  type RefObject,
} from "react";
import { useContentVisible } from "../content-visibility";
import { isImeKey } from "../keyboard";
import { scrollReaderWithForeignSelection } from "../reader-selection";
import { onResize } from "../resize";
import { hasScrollRange, useScrollReach } from "../scroll-reach";
import { useSharedRef } from "../shared-ref";
import { space } from "../tokens.stylex";

const styles = stylex.create({
  region: {
    "@layer components": {
      minWidth: 0,
      maxWidth: "100%",
      overflow: "auto",
      overscrollBehavior: "contain auto",
      paddingBlock: space.s1,
    },
  },
});

function isPressedReadingTarget(
  target: Element,
  pressed: Element | null,
): boolean {
  return Boolean(
    pressed &&
    (target.contains(pressed) || pressed.closest("label")?.contains(target)),
  );
}

// Native page zoom reports fractional CSS pixels at a rounded scroll offset.
const SUBPIXEL = 0.5;

interface HorizontalFrame {
  clientWidth: number;
  scrollWidth: number;
  targetWidth: number;
}

export function horizontalPlacement(region: HTMLElement, target: Element) {
  const bounds = target.getBoundingClientRect();
  const frame: HorizontalFrame = {
    clientWidth: region.clientWidth,
    scrollWidth: region.scrollWidth,
    targetWidth: bounds.width,
  };
  if (
    region.clientWidth <= 0 ||
    bounds.width <= 0 ||
    bounds.width > region.clientWidth + SUBPIXEL
  ) {
    return { frame, displacement: null };
  }
  const style = getComputedStyle(target);
  const ring = parseFloat(style.outlineWidth) + parseFloat(style.outlineOffset);
  const port = getComputedStyle(region);
  const before = Math.max(
    ring,
    (parseFloat(port.scrollPaddingLeft) || 0) +
      parseFloat(style.scrollMarginLeft),
  );
  const after = Math.max(
    ring,
    (parseFloat(port.scrollPaddingRight) || 0) +
      parseFloat(style.scrollMarginRight),
  );
  const room = Math.max(0, region.clientWidth - bounds.width);
  const scale = before + after > room ? room / (before + after) : 1;
  const start = region.getBoundingClientRect().left + region.clientLeft;
  const left = start + before * scale;
  const right = start + region.clientWidth - after * scale;
  // Whole pixels keep a truncated scroll offset from re-clipping a fractional edge.
  const displacement =
    bounds.left < left - SUBPIXEL
      ? Math.floor(bounds.left - left)
      : bounds.right > right + SUBPIXEL
        ? Math.ceil(bounds.right - right)
        : 0;
  return { frame, displacement };
}

/** Returns a scroller to where the reader left it once it has the room for that again. */
export function trackHorizontalScroll(viewport: HTMLElement): () => void {
  let width = 0;
  let position: number | undefined;
  let projected = 0;

  const onScroll = () => {
    // Layout can clamp the native position before the viewport is measured.
    if (
      width <= 0 ||
      viewport.clientWidth !== width ||
      viewport.scrollWidth <= width
    ) {
      return;
    }
    const left = viewport.scrollLeft;
    if (left === projected) return;
    position = left;
    projected = left;
  };

  const stop = onResize([viewport], () => {
    const nextWidth = viewport.clientWidth;
    if (nextWidth === width) return;
    width = nextWidth;
    if (width <= 0) return;
    const left = viewport.scrollLeft;
    position ??= left;
    if (left === position) return;
    return () => {
      // Let the browser project the saved position into its actual fractional range.
      viewport.scrollTo({ left: position, behavior: "instant" });
      projected = viewport.scrollLeft;
    };
  });
  viewport.addEventListener("scroll", onScroll, { passive: true });
  return () => {
    stop();
    viewport.removeEventListener("scroll", onScroll);
  };
}

// Some native hosts do not pan a focused scroller with arrows, so the reader owns the transition.
// A handler on the reader's frame names the reader itself as the `region`.
export function scrollWithHorizontalArrow(
  event: KeyboardEvent<HTMLElement>,
  scrollBy?: (delta: number) => void,
  region: HTMLElement = event.currentTarget,
) {
  if (
    event.defaultPrevented ||
    event.target !== region ||
    event.altKey ||
    event.ctrlKey ||
    event.metaKey ||
    event.shiftKey ||
    isImeKey(event.nativeEvent) ||
    (event.key !== "ArrowLeft" && event.key !== "ArrowRight")
  ) {
    return;
  }
  const width = region.clientWidth;
  if (width <= 0 || (!scrollBy && region.scrollWidth <= width)) return;
  // Consume even a rounding-only range so the key cannot move a retained caret.
  event.preventDefault();
  event.stopPropagation();
  const delta = width * 0.1 * (event.key === "ArrowLeft" ? -1 : 1);
  if (scrollBy) {
    scrollBy(delta);
  } else if (hasScrollRange(region.scrollWidth, width)) {
    region.scrollLeft += delta;
  }
}

/** Keeps the focused control of a scroller in view while the widths in it change. */
export function useFocusInView(regionRef: RefObject<HTMLElement | null>) {
  const visible = useContentVisible();
  useLayoutEffect(() => {
    const region = regionRef.current;
    if (!visible || !region) return;
    const document = region.ownerDocument;
    // The focused descendant stays revealed until a deliberate scroll leaves it behind.
    let focused: Element | null = null;
    let following = false;
    let frame: HorizontalFrame | null = null;
    let position = region.scrollLeft;
    let pressed: Element | null = null;
    let stopFocused: (() => void) | undefined;
    const follow = () => {
      if (!focused || !following) return;
      if (focused !== document.activeElement || !region.contains(focused)) {
        track(null);
        return;
      }
      const placement = horizontalPlacement(region, focused);
      const pointerFocus = isPressedReadingTarget(focused, pressed);
      return () => {
        // Moving a pressed control before pointerup can swallow its activation.
        if (placement.displacement && !pointerFocus) {
          region.scrollTo({
            left: region.scrollLeft + placement.displacement,
            behavior: "instant",
          });
        }
        frame = placement.frame;
        position = region.scrollLeft;
      };
    };
    const track = (target: Element | null) => {
      stopFocused?.();
      focused = target;
      following = target !== null;
      frame = null;
      // The target's first measuring reveals it after native and Panel focus scrolling.
      stopFocused = target ? onResize([target], follow) : undefined;
    };
    const stop = onResize([region], follow);
    const initial = document.activeElement;
    if (initial && initial !== region && region.contains(initial)) {
      track(initial);
      // Revealed content keeps its reading position; only visible focus resumes following.
      following = horizontalPlacement(region, initial).displacement === 0;
    }
    const onFocusIn = (event: FocusEvent) => {
      // Window reactivation refocuses the same control without a new entry.
      if (event.target === focused) return;
      track(
        event.target instanceof Element && event.target !== region
          ? event.target
          : null,
      );
    };
    const onFocusOut = (event: FocusEvent) => {
      if (event.target === document.activeElement) return;
      const next = event.relatedTarget;
      if (!(next instanceof Node && region.contains(next))) pressed = null;
      track(null);
    };
    const onPointerDown = (event: PointerEvent) => {
      pressed = event.target instanceof Element ? event.target : null;
    };
    const release = () => {
      pressed = null;
    };
    const onWheel = (event: WheelEvent) => {
      if (event.deltaX !== 0 || (event.shiftKey && event.deltaY !== 0)) {
        following = false;
      }
    };
    const onScroll = () => {
      const moved = region.scrollLeft !== position;
      position = region.scrollLeft;
      if (!moved || !focused || !following || !frame) return;
      const placement = horizontalPlacement(region, focused);
      // Reflow can notify before it is measured.
      if (
        placement.frame.clientWidth !== frame.clientWidth ||
        placement.frame.scrollWidth !== frame.scrollWidth ||
        placement.frame.targetWidth !== frame.targetWidth
      ) {
        follow()?.();
      } else if (placement.displacement !== 0) {
        following = false;
      }
    };
    region.addEventListener("focusin", onFocusIn);
    region.addEventListener("focusout", onFocusOut);
    region.addEventListener("pointerdown", onPointerDown, true);
    region.addEventListener("wheel", onWheel, { passive: true });
    region.addEventListener("scroll", onScroll, { passive: true });
    document.addEventListener("pointerup", release, true);
    document.addEventListener("pointercancel", release, true);
    return () => {
      stop();
      stopFocused?.();
      region.removeEventListener("focusin", onFocusIn);
      region.removeEventListener("focusout", onFocusOut);
      region.removeEventListener("pointerdown", onPointerDown, true);
      region.removeEventListener("wheel", onWheel);
      region.removeEventListener("scroll", onScroll);
      document.removeEventListener("pointerup", release, true);
      document.removeEventListener("pointercancel", release, true);
    };
  }, [visible, regionRef]);
}

/** The region that an element scrolls in, while a reader can enter it. */
export function closestScrollRegion(element: Element): HTMLElement | null {
  return element.closest<HTMLElement>('[role="region"]');
}

/**
 * A box that scrolls by itself, and is named as a region for as long as the Tab
 * key reaches it. `className` and `style` say how it is drawn.
 */
export function ScrollRegion({
  as: Tag = "div",
  label,
  focusMode = "always",
  children,
  className,
  onKeyDown,
  ref,
  ...props
}: (
  | (ComponentPropsWithRef<"div"> & { as?: "div" })
  | (ComponentPropsWithRef<"span"> & { as: "span" })
) & {
  label: string;
  focusMode?: "overflow" | "always";
}) {
  const callerKeyDown: KeyboardEventHandler<HTMLElement> | undefined =
    onKeyDown;
  const regionRef = useRef<HTMLElement>(null);
  useImperativeHandle(
    ref as Ref<HTMLElement> | undefined,
    () => regionRef.current!,
    [Tag],
  );
  const reach = useScrollReach();
  const scrollRef = useSharedRef(
    regionRef,
    focusMode === "overflow" ? reach.ref : undefined,
  );
  const reading = focusMode === "always" || reach.tabIndex === 0;
  useFocusInView(regionRef);
  return createElement(
    Tag,
    {
      ...props,
      ref: scrollRef,
      role: reading ? "region" : undefined,
      "aria-label": reading ? label : undefined,
      tabIndex: reading ? (props.tabIndex ?? 0) : undefined,
      className: cn(stylex.props(styles.region).className, className),
      onKeyDown: (event: KeyboardEvent<HTMLElement>) => {
        callerKeyDown?.(event);
        if (!reading) return;
        scrollWithHorizontalArrow(event);
        scrollReaderWithForeignSelection(event, "both", "nearest");
      },
    },
    children,
  );
}
