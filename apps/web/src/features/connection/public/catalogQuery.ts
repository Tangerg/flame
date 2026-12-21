import { useDataQuery } from "@/extensions/dataQuery";
import { useRuntimeCatalogGeneration } from "@/features/connection/public/runtime";

export function createRuntimeCatalogQuery<T>(key: string) {
  return function useRuntimeCatalog() {
    const generation = useRuntimeCatalogGeneration();
    return useDataQuery<T>(key, generation !== null);
  };
}
