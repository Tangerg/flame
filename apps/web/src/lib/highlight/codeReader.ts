import * as stylex from "@stylexjs/stylex";
import { useEffectEvent, useLayoutEffect, type RefObject } from "react";
import { radius, room } from "@flame/ui/tokens.stylex";

export const readerStyles = stylex.create({
  frame: {
    position: "relative",
    display: "flex",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
    // What stays above the lines would cover the reader's own outline.
    ":has(> :focus-visible)": {
      "::after": {
        content: '""',
        position: "absolute",
        inset: 0,
        zIndex: 2,
        borderRadius: radius.xs,
        borderEndStartRadius: `max(${radius.xs}, ${room.groundCorner})`,
        borderEndEndRadius: `max(${radius.xs}, ${room.groundCorner})`,
        outline: "var(--focus-ring)",
        outlineOffset: "var(--focus-inset-offset)",
        pointerEvents: "none",
      },
    },
  },
  reader: {
    "--diffs-search-panel-inset-top": "8px",
    "--diffs-search-panel-inset-right": "16px",
    flex: 1,
    minWidth: 0,
    overflowX: "clip",
    overflowY: "auto",
    overscrollBehavior: "contain",
    outline: "none",
    // Clipped by the plane alone, its corners flash black in Chromium.
    borderEndStartRadius: room.groundCorner,
    borderEndEndRadius: room.groundCorner,
  },
});

/** Focus that comes to the page by itself needs no outline around all of it. */
export function focusReader(reader: HTMLElement | null): void {
  reader?.focus({ preventScroll: true, focusVisible: false });
}

/** The view creates its own scroller, which becomes the region that takes the keyboard. */
export function useReaderRegion(readerRef: RefObject<HTMLElement | null>, label: string): void {
  useLayoutEffect(() => {
    const node = readerRef.current;
    if (!node) return;
    node.tabIndex = 0;
    node.setAttribute("role", "region");
    node.setAttribute("aria-label", label);
  }, [readerRef, label]);
}

/** Lets a page take the keys as it appears. */
export function useReaderArrival(
  readerRef: RefObject<HTMLElement | null>,
  takesFocus: ((page: HTMLElement) => boolean) | undefined,
): void {
  const arrive = useEffectEvent((page: HTMLElement) => {
    if (takesFocus?.(page)) focusReader(page);
  });
  useLayoutEffect(() => {
    if (readerRef.current) arrive(readerRef.current);
  }, [readerRef]);
}
