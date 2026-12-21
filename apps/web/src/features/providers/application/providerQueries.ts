import type { ModelCatalog } from "@flame/runtime-client";
import { createRuntimeCatalogQuery } from "@/features/connection/public/catalogQuery";
import { SelectableModel } from "@/features/providers/application/selectableModel";
import { type ProviderCredentialSummary } from "@/features/providers/application/providerSetup";
export { SelectableModel } from "@/features/providers/application/selectableModel";

export const PROVIDERS_KEY = "providers";
export const MODELS_KEY = "models";
export const useModelCatalog = createRuntimeCatalogQuery<ModelCatalog<SelectableModel>>(MODELS_KEY);
export const useProviders = createRuntimeCatalogQuery<ProviderCredentialSummary[]>(PROVIDERS_KEY);
