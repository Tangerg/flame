/** Reads the layout. What it returns changes it, once every other part has read as well. */
export type Measure = () => (() => void) | void;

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

function measureAll(entries: readonly ResizeObserverEntry[]) {
  const due = new Set(
    entries.flatMap(({ target }) => [...(measures.get(target) ?? [])]),
  );
  const writes = [...due].map((measure) => attempt(measure));
  for (const write of writes) if (write) attempt(write);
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
