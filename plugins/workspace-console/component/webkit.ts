import { useCallback, useEffect, useRef } from "react";
import {
  type BrowserPreview,
  type BrowserPreviewState,
  type Translate,
  type WorkbenchContext,
  failureText,
  useContextState,
} from "@flame/component-sdk";

export function useWebKit(
  context: WorkbenchContext,
  t: Translate,
  received: (page: BrowserPreviewState) => void,
) {
  const active = useRef<AbortController | null>(null);
  const listener = useRef(received);
  const [preview, setPreview] = useContextState<BrowserPreview>(context);
  const [page, setPage] = useContextState<BrowserPreviewState>(context);
  const [error, setError] = useContextState<string>(context);
  const [opening, setOpening] = useContextState<boolean>(context);
  const create = context.workspaceFiles?.openBrowserPreview;
  useEffect(() => {
    listener.current = received;
  }, [received]);
  useEffect(
    () => () => {
      active.current?.abort();
      active.current = null;
    },
    [context.signal],
  );

  function close() {
    active.current?.abort();
    active.current = null;
    setPreview(undefined);
    setPage(undefined);
    setOpening(false);
    setError(undefined);
  }
  async function open(element: HTMLElement) {
    if (!create || active.current) return;
    const attempt = new AbortController();
    active.current = attempt;
    setOpening(true);
    setError(undefined);
    let browser: BrowserPreview;
    try {
      browser = await create(element, attempt.signal, (state) => {
        if (attempt.signal.aborted) return;
        if ("closed" in state) {
          close();
          setError(state.error);
          return;
        }
        setPage(state);
        if (state.error !== undefined) {
          setError(state.error ? t("pageFailed") : undefined);
        }
        listener.current(state);
      });
    } catch (err) {
      if (attempt.signal.aborted) return;
      close();
      setError(failureText(err, t, t("unavailable")));
      return;
    }
    if (attempt.signal.aborted) return;
    setPreview(browser);
    setOpening(false);
  }

  const run = useCallback(
    (perform: () => Promise<void>, onFailure?: () => void) => {
      const lifetime = active.current;
      if (!lifetime) return;
      setError(undefined);
      void perform().catch((err) => {
        if (lifetime.signal.aborted) return;
        onFailure?.();
        setError(failureText(err, t, t("unavailable")));
      });
    },
    [setError, t],
  );
  return {
    available: !!create,
    preview,
    page,
    error,
    opening: opening === true,
    open,
    close,
    clearError: () => setError(undefined),
    run,
  };
}
