import { onResize } from "../resize";
import { closestReadingViewport } from "./reading-end";

interface Readers {
  width: number;
  parts: Set<HTMLElement>;
  stop(): void;
}

const lists = new Map<HTMLElement, Readers>();

const tell = (part: HTMLElement, width: number) =>
  part.style.setProperty("--reading-width", `${width}px`);

function follow(viewport: HTMLElement): Readers {
  const readers: Readers = {
    width: viewport.clientWidth,
    parts: new Set(),
    stop: onResize([viewport], () => {
      const width = viewport.clientWidth;
      return () => {
        if (width === readers.width) return;
        readers.width = width;
        for (const part of readers.parts) {
          tell(part, width);
        }
      };
    }),
  };
  lists.set(viewport, readers);
  return readers;
}

/**
 * Keeps telling a wide part of a text how wide the list is that it is read in, as
 * `reading.width`. It is told to that part alone: from the text around it, every step of a
 * pane that moves would have the browser style the whole text anew.
 */
export function trackReadingWidth(part: HTMLElement): (() => void) | undefined {
  const viewport = closestReadingViewport(part);
  if (!viewport) return;
  const readers = lists.get(viewport) ?? follow(viewport);
  readers.parts.add(part);
  tell(part, readers.width);
  return () => {
    readers.parts.delete(part);
    if (readers.parts.size) return;
    readers.stop();
    lists.delete(viewport);
  };
}
