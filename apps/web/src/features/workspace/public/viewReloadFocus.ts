import { isConcealed } from "@flame/ui";

const VIEW = "data-workspace-view-id";
const storageKey = "flame.workspace.reloadFocus";

/** Marks the page of a view, which has the focus back when its window is loaded again. */
export function workspaceViewMarker(viewId: string) {
  return { [VIEW]: viewId };
}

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

let reloadFocus: ReloadFocus | undefined;
let initialInput: AbortController | undefined;

function finishReloadFocus() {
  reloadFocus = undefined;
  initialInput?.abort();
}

/** Called as the window starts. What the reader does before the view is back ends the wait for it. */
export function awaitReloadFocus(window: Window): void {
  reloadFocus = readReloadFocus(window);
  if (!reloadFocus) return;
  initialInput = new AbortController();
  const options = { capture: true, signal: initialInput.signal };
  window.addEventListener("pointerdown", finishReloadFocus, options);
  window.addEventListener("keydown", finishReloadFocus, options);
}

export function rememberWorkspaceViewReload(origin: HTMLElement, runtimeStore: string | undefined) {
  const window = origin.ownerDocument.defaultView;
  const viewId = origin.closest(`[${VIEW}]`)?.getAttribute(VIEW);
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

/** Only in a window nobody has used yet. A conversation opened later replaces these views. */
export function workspaceViewOwnsInitialFocus(): boolean {
  return (
    !navigator.userActivation.hasBeenActive &&
    (reloadFocus?.href === window.location.href ||
      document.activeElement?.closest(`[${VIEW}]`) != null)
  );
}
