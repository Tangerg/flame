import { type ComposerModelPreference } from "@/features/composer/application/state";
interface ComposerModelOption {
  id: string;
  provider: string;
  default: boolean;
  reasoningLevelOrDefault(level?: string | null): string | undefined;
}

interface ResolvedComposerModelSelection<T extends ComposerModelOption> {
  provider: string;
  modelId: string;
  model: T | undefined;
  reasoningEffort?: string;
}

export function resolveComposerModelSelection<T extends ComposerModelOption>(
  models: readonly T[],
  preference: ComposerModelPreference | undefined,
  activeSessionSelection: ComposerModelPreference | null | undefined,
): ResolvedComposerModelSelection<T> | undefined {
  if (preference) {
    const preferred = models.find(
      (candidate) =>
        candidate.provider === preference.provider && candidate.id === preference.model,
    );
    return {
      provider: preference.provider,
      modelId: preference.model,
      model: preferred,
      reasoningEffort: preference.reasoningEffort,
    };
  }
  if (activeSessionSelection === undefined) return undefined;
  // The catalog describes capabilities. The Runtime's session already owns
  // the model identity, including configured aliases absent from the catalog.
  if (activeSessionSelection !== null) {
    const sessionModel = models.find(
      (candidate) =>
        candidate.provider === activeSessionSelection.provider &&
        candidate.id === activeSessionSelection.model,
    );
    return {
      provider: activeSessionSelection.provider,
      modelId: activeSessionSelection.model,
      model: sessionModel,
      reasoningEffort:
        activeSessionSelection.reasoningEffort ?? sessionModel?.reasoningLevelOrDefault(),
    };
  }
  const runtimeDefault = models.find((candidate) => candidate.default);
  return runtimeDefault
    ? {
        provider: runtimeDefault.provider,
        modelId: runtimeDefault.id,
        model: runtimeDefault,
        reasoningEffort: runtimeDefault.reasoningLevelOrDefault(),
      }
    : undefined;
}
