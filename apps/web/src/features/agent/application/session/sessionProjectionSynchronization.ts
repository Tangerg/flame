import { ASYNC_OWNERSHIP_RETIRED as ABORTED, settleBeforeAbort } from "@/lib/asyncOwnership";
interface SessionProjectionSynchronization {
  request(): Promise<boolean>;
  retire(): void;
  dispose(): void;
}

interface SessionProjectionSynchronizationOptions {
  synchronize: (signal: AbortSignal) => Promise<boolean>;
}

export function createSessionProjectionSynchronization({
  synchronize,
}: SessionProjectionSynchronizationOptions): SessionProjectionSynchronization {
  type Refresh = ReturnType<typeof Promise.withResolvers<boolean>>;
  let disposed = false;
  let generationAbort: AbortController | null = null;
  let pending: Refresh | null = null;
  let active: Refresh | null = null;

  const drain = (): void => {
    if (disposed || active || !pending) return;
    const refresh = pending;
    pending = null;
    active = refresh;
    generationAbort?.abort();
    const controller = new AbortController();
    generationAbort = controller;
    void settleBeforeAbort(synchronize(controller.signal), controller.signal)
      .then((committed) => (committed === ABORTED ? false : committed))
      .catch(() => false)
      .then(refresh.resolve)
      .finally(() => {
        active = null;
        drain();
      });
  };

  const enqueue = (): Promise<boolean> => {
    if (disposed) return Promise.resolve(false);
    pending ??= Promise.withResolvers<boolean>();
    const promise = pending.promise;
    drain();
    return promise;
  };

  const retire = (): void => {
    generationAbort?.abort();
    pending?.resolve(false);
    pending = null;
    active?.resolve(false);
  };

  return {
    request: enqueue,
    retire,
    dispose() {
      disposed = true;
      retire();
      generationAbort = null;
    },
  };
}
