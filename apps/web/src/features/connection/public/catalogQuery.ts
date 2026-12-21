import { useDataQuery } from "@/extensions/dataQuery";
import { useRuntimeGeneration } from "@/features/connection/public/runtime";

export function createRuntimeCatalogQuery<T>(key: string) {
  return function useRuntimeCatalog() {
    const generation = useRuntimeGeneration();
    return useDataQuery<T>(key, generation !== null);
  };
}
