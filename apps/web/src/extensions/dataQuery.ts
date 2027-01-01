import {
  queryOptions,
  useInfiniteQuery,
  useQuery,
  type Query,
  type UseQueryResult,
} from "@tanstack/react-query";
import type { TopicName } from "@flame/runtime-client/wire";
import { queryClient, replaceCachedRead } from "@/lib/queryClient";
import type { CatalogChange, ObservedCatalog } from "./catalogs";
import { DATA_PROVIDER } from "./dataProvider";
import { contributionsTo } from "./kernel";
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

  if (import.meta.hot) {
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
}

trackProviders();

/**
 * Under what an answer is kept: the key of its provider, then what it was asked with. Whatever is
 * done to one of these is done to all that go on from it.
 */
export function dataKey(key: string, ...params: unknown[]): readonly unknown[] {
  return [key, ...params];
}

/** Reads again what a provider has answered, or only where `matches` accepts the parameters. */
export function refreshData<P>(
  key: string,
  matches?: (params: P | undefined) => boolean,
): Promise<void> {
  return replaceCachedRead({
    queryKey: dataKey(key),
    predicate: matches && (({ queryKey }) => matches(queryKey[1] as P | undefined)),
  });
}

function* followersOf(topics: readonly TopicName[]) {
  for (const { value } of contributionsByKey(contributionsTo(DATA_PROVIDER).get()).values()) {
    if (value.follows?.some((catalog) => topics.includes(catalog))) yield value;
  }
}

/** Reads again what a change concerns. */
export function refreshChangedData(change: CatalogChange): void {
  for (const provider of followersOf(change.topics)) {
    void refreshData(
      provider.key,
      (params) => params === undefined || (provider.isAffected?.(params, change) ?? true),
    );
  }
}

/** The parameters of every answer on the page that follows a catalog. */
export function paramsInUse(catalog: ObservedCatalog): unknown[] {
  const keys = new Set<unknown>(Array.from(followersOf([catalog]), ({ key }) => key));
  return queryClient
    .getQueryCache()
    .getAll()
    .flatMap((query) => {
      const [key, params] = query.queryKey;
      return params !== undefined && keys.has(key) && query.isActive() ? [params] : [];
    });
}

export function createDataQuery<T>(key: string): () => UseQueryResult<T> {
  return () =>
    useQuery({
      queryKey: dataKey(key),
      queryFn: ({ signal }) => loadData<T, void>(key, undefined, signal),
      ...STATIC_QUERY_OPTIONS,
    });
}

export function parameterizedQuery<P, T>(key: string, params: P | undefined) {
  return queryOptions({
    queryKey: dataKey(key, params),
    queryFn: ({ signal }) => loadData<T, P>(key, params, signal),
    enabled: params !== undefined,
    ...STATIC_QUERY_OPTIONS,
  });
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
      queryKey: dataKey(key, params, "pages"),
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
