import { createContext, useContext, useLayoutEffect, useRef } from "react";

/** What a panel shows now, and where each scroller was left in each of its views. */
interface Views {
  view: string | undefined;
  places: Map<string, number>;
}

export const ViewsContext = createContext<Views>({
  view: undefined,
  places: new Map(),
});

const keyOf = (name: string, view: string | undefined) =>
  view === undefined ? undefined : `${name} ${view}`;

/** The body of a panel, unlike a table that fills it. */
export const BODY = "";

/**
 * For a part that brings itself into view as the panel turns to it. The body
 * then stays there instead of going to where its reader left that view.
 */
export function useArrival() {
  const { view, places } = useContext(ViewsContext);
  return (body: HTMLElement) => {
    const key = keyOf(BODY, view);
    if (key !== undefined) places.set(key, body.scrollTop);
  };
}

/**
 * Brings a scroller back to where its reader left the panel's view. A view seen
 * for the first time starts at its top.
 */
export function useViewPlace<E extends HTMLElement>(name: string) {
  return usePlaceIn<E>(useContext(ViewsContext), name);
}

export function usePlaceIn<E extends HTMLElement>(
  { view, places }: Views,
  name: string,
) {
  const scroller = useRef<E>(null);
  const shown = useRef<string>(undefined);
  const key = keyOf(name, view);
  useLayoutEffect(() => {
    if (key === shown.current) return;
    shown.current = key;
    if (key !== undefined && scroller.current) {
      scroller.current.scrollTop = places.get(key) ?? 0;
    }
  }, [key, places]);
  return {
    scroller,
    onScroll:
      key === undefined
        ? undefined
        : () => {
            if (shown.current !== undefined && scroller.current) {
              places.set(shown.current, scroller.current.scrollTop);
            }
          },
  };
}
