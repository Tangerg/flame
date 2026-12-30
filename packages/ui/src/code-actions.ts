import { createContext, use, useSyncExternalStore } from "react";

export interface CodeActionLabels {
  copy: string;
  copied: string;
  wrap: string;
  unwrap: string;
}

let wrapCode = false;
const wrapListeners = new Set<() => void>();

function subscribeWrap(listener: () => void): () => void {
  wrapListeners.add(listener);
  return () => wrapListeners.delete(listener);
}

const readWrap = () => wrapCode;

/** Set around code that must not be read in part, such as a command to allow. */
export const WholeCodeContext = createContext(false);

export function useCodeWrap(): boolean {
  const isWhole = use(WholeCodeContext);
  const isWrapped = useSyncExternalStore(subscribeWrap, readWrap, readWrap);
  return isWhole || isWrapped;
}

export function setCodeWrap(next: boolean): void {
  if (wrapCode === next) return;
  wrapCode = next;
  for (const listener of wrapListeners) {
    listener();
  }
}
