import { runtimeFailure } from "@flame/runtime-client";
import { QueryClient, type QueryFilters } from "@tanstack/react-query";
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: (failureCount, error) => {
        const failure = runtimeFailure(error);
        return (
          failureCount === 0 && failure?.recovery === "wait" && (failure.retryAfterMs ?? 0) > 0
        );
      },
      retryDelay: (_, error) => runtimeFailure(error)?.retryAfterMs ?? 0,
      refetchOnWindowFocus: false,
      staleTime: 60_000,
    },
  },
});

export function replaceCachedRead(options?: QueryFilters): Promise<void> {
  void queryClient.cancelQueries(options);
  return queryClient.invalidateQueries(options);
}
