import {
  createContext,
  useCallback,
  useContext,
  useLayoutEffect,
  useRef,
  type RefObject,
} from "react";
import { handoffFocus } from "./focus";

/** Where the focus goes on when a notice takes its action away with it. */
export const NoticeFocus = createContext<{
  previous?: RefObject<HTMLElement | null>;
  body: RefObject<HTMLElement | null>;
} | null>(null);

export type NoticeReturn =
  RefObject<HTMLElement | null> | (() => HTMLElement | null);

export function useNoticeActionFocus(finalFocus?: NoticeReturn) {
  const hadFocus = useRef(false);
  const panel = useContext(NoticeFocus);
  const destination = useRef(finalFocus);
  useLayoutEffect(() => {
    destination.current = finalFocus;
  }, [finalFocus]);
  return useCallback(
    (action: HTMLElement | null) => {
      if (!action) return;
      if (hadFocus.current) action.focus({ preventScroll: true });
      return () => {
        hadFocus.current = action.contains(action.ownerDocument.activeElement);
        if (!hadFocus.current) return;
        const target = destination.current;
        if (
          handoffFocus(
            action,
            typeof target === "function" ? target() : target?.current,
          )
        ) {
          return;
        }
        if (handoffFocus(action, panel?.previous?.current)) return;
        if (handoffFocus(action, panel?.body.current)) return;
        handoffFocus(
          action,
          action.parentElement?.closest<HTMLElement>("[tabindex]"),
        );
      };
    },
    [panel],
  );
}
