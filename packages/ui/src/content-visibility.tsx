import {
  createContext,
  use,
  useCallback,
  useLayoutEffect,
  useRef,
  type ReactNode,
  type RefObject,
} from "react";

export const VisibleContext = createContext(true);

/** Stays the same function while the element behind it changes, so nothing renders for it. */
export type FallbackFocus = () => HTMLElement | null;

export const FallbackFocusContext = createContext<FallbackFocus>(() => null);

export function ContentVisibility({
  visible,
  fallbackFocus,
  children,
}: {
  visible: boolean;
  fallbackFocus?: RefObject<HTMLElement | null>;
  children: ReactNode;
}) {
  const outerVisible = use(VisibleContext);
  const outerFallback = use(FallbackFocusContext);
  const own = useRef(fallbackFocus);
  useLayoutEffect(() => {
    own.current = fallbackFocus;
  }, [fallbackFocus]);
  const fallback = useCallback(
    () => (own.current ? own.current.current : outerFallback()),
    [outerFallback],
  );
  return (
    <VisibleContext value={outerVisible && visible}>
      <FallbackFocusContext value={fallback}>{children}</FallbackFocusContext>
    </VisibleContext>
  );
}

export function useContentVisible(): boolean {
  return use(VisibleContext);
}

/** Where the focus of a dialog goes when its opener is out of sight. */
export function useFallbackFocus(): FallbackFocus {
  return use(FallbackFocusContext);
}
