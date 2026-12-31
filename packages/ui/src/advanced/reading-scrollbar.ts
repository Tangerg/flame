import { useLayoutEffect, useState } from "react";
import { onResize } from "../resize";
import { readingViewport, type ReadingListHandle } from "./reading-end";

/**
 * The room that the scrollbars of a list take from its rows. What stands below the list leaves
 * as much, and is then in line with the rows at every width.
 */
export function useScrollbarRoom(
  list: ReadingListHandle | null | undefined,
): number {
  const [room, setRoom] = useState(0);
  useLayoutEffect(() => {
    const viewport = readingViewport(list);
    if (!viewport) return;
    const measure = () => setRoom(viewport.offsetWidth - viewport.clientWidth);
    measure();
    return onResize([viewport], measure);
  }, [list]);
  return room;
}
