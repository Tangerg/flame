import { type Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER, pageData } from "@/extensions/dataProvider";
import {
  type FlameClient,
  type ModelCatalog,
  readConfiguredModelCatalog,
} from "@flame/runtime-client";
import { MODELS_KEY, PROVIDERS_KEY } from "@/features/providers/application/providerQueries";
import { SelectableModel } from "@/features/providers/application/selectableModel";
import type { Model } from "@flame/runtime-client/wire";

function selectableModel(model: Model): SelectableModel {
  return new SelectableModel({
    id: model.id,
    provider: model.provider,
    label: model.displayName ?? model.id,
    tokenLimits: model.tokenLimits,
    knowledgeCutoff: model.knowledgeCutoff,
    deprecated: model.deprecated,
    default: model.default,
    reasoning: model.capabilities?.reasoning,
    reasoningLevels: model.capabilities?.reasoningLevels,
    reasoningDefaultLevel: model.capabilities?.reasoningDefaultLevel,
    inputModalities: model.capabilities?.inputModalities,
    outputModalities: model.capabilities?.outputModalities,
    toolUse: model.capabilities?.toolUse,
    structuredOutput: model.capabilities?.structuredOutput,
  });
}

export async function readModelCatalog(
  client: FlameClient,
  signal?: AbortSignal,
): Promise<ModelCatalog<SelectableModel>> {
  const { models, failures } = await readConfiguredModelCatalog(client, signal);
  return { models: models.map(selectableModel), failures };
}

export function registerProviderDataProviders(
  ctx: Contributor,
  runtimeClient: () => FlameClient,
): void {
  ctx.add(DATA_PROVIDER, {
    key: MODELS_KEY,
    fetcher: (_params, signal) => readModelCatalog(runtimeClient(), signal),
  });
  ctx.add(DATA_PROVIDER, {
    key: PROVIDERS_KEY,
    fetcher: async (_params, signal) =>
      (await pageData(runtimeClient().providers.list(signal))).map(({ configured }) => ({
        configured,
      })),
  });
}
