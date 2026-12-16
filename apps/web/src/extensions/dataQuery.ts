import { useInfiniteQuery } from "@tanstack/react-query";
import { useMemo, useSyncExternalStore } from "react";
import { type Query, type QueryCache, type UseQueryResult } from "@tanstack/react-query";
import { queryOptions, useQuery, useQueryClient } from "@tanstack/react-query";
import { queryClient } from "@/lib/queryClient";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { contributionsTo, subscribeContributions } from "@/extensions/kernel";
import { contributionsByKey, lookupExtensionByKey } from "@/extensions/selectors/extensions";

const STATIC_QUERY_OPTIONS = {
  staleTime: 5 * 60_000,
  refetchOnWindowFocus: false as const,
};

async function loadData<T, P>(key: string, params: P | undefined, signal: AbortSignal): Promise<T> {
  const provider = lookupExtensionByKey(DATA_PROVIDER, key);
  if (!provider) throw new Error(`No data provider registered for key "${key}"`);
  return (await provider.fetcher(params, signal)) as T;
}

function trackProviders(): void {
  let current = contributionsByKey(contributionsTo(DATA_PROVIDER));
  const unsubscribe = subscribeContributions(() => {
    const previous = current;
    current = contributionsByKey(contributionsTo(DATA_PROVIDER));
    if (previous === current) return;

    // Rows expire on notification. Only their publication identities remain comparable.
    const changed = (query: Query) => {
      const key = query.queryKey[0];
      return typeof key === "string" && previous.get(key)?.entry !== current.get(key)?.entry;
    };
    // Reset cancels in-flight reads and clears data held by continuous placeholders.
    void queryClient.resetQueries({ predicate: changed });
    queryClient.removeQueries({
      predicate: (query) => {
        const key = query.queryKey[0];
        return (
          typeof key === "string" &&
          previous.has(key) &&
          !current.has(key) &&
          query.getObserversCount() === 0
        );
      },
    });
  });

  if (import.meta.hot)
    import.meta.hot.dispose(() => {
      unsubscribe();
      void queryClient.cancelQueries({
        predicate: (query) => {
          const key = query.queryKey[0];
          return typeof key === "string" && current.has(key);
        },
      });
    });
}

trackProviders();

export function createDataQuery<T>(key: string): () => UseQueryResult<T> {
  return () =>
    useQuery({
      queryKey: [key],
      queryFn: ({ signal }) => loadData<T, void>(key, undefined, signal),
      ...STATIC_QUERY_OPTIONS,
    });
}

interface ParameterizedQueryOptions<P> {
  staleTime?: number;
  // Keep the prior value across a key change the predicate deems continuous (a
  // widened window of the same file), so the view holds its content and scroll
  // instead of flashing a loading state.
  keepWhenContinuous?: (previous: P, next: P) => boolean;
}

function parameterizedQuery<P, T>(key: string, params: P | undefined) {
  return queryOptions({
    queryKey: [key, params],
    queryFn: ({ signal }) => loadData<T, P>(key, params, signal),
    enabled: params !== undefined,
    ...STATIC_QUERY_OPTIONS,
  });
}

export function fetchParameterizedData<P, T>(key: string, params: P): Promise<T> {
  return queryClient.fetchQuery(parameterizedQuery<P, T>(key, params));
}

function useQueryCacheState<T>(cache: QueryCache, queryHash: string | undefined) {
  const readState = useMemo(
    () => ({
      subscribe: (onChange: () => void) => {
        if (queryHash === undefined) return () => undefined;
        return cache.subscribe((event) => {
          if (event.query.queryHash === queryHash) onChange();
        });
      },
      getSnapshot: () => (queryHash === undefined ? undefined : cache.get<T>(queryHash)?.state),
    }),
    [cache, queryHash],
  );
  return useSyncExternalStore(readState.subscribe, readState.getSnapshot);
}

export function useCachedParameterizedData<P, T>(
  key: string,
  params: P | undefined,
): T | undefined {
  const client = useQueryClient();
  const query = parameterizedQuery<P, T>(key, params);
  // Keep the entry from being collected without fetching it. The live cache still owns
  // the data when a reset or removal retires the read.
  useQuery({
    ...query,
    enabled: false,
    subscribed: params !== undefined,
    notifyOnChangeProps: [],
  });
  const queryHash = params === undefined ? undefined : client.defaultQueryOptions(query).queryHash;
  return useQueryCacheState<T>(client.getQueryCache(), queryHash)?.data;
}

export function createParameterizedDataQuery<P, T>(
  key: string,
  options?: ParameterizedQueryOptions<P>,
): (params: P | undefined, subscribed?: boolean) => UseQueryResult<T> {
  const keep = options?.keepWhenContinuous;
  const useData = (query: ReturnType<typeof parameterizedQuery<P, T>>, subscribed: boolean) =>
    useQuery({
      ...query,
      subscribed,
      staleTime: options?.staleTime ?? query.staleTime,
    });
  if (!keep)
    return (params, subscribed = true) =>
      useData(parameterizedQuery<P, T>(key, params), subscribed);
  return (params, subscribed = true) => {
    const client = useQueryClient();
    const query = parameterizedQuery<P, T>(key, params);
    const queryHash = client.defaultQueryOptions(query).queryHash;
    const cache = client.getQueryCache();
    // Observer placeholders can outlive a reset while effects are disconnected.
    // Native cache state makes reconnection recompute continuity after reset or eviction.
    useQueryCacheState<T>(cache, queryHash);
    return useData(
      queryOptions({
        ...query,
        placeholderData: (_previous, previousQuery) => {
          if (!previousQuery) return undefined;
          const prior = previousQuery.queryKey[1] as P | undefined;
          // Observers can retain evicted Queries; continuity belongs to the current cache entry.
          return prior !== undefined && params !== undefined && keep(prior, params)
            ? cache.get<typeof _previous>(previousQuery.queryHash)?.state.data
            : undefined;
        },
      }),
      subscribed,
    );
  };
}

export function createPagedDataQuery<
  P extends { cursor?: string },
  T extends { nextCursor?: string },
>(key: string) {
  return (params: P | undefined, subscribed = true) =>
    useInfiniteQuery({
      queryKey: [key, params, "pages"],
      initialPageParam: undefined as string | undefined,
      queryFn: ({ pageParam, signal }) =>
        loadData<T, P>(
          key,
          params === undefined ? undefined : { ...params, cursor: pageParam },
          signal,
        ),
      getNextPageParam: (page) => page.nextCursor,
      enabled: params !== undefined && subscribed,
      subscribed,
      ...STATIC_QUERY_OPTIONS,
    });
}
