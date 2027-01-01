import { useLayoutEffect, useState, type RefObject } from "react";

function textBoxClipsContent(node: HTMLElement): boolean {
  const { clientHeight, clientWidth, scrollHeight, scrollWidth } = node;
  return (
    (clientHeight > 0 && scrollHeight > clientHeight) ||
    (clientWidth > 0 && scrollWidth > clientWidth)
  );
}

/** Whether a text in an element ends in an ellipsis, for a tooltip to tell. */
export function clipsText(element: Element): boolean {
  return [...element.querySelectorAll("*")].some(
    (part) =>
      part.scrollWidth > part.clientWidth &&
      getComputedStyle(part).textOverflow === "ellipsis",
  );
}

type TextAppearanceObservation = {
  listeners: Set<() => void>;
  dispose(): void;
};
const textAppearanceObservations = new WeakMap<
  Document,
  TextAppearanceObservation
>();

/** Notify a text layout when display settings or loaded fonts change. */
export function observeTextAppearance(
  document: Document,
  measure: () => void,
): () => void {
  let observation = textAppearanceObservations.get(document);
  if (!observation) {
    const listeners = new Set<() => void>();
    const notify = () => listeners.forEach((listener) => listener());
    const appearance = new MutationObserver(notify);
    appearance.observe(document.documentElement, {
      attributeFilter: ["style"],
    });
    document.fonts?.addEventListener("loadingdone", notify);
    observation = {
      listeners,
      dispose() {
        appearance.disconnect();
        document.fonts?.removeEventListener("loadingdone", notify);
        textAppearanceObservations.delete(document);
      },
    };
    textAppearanceObservations.set(document, observation);
  }
  const owner = observation;
  owner.listeners.add(measure);
  return () => {
    owner.listeners.delete(measure);
    if (owner.listeners.size === 0) owner.dispose();
  };
}

/** Whether `text` is clipped by its box; a truncated label reveals itself through a Tooltip. */
export function useClampedText(
  ref: RefObject<HTMLElement | null>,
  text: string | undefined,
  tag?: string,
  measureClipping = textBoxClipsContent,
): boolean {
  const [clamped, setClamped] = useState(false);
  useLayoutEffect(() => {
    const node = ref.current;
    if (!node || text === undefined) return;
    const measure = () => setClamped(measureClipping(node));
    const resize = new ResizeObserver(measure);
    resize.observe(node);
    // A font switch can change text overflow without resizing the box.
    const stopAppearance = observeTextAppearance(node.ownerDocument, measure);
    measure();
    return () => {
      resize.disconnect();
      stopAppearance();
    };
  }, [ref, text, tag, measureClipping]);
  return text !== undefined && clamped;
}
