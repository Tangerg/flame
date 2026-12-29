import { useSyncExternalStore } from "react";
import type { SessionReview } from "@flame/component-sdk";

interface ReviewLink {
  readonly id: string;
  readonly sessionId: string;
  readonly title: string;
  open(origin: HTMLElement): void;
}

const sources = new Map<symbol, readonly ReviewLink[]>();
const observers = new Set<() => void>();
let links: readonly ReviewLink[] = [];

function publish() {
  links = Array.from(sources.values()).flat();
  for (const observer of observers) {
    observer();
  }
}

function subscribe(observer: () => void) {
  observers.add(observer);
  return () => {
    observers.delete(observer);
  };
}

export function useSessionReviews() {
  return useSyncExternalStore(subscribe, () => links);
}

export function registerSessionReviews(
  installationId: string,
  signal: AbortSignal,
  reviews: readonly SessionReview[],
  open: (review: SessionReview, origin: HTMLElement) => void,
) {
  signal.throwIfAborted();
  if (reviews.length === 0) return () => {};
  const source = Symbol();
  sources.set(
    source,
    reviews.map((review) => {
      const target = Object.freeze({ ...review });
      return {
        id: JSON.stringify([installationId, target.id]),
        sessionId: target.sessionId,
        title: target.title,
        open(origin) {
          if (!signal.aborted && sources.has(source)) open(target, origin);
        },
      };
    }),
  );
  const retire = () => {
    signal.removeEventListener("abort", retire);
    if (sources.delete(source)) publish();
  };
  signal.addEventListener("abort", retire, { once: true });
  publish();
  return retire;
}
