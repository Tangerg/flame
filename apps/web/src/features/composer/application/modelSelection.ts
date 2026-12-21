import type { SessionModel } from "@flame/runtime-client/wire";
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
  selection: SessionModel | null | undefined,
): ResolvedComposerModelSelection<T> | undefined {
  if (selection === undefined) return undefined;
  // A Session override may name a provider alias absent from discovery.
  if (selection !== null) {
    const sessionModel = models.find(
      (candidate) => candidate.provider === selection.provider && candidate.id === selection.model,
    );
    return {
      provider: selection.provider,
      modelId: selection.model,
      model: sessionModel,
      reasoningEffort: selection.reasoningEffort ?? sessionModel?.reasoningLevelOrDefault(),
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
