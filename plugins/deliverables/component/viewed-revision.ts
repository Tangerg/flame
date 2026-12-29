import { useCallback, useSyncExternalStore } from "react";
import type { ComponentContext } from "@flame/component-sdk";

const changes = new EventTarget();

function prefix(installation: string) {
  return `flame.deliverables.viewed.${installation}.`;
}

export function viewedRevision(
  installation: string,
  revision: string,
): boolean | undefined {
  try {
    return localStorage.getItem(prefix(installation) + revision) === "1";
  } catch (error) {
    if (!(error instanceof DOMException && error.name === "SecurityError")) {
      throw error;
    }
    return undefined;
  }
}

export function subscribeViewedRevisions(
  installation: string,
  listener: () => void,
) {
  const storageChanged = (event: StorageEvent) => {
    if (event.key === null || event.key.startsWith(prefix(installation))) {
      listener();
    }
  };
  changes.addEventListener(installation, listener);
  window.addEventListener("storage", storageChanged);
  return () => {
    changes.removeEventListener(installation, listener);
    window.removeEventListener("storage", storageChanged);
  };
}

export function useViewedRevision(
  context: ComponentContext,
  revision?: string,
) {
  const installation = context.component.installationId;
  const subscribe = useCallback(
    (listener: () => void) => subscribeViewedRevisions(installation, listener),
    [installation],
  );
  const viewed = useSyncExternalStore(subscribe, () =>
    revision === undefined ? undefined : viewedRevision(installation, revision),
  );
  return {
    viewed,
    setViewed(checked: boolean) {
      if (!revision || context.signal.aborted) return;
      const key = prefix(installation) + revision;
      if (checked) {
        localStorage.setItem(key, "1");
      } else {
        localStorage.removeItem(key);
      }
      changes.dispatchEvent(new Event(installation));
    },
  };
}
