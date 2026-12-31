import {
  createContext,
  useCallback,
  useContext,
  useLayoutEffect,
  useRef,
  type RefObject,
} from "react";
import { handoffFocus } from "./focus";

interface NoticePlace {
  previous?: RefObject<HTMLElement | null>;
  body: RefObject<HTMLElement | null>;
}

/** Where the focus goes on when a notice takes its action away with it. */
export const NoticeFocus = createContext<NoticePlace | null>(null);

export type NoticeReturn =
  RefObject<HTMLElement | null> | (() => HTMLElement | null);

/** Hands the focus of an action that goes away to the first place that takes it. */
function handOn(
  action: HTMLElement,
  target: NoticeReturn | undefined,
  panel: NoticePlace | null,
) {
  const places = [
    typeof target === "function" ? target() : target?.current,
    panel?.previous?.current,
    panel?.body.current,
    action.parentElement?.closest<HTMLElement>("[tabindex]"),
  ];
  places.some((place) => handoffFocus(action, place));
}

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
        if (hadFocus.current) handOn(action, destination.current, panel);
      };
    },
    [panel],
  );
}
