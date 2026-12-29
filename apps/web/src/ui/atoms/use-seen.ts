import { useEffect, useEffectEvent, type RefObject } from "react";
import { isConcealed } from "@flame/ui";

/** Says that `shown` has been seen, once its place is in view in a window that is looked at. */
export function useSeen(
  place: RefObject<HTMLElement | null>,
  shown: string | undefined,
  onSeen: () => void,
): void {
  const seen = useEffectEvent(onSeen);
  useEffect(() => {
    const element = place.current;
    if (shown === undefined || !element) return;
    let inView = false;
    const look = () => {
      if (
        inView &&
        !isConcealed(element) &&
        document.visibilityState === "visible" &&
        document.hasFocus()
      ) {
        seen();
      }
    };
    const observer = new IntersectionObserver((entries) => {
      inView = entries.at(-1)?.isIntersecting ?? false;
      look();
    });
    observer.observe(element);
    window.addEventListener("focus", look);
    document.addEventListener("visibilitychange", look);
    return () => {
      observer.disconnect();
      window.removeEventListener("focus", look);
      document.removeEventListener("visibilitychange", look);
    };
  }, [place, shown]);
}
