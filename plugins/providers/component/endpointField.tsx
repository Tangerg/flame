import * as stylex from "@stylexjs/stylex";
import { providerDisplayName } from "@flame/ui/provider-labels";
import type { Translate } from "@flame/component-sdk";
import type { Provider } from "@flame/runtime-client/wire";
import { FormField, Input, vocab } from "@flame/ui";
import type { ProviderCredentialsDraft } from "./draft";

function pathHint(
  endpoint: NonNullable<Provider["profile"]>["endpointPolicy"],
  path: string | undefined,
  t: Translate,
) {
  if (!endpoint) return undefined;
  if (endpoint.appendsPath) {
    return path
      ? t("providers.baseUrl.appends", { suffix: endpoint.appendsPath, path })
      : t("providers.baseUrl.mount", { suffix: endpoint.appendsPath });
  }
  if (endpoint.requiredSuffix)
    return t("providers.baseUrl.suffix", { suffix: endpoint.requiredSuffix });
  return t("providers.baseUrl.apiBase");
}

export function EndpointField({
  provider,
  draft,
  error,
  feedback,
  change,
  t,
}: {
  provider: Provider;
  draft: ProviderCredentialsDraft;
  error: ReturnType<ProviderCredentialsDraft["endpointError"]>;
  feedback?: string;
  change: (draft: ProviderCredentialsDraft) => void;
  t: Translate;
}) {
  const hint = pathHint(
    provider.profile?.endpointPolicy,
    draft.endpointPath(provider),
    t,
  );
  return (
    <FormField
      label={t(
        provider.profile?.endpoint === "required"
          ? "providers.baseUrl.labelRequired"
          : "providers.baseUrl.label",
      )}
      hint={hint}
      error={
        error === "suffix" ? hint : error && t(`providers.baseUrl.${error}`)
      }
    >
      <Input
        type="text"
        required={provider.profile?.endpoint === "required"}
        aria-label={t("providers.baseUrl.aria", {
          provider: providerDisplayName(provider.id),
        })}
        aria-describedby={feedback}
        value={draft.baseURL(provider)}
        onChange={(event) => change(draft.withBaseURL(event.target.value))}
        placeholder={provider.profile?.endpointPolicy?.example}
        spellCheck={false}
        autoCorrect="off"
        autoCapitalize="none"
        {...stylex.props(vocab.mono)}
      />
    </FormField>
  );
}
