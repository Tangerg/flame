import { useLayoutEffect, useState } from "react";

/**
 * The place in this view that was asked for last, by a link or by the view
 * itself, and the way to go to another one. A link's place is known before the
 * first paint, so the view never shows another one on the way there.
 */
export function useViewTarget({
  views,
}: {
  readonly views?: {
    subscribeTarget(listener: (target: string) => void): () => void;
    replaceTarget?(target: string): void;
  };
}): readonly [target: string | undefined, goTo: (target: string) => void] {
  const [target, setTarget] = useState<string>();
  useLayoutEffect(() => views?.subscribeTarget(setTarget), [views]);
  return [
    target,
    (next) => {
      setTarget(next);
      views?.replaceTarget?.(next);
    },
  ];
}
