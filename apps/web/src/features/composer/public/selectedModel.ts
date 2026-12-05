import { useModelCatalog } from "@/features/providers/public/queries";
import { useActiveSessionId, useAgentSessionSummary } from "@/features/agent/public/session";
import { resolveComposerModelSelection } from "@/features/composer/application/modelSelection";
import { useComposer } from "@/features/composer/public/composer";

export function useSelectedModelSelection() {
  const { data: catalog } = useModelCatalog();
  const activeSessionId = useActiveSessionId();
  const preference = useComposer().useModelPreference(activeSessionId);
  const { data: session } = useAgentSessionSummary(activeSessionId || undefined);
  return resolveComposerModelSelection(
    catalog?.models ?? [],
    preference,
    activeSessionId ? (session ?? undefined) : null,
  );
}

export function useSelectedModel() {
  return useSelectedModelSelection()?.model;
}
