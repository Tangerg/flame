import { flushSync } from "react-dom";

/** Reads the layout. What it returns changes it, once every other part has read as well. */
export type Measure = () => Write | void;
/** Changes the layout. What it returns reads the result, once every other part has written. */
export type Write = () => Measure | void;

const measures = new Map<Element, Set<Measure>>();
let observer: ResizeObserver | undefined;

// One part that fails must not keep the others from being measured.
function attempt<Result>(work: () => Result): Result | undefined {
  try {
    return work();
  } catch (error) {
    reportError(error);
  }
}

function followUps<Next>(steps: readonly (() => Next | void)[]): Next[] {
  return steps.map((step) => attempt(step)).filter((next) => !!next) as Next[];
}

function measureAll(entries: readonly ResizeObserverEntry[]) {
  let due: Measure[] = [
    ...new Set(
      entries.flatMap(({ target }) => [...(measures.get(target) ?? [])]),
    ),
  ];
  while (due.length) {
    const writes = followUps<Write>(due);
    due = [];
    // Else what React has to change would show a frame later than what is written here.
    if (writes.length) {
      flushSync(() => {
        due = followUps<Measure>(writes);
      });
    }
  }
}

/**
 * Calls `measure` before the next paint, and again whenever one of the elements has another
 * size. Everything measured in a frame shares one layout: a read that follows a write has the
 * browser lay out the page once more, which takes WebKit milliseconds in a long conversation.
 */
export function onResize(
  elements: readonly Element[],
  measure: Measure,
): () => void {
  const sizes = (observer ??= new ResizeObserver(measureAll));
  for (const element of elements) {
    const own = measures.get(element) ?? new Set();
    measures.set(element, own.add(measure));
    // One that is observed already would not be told of again.
    sizes.unobserve(element);
    sizes.observe(element);
  }
  return () => {
    for (const element of elements) {
      const own = measures.get(element);
      own?.delete(measure);
      if (own?.size) continue;
      measures.delete(element);
      sizes.unobserve(element);
    }
  };
}

/**
 * Calls `measure` once, before the first paint in which the element has a size.
 */
export function onFirstSize(element: Element, measure: Measure): () => void {
  const stop = onResize([element], () => {
    stop();
    return measure();
  });
  return stop;
}
