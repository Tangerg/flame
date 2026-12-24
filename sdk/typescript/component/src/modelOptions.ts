import type { SelectOption } from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";

export interface ModelRef {
  provider: string;
  model: string;
}

export const modelKey = ({ provider, model }: ModelRef) =>
  JSON.stringify([provider, model]);

/**
 * Offers models in a `Select`, each told apart from the others: by its provider
 * when there are several, and by its ID when two share a name.
 */
export function modelOptions(
  models: readonly (ModelRef & { name: string })[],
): SelectOption<string>[] {
  const severalProviders =
    new Set(models.map(({ provider }) => provider)).size > 1;
  const named = Map.groupBy(models, ({ provider, name }) =>
    JSON.stringify([providerDisplayName(provider), name]),
  );
  return [...named.values()]
    .flatMap((namesakes) =>
      namesakes.map((choice) => ({
        choice,
        ambiguous: namesakes.length > 1,
      })),
    )
    .map(({ choice, ambiguous }) => {
      const provider = providerDisplayName(choice.provider);
      return {
        value: modelKey(choice),
        label: choice.name,
        description:
          [
            severalProviders && (ambiguous ? choice.provider : provider),
            ambiguous && choice.model !== choice.name && choice.model,
          ]
            .filter(Boolean)
            .join(" · ") || undefined,
        keywords: [provider, choice.provider, choice.model],
      };
    });
}
