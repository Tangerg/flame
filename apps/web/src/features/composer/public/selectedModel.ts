import { useModelCatalog, type SelectableModel } from "@/features/providers/public/queries";
import { useActiveSessionId, useAgentSessionSummary } from "@/features/agent/public/session";
import { useCurrentRootMaterial } from "@/features/agent/public/run";
import { resolveComposerModelSelection } from "@/features/composer/application/modelSelection";
import { useComposer } from "@/features/composer/public/composer";

function useStartModelSelection(models: readonly SelectableModel[]) {
  const activeSessionId = useActiveSessionId();
  const unassignedModel = useComposer().useUnassignedModel();
  const { data: session } = useAgentSessionSummary(activeSessionId || undefined);
  const selection = activeSessionId
    ? session?.defaults && (session.defaults.model ?? null)
    : (unassignedModel ?? null);
  return resolveComposerModelSelection(models, selection);
}

export function useSelectedModelSelection() {
  const { data: catalog } = useModelCatalog();
  return useStartModelSelection(catalog?.models ?? []);
}

export function useComposerDeliveryModel() {
  const { data: catalog } = useModelCatalog();
  const start = useStartModelSelection(catalog?.models ?? []);
  const { running, modelSelection } = useCurrentRootMaterial();
  if (!running) return start?.model;
  if (!modelSelection) return undefined;
  return catalog?.models.find(
    (model) => model.provider === modelSelection.provider && model.id === modelSelection.model,
  );
}
