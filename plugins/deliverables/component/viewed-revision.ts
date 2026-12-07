import { useCallback, useSyncExternalStore } from "react";
import type { ComponentContext } from "@flame/component-sdk";

const changes = new EventTarget();

export function useViewedRevision(context: ComponentContext, revision?: string) {
  const key = revision && `flame.deliverables.viewed.${context.component.installationId}.${revision}`;
  const subscribe = useCallback((listener: () => void) => {
    if (!key) return () => {};
    const storageChanged = (event: StorageEvent) => {
      if (event.key === key || event.key === null) listener();
    };
    changes.addEventListener(key, listener);
    window.addEventListener("storage", storageChanged);
    return () => {
      changes.removeEventListener(key, listener);
      window.removeEventListener("storage", storageChanged);
    };
  }, [key]);
  const viewed = useSyncExternalStore(subscribe, () => {
    if (!key) return undefined;
    try {
      return localStorage.getItem(key) === "1";
    } catch (error) {
      if (!(error instanceof DOMException && error.name === "SecurityError")) throw error;
      return undefined;
    }
  });
  return {
    viewed,
    setViewed(checked: boolean) {
      if (!key || context.signal.aborted) return;
      if (checked) localStorage.setItem(key, "1");
      else localStorage.removeItem(key);
      changes.dispatchEvent(new Event(key));
    },
  };
}
