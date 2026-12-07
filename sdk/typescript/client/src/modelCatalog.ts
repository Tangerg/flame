import type { Model } from "@flame/runtime-client/wire";
import type { FlameClient } from "./sdk";

export interface ModelCatalog<T = Model> {
  models: T[];
  failures: { provider: string; error: unknown }[];
}

export async function readConfiguredModelCatalog(
  client: FlameClient,
  signal?: AbortSignal,
): Promise<ModelCatalog> {
  const { data } = await client.providers.list(signal);
  const catalogs = await Promise.all(
    data
      .filter((provider) => provider.configured)
      .map(async ({ id }): Promise<ModelCatalog> => {
        try {
          const list = await client.models.list(id, signal);
          return { models: list.data, failures: [] };
        } catch (error) {
          signal?.throwIfAborted();
          return { models: [], failures: [{ provider: id, error }] };
        }
      }),
  );
  return {
    models: catalogs.flatMap((catalog) => catalog.models),
    failures: catalogs.flatMap((catalog) => catalog.failures),
  };
}
