import { useCallback, useSyncExternalStore } from "react";
import { tupleKey } from "@/lib/tupleKey";

const storagePrefix = "flame.presentation-preferences.by-runtime-store:";

export type PresentationKind = "file" | "tool" | "assistantBlock" | "effect";

function preferenceKey(namespace: string, kind: PresentationKind, target: string): string {
  return storagePrefix + tupleKey(namespace, kind, target);
}

export function createPresentationPreferences(useStoreNamespace: () => string | null) {
  const listeners = new Set<() => void>();
  let snapshot: ReadonlyMap<string, string> | undefined;

  function getSnapshot(): ReadonlyMap<string, string> {
    if (snapshot) return snapshot;
    const selections = new Map<string, string>();
    for (let index = 0; index < localStorage.length; index++) {
      const key = localStorage.key(index);
      if (!key?.startsWith(storagePrefix)) continue;
      const id = localStorage.getItem(key);
      if (id !== null) selections.set(key, id);
    }
    snapshot = selections;
    return selections;
  }

  function invalidate() {
    snapshot = undefined;
    for (const listener of listeners) {
      listener();
    }
  }

  function storageChanged(event: StorageEvent) {
    if (
      event.storageArea === localStorage &&
      (event.key === null || event.key.startsWith(storagePrefix))
    ) {
      invalidate();
    }
  }

  function subscribe(listener: () => void) {
    if (listeners.size === 0) {
      window.addEventListener("storage", storageChanged);
      snapshot = undefined;
    }
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
      if (listeners.size === 0) {
        window.removeEventListener("storage", storageChanged);
        snapshot = undefined;
      }
    };
  }

  function useChoices(kind: PresentationKind) {
    const namespace = useStoreNamespace();
    const selections = useSyncExternalStore(subscribe, getSnapshot);
    const read = useCallback(
      (target: string) =>
        namespace === null
          ? null
          : (selections.get(preferenceKey(namespace, kind, target)) ?? null),
      [namespace, kind, selections],
    );
    function choose(target: string, id: string | null) {
      if (namespace === null) return;
      const key = preferenceKey(namespace, kind, target);
      if (id === null) {
        localStorage.removeItem(key);
      } else {
        localStorage.setItem(key, id);
      }
      // Storage events notify only the other documents.
      invalidate();
    }
    return { read, choose };
  }

  return { useChoices };
}
