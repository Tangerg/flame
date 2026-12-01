import { useModelCatalog } from "@/features/providers/public/queries";
import { useActiveSessionId, useAgentSessionSummary } from "@/features/agent/public/session";
import { resolveComposerModelSelection } from "@/features/composer/application/modelSelection";
import { useComposerModelPreference } from "@/features/composer/public/modelPreference";

export function useSelectedModelSelection() {
  const { data: catalog } = useModelCatalog();
  const preference = useComposerModelPreference();
  const activeSessionId = useActiveSessionId();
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
