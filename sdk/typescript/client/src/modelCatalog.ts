import type { ModelInfo } from "@flame/runtime-client/wire";
import type { FlameClient } from "./sdk";

export interface ModelCatalog<T = ModelInfo> {
  models: T[];
  failures: { provider: string; error: unknown }[];
}

export async function readConfiguredModelCatalog(
  client: Pick<FlameClient, "providers" | "models" | "maximumPageSize">,
  signal?: AbortSignal,
): Promise<ModelCatalog> {
  const limit = client.maximumPageSize;
  const providers = await client.providers
    .list({ enabled: true, limit }, signal)
    .autoPagingToArray();
  const catalogs = await Promise.all(
    providers
      .filter((provider) => provider.configured)
      .map(async ({ id }): Promise<ModelCatalog> => {
        try {
          const models = await client.models
            .list({ provider: id, limit }, signal)
            .autoPagingToArray();
          return { models: models.filter((m) => m.enabled), failures: [] };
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
