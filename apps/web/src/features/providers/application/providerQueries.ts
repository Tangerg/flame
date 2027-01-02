import type { ModelCatalog } from "@flame/runtime-client";
import { createDataQuery } from "@/extensions/dataQuery";
import type { SelectableModel } from "./selectableModel";
import type { ProviderCredentialSummary } from "./providerSetup";

export const PROVIDERS_KEY = "providers";
export const MODELS_KEY = "models";
export const useModelCatalog = createDataQuery<ModelCatalog<SelectableModel>>(MODELS_KEY);
export const useProviders = createDataQuery<ProviderCredentialSummary[]>(PROVIDERS_KEY);
