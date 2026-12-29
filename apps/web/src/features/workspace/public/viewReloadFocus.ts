import { isConcealed } from "@flame/ui";

export const workspaceViewAttribute = "data-workspace-view-id";
const storageKey = "flame.workspace.reloadFocus";

interface ReloadFocus {
  readonly href: string;
  readonly viewId: string;
  readonly runtimeStore: string;
}

function readReloadFocus(window: Window): ReloadFocus | undefined {
  try {
    const stored = window.sessionStorage.getItem(storageKey);
    if (stored === null) return;
    window.sessionStorage.removeItem(storageKey);
    const request = JSON.parse(stored) as Partial<ReloadFocus> | null;
    if (
      request?.href === window.location.href &&
      typeof request.viewId === "string" &&
      typeof request.runtimeStore === "string"
    ) {
      return { href: request.href, viewId: request.viewId, runtimeStore: request.runtimeStore };
    }
  } catch {
    // Window storage can be unavailable. The material still loads from its URL.
  }
}

let reloadFocus = typeof window === "undefined" ? undefined : readReloadFocus(window);
const initialInput = reloadFocus && new AbortController();
function finishReloadFocus() {
  reloadFocus = undefined;
  initialInput?.abort();
}
if (initialInput) {
  const options = { capture: true, signal: initialInput.signal };
  window.addEventListener("pointerdown", finishReloadFocus, options);
  window.addEventListener("keydown", finishReloadFocus, options);
}

export function rememberWorkspaceViewReload(origin: HTMLElement, runtimeStore: string | undefined) {
  const window = origin.ownerDocument.defaultView;
  const viewId = origin
    .closest(`[${workspaceViewAttribute}]`)
    ?.getAttribute(workspaceViewAttribute);
  if (!window || !viewId || !runtimeStore) return;
  const request: ReloadFocus = { href: window.location.href, viewId, runtimeStore };
  const value = JSON.stringify(request);
  let storage: Storage;
  try {
    storage = window.sessionStorage;
    storage.setItem(storageKey, value);
  } catch {
    return;
  }
  return () => {
    if (storage.getItem(storageKey) === value) storage.removeItem(storageKey);
  };
}

export function restoreWorkspaceViewFocus(
  panel: HTMLElement,
  viewId: string,
  runtimeStore: string,
) {
  if (!reloadFocus) return;
  if (
    panel.ownerDocument.defaultView?.location.href !== reloadFocus.href ||
    runtimeStore !== reloadFocus.runtimeStore
  ) {
    finishReloadFocus();
    return;
  }
  if (viewId !== reloadFocus.viewId || isConcealed(panel)) return;
  finishReloadFocus();
  panel.focus({ preventScroll: true });
}

export function workspaceViewOwnsInitialFocus(): boolean {
  return (
    reloadFocus?.href === window.location.href ||
    document.activeElement?.closest(`[${workspaceViewAttribute}]`) != null
  );
}
