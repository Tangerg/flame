import * as stylex from "@stylexjs/stylex";
import { useEffectEvent, useLayoutEffect, type RefObject } from "react";
import { radius } from "@flame/ui/tokens.stylex";

const ISLAND_CORNER = {
  default: null,
  ":is([data-layout='islands'] *)": "var(--app-island-radius)",
};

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
        borderEndStartRadius: ISLAND_CORNER,
        borderEndEndRadius: ISLAND_CORNER,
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
    // Clipped by the island alone, its corners flash black in Chromium.
    borderEndStartRadius: ISLAND_CORNER,
    borderEndEndRadius: ISLAND_CORNER,
  },
});

/** Focus that comes to the page by itself needs no outline around all of it. */
export function focusReader(reader: HTMLElement | null): void {
  reader?.focus({ preventScroll: true, focusVisible: false });
}

/** The view creates its own scroller, which becomes the region that takes the keyboard. */
export function useReaderRegion(reader: RefObject<HTMLElement | null>, label: string): void {
  useLayoutEffect(() => {
    const node = reader.current;
    if (!node) return;
    node.tabIndex = 0;
    node.setAttribute("role", "region");
    node.setAttribute("aria-label", label);
  }, [reader, label]);
}

/** Lets a page take the keys as it appears. */
export function useReaderArrival(
  reader: RefObject<HTMLElement | null>,
  takesFocus: ((page: HTMLElement) => boolean) | undefined,
): void {
  const arrive = useEffectEvent((page: HTMLElement) => {
    if (takesFocus?.(page)) focusReader(page);
  });
  useLayoutEffect(() => {
    if (reader.current) arrive(reader.current);
  }, [reader]);
}
