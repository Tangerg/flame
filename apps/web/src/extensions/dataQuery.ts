import {
  queryOptions,
  useInfiniteQuery,
  useQuery,
  type Query,
  type UseQueryResult,
} from "@tanstack/react-query";
import { queryClient } from "@/lib/queryClient";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { contributionsTo } from "@/extensions/kernel";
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
  const providers = contributionsTo(DATA_PROVIDER);
  let current = contributionsByKey(providers.get());
  const unsubscribe = providers.subscribe(() => {
    const previous = current;
    current = contributionsByKey(providers.get());

    const changed = (query: Query) => {
      const key = query.queryKey[0];
      return typeof key === "string" && previous.get(key) !== current.get(key);
    };
    // Reset cancels in-flight reads.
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

export function useDataQuery<T>(key: string, enabled: boolean): UseQueryResult<T> {
  return useQuery({
    queryKey: [key],
    queryFn: ({ signal }) => loadData<T, void>(key, undefined, signal),
    enabled,
    ...STATIC_QUERY_OPTIONS,
  });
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

export function createParameterizedDataQuery<P, T>(
  key: string,
  {
    staleTime = STATIC_QUERY_OPTIONS.staleTime,
    keepsLast,
  }: {
    staleTime?: number;
    /** Whether the last answer may stand in until the next one is here. */
    keepsLast?: (last: P, next: P) => boolean;
  } = {},
): (params: P | undefined, subscribed?: boolean) => UseQueryResult<T> {
  return (params, subscribed = true) =>
    useQuery({
      ...parameterizedQuery<P, T>(key, params),
      subscribed,
      staleTime,
      placeholderData: (data, query) => {
        const last = query?.queryKey[1] as P | undefined;
        return last && params && keepsLast?.(last, params) ? data : undefined;
      },
    });
}

export function createPagedDataQuery<P extends { cursor?: string }, T extends { next?: string }>(
  key: string,
) {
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
      getNextPageParam: (page) => page.next,
      enabled: params !== undefined && subscribed,
      subscribed,
      ...STATIC_QUERY_OPTIONS,
    });
}
