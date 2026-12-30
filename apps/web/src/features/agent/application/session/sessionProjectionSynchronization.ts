/** Coalesce requests for a watch until its latest view has been committed. */
export function createSessionProjectionSynchronization(
  lifetime: AbortSignal,
  synchronize: (signal: AbortSignal) => Promise<boolean>,
) {
  type Refresh = {
    completion: PromiseWithResolvers<boolean>;
    read: AbortController;
  };
  let active: Refresh | undefined;

  // A new change retires the detail read, but all readers still need its successor.
  const drain = async (refresh: Refresh) => {
    try {
      while (!lifetime.aborted) {
        const signal = AbortSignal.any([lifetime, refresh.read.signal]);
        const shown = await synchronize(signal);
        if (!signal.aborted) {
          refresh.completion.resolve(shown);
          return;
        }
        refresh.read = new AbortController();
      }
      refresh.completion.resolve(false);
    } catch (error) {
      refresh.completion.reject(error);
    } finally {
      active = undefined;
    }
  };

  return function request(): Promise<boolean> {
    if (lifetime.aborted) return Promise.resolve(false);
    if (active) {
      active.read.abort();
      return active.completion.promise;
    }
    const refresh = { completion: Promise.withResolvers<boolean>(), read: new AbortController() };
    active = refresh;
    void drain(refresh);
    return refresh.completion.promise;
  };
}
