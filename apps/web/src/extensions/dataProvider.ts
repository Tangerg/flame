import type { CatalogChange, ObservedCatalog } from "./catalogs";
import { defineExtensionPoint } from "./contracts";

export interface DataProviderSpec<T = unknown, P = unknown> {
  key: string;
  fetcher: (params?: P, signal?: AbortSignal) => Promise<T>;
  /** The catalogs whose changes call for a new answer. */
  follows?: readonly ObservedCatalog[];
  /** Whether such a change concerns the answer for these parameters. Without it, each one does. */
  isAffected?(params: P, change: CatalogChange): boolean;
}

export const DATA_PROVIDER = defineExtensionPoint<DataProviderSpec>({
  id: "flame.data.provider",
  keying: "single",
  keyOf: (s) => s.key,
});

export function requiredParams<P>(key: string, params: unknown): P {
  if (params === undefined) throw new Error(`Data provider "${key}" requires parameters`);
  return params as P;
}

export function pageData<T>(request: Promise<{ items: T[] }>): Promise<T[]> {
  return request.then((page) => page.items);
}
