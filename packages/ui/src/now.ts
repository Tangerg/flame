import { useSyncExternalStore } from "react";

const MINUTE = 60_000;
const listeners = new Set<() => void>();
let timer: ReturnType<typeof setTimeout>;

function awaitNextMinute() {
  timer = setTimeout(
    () => {
      awaitNextMinute();
      for (const listener of listeners) {
        listener();
      }
    },
    MINUTE - (Date.now() % MINUTE),
  );
}

function subscribe(listener: () => void) {
  if (!listeners.size) awaitNextMinute();
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
    if (!listeners.size) clearTimeout(timer);
  };
}

const beginnings = {
  minute: () => Math.floor(Date.now() / MINUTE) * MINUTE,
  day: () => new Date().setHours(0, 0, 0, 0),
};

/** When the running minute or day began, for what is said relative to now. */
export function useNow(unit: keyof typeof beginnings): number {
  const read = beginnings[unit];
  return useSyncExternalStore(subscribe, read, read);
}
