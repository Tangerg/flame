import type { Contributor } from "@/extensions/definePlugin";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import {
  type FlameClient,
  type ModelCatalog,
  readConfiguredModelCatalog,
} from "@flame/runtime-client";
import { MODELS_KEY, PROVIDERS_KEY } from "@/features/providers/application/providerQueries";
import { SelectableModel } from "@/features/providers/application/selectableModel";
import type { ModelInfo } from "@flame/runtime-client/wire";

function displayLimit(value?: string) {
  const limit = Number(value);
  return Number.isSafeInteger(limit) && limit > 0 ? limit : undefined;
}

function selectableModel(model: ModelInfo): SelectableModel {
  return new SelectableModel({
    id: model.model,
    provider: model.provider,
    label: model.name,
    tokenLimits: {
      contextWindow: displayLimit(model.limits.context),
      maxInputTokens: displayLimit(model.limits.maxInput),
      maxOutputTokens: displayLimit(model.limits.maxOutput),
    },
    knowledgeCutoff: model.knowledgeCutoff,
    deprecated: model.deprecated,
    default: model.default,
    reasoning: model.capabilities.reasoning,
    reasoningLevels: model.capabilities.efforts,
    reasoningDefaultLevel: model.capabilities.defaultEffort,
    inputModalities: model.capabilities.input,
    outputModalities: model.capabilities.output,
    toolUse: model.capabilities.tools,
    structuredOutput: model.capabilities.structured,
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
    follows: ["models"],
    fetcher: (_params, signal) => readModelCatalog(runtimeClient(), signal),
  });
  ctx.add(DATA_PROVIDER, {
    key: PROVIDERS_KEY,
    follows: ["models"],
    fetcher: async (_params, signal) => {
      const client = runtimeClient();
      const providers = await client.providers
        .list({ enabled: true, limit: client.maximumPageSize }, signal)
        .autoPagingToArray();
      return providers.map(({ configured }) => ({ configured }));
    },
  });
}
