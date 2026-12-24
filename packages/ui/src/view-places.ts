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

/**
 * Brings a scroller back to where its reader left the panel's view. A view seen
 * for the first time starts at its top.
 */
export function useViewPlace<E extends HTMLElement>(
  name: string,
  { view, places }: Views = useContext(ViewsContext),
) {
  const scroller = useRef<E>(null);
  const shown = useRef<string>(undefined);
  const key = view === undefined ? undefined : `${name} ${view}`;
  useLayoutEffect(() => {
    if (key === shown.current) return;
    shown.current = key;
    if (key !== undefined && scroller.current)
      scroller.current.scrollTop = places.get(key) ?? 0;
  }, [key, places]);
  return {
    scroller,
    onScroll:
      key === undefined
        ? undefined
        : () => {
            if (shown.current !== undefined && scroller.current)
              places.set(shown.current, scroller.current.scrollTop);
          },
  };
}
