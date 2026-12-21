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
  type Refresh = {
    completion: PromiseWithResolvers<boolean>;
    read: AbortController;
  };
  let disposed = false;
  let active: Refresh | undefined;

  // All waiters need the latest committed view. A superseded detail read
  // cannot settle the synchronization or re-enable actions on an older view.
  const drain = async (refresh: Refresh) => {
    try {
      while (active === refresh) {
        const signal = refresh.read.signal;
        const value = await settleBeforeAbort(synchronize(signal), signal);
        if (active !== refresh) return;
        if (signal.aborted) {
          refresh.read = new AbortController();
          continue;
        }
        active = undefined;
        refresh.completion.resolve(value !== ABORTED && value);
      }
    } catch (error) {
      if (active === refresh) {
        active = undefined;
        refresh.completion.reject(error);
      }
    }
  };

  const retire = () => {
    const previous = active;
    active = undefined;
    previous?.read.abort();
    previous?.completion.resolve(false);
  };

  return {
    request() {
      if (disposed) return Promise.resolve(false);
      if (active) {
        const refresh = active;
        refresh.read.abort();
        return refresh.completion.promise;
      }
      const refresh = { completion: Promise.withResolvers<boolean>(), read: new AbortController() };
      active = refresh;
      void drain(refresh);
      return refresh.completion.promise;
    },
    retire,
    dispose() {
      disposed = true;
      retire();
    },
  };
}
