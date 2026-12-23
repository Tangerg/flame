import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import * as token from "@flame/ui/tokens.stylex";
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
  const hintId = useId();
  const errorId = useId();
  const hint = pathHint(
    provider.profile?.endpointPolicy,
    draft.endpointPath(provider),
    t,
  );
  const issue =
    error === "required"
      ? t("providers.baseUrl.required")
      : error === "invalid"
        ? t("providers.baseUrl.invalid")
        : undefined;
  return (
    <FormField
      label={t(
        provider.profile?.endpoint === "required"
          ? "providers.baseUrl.labelRequired"
          : "providers.baseUrl.label",
      )}
    >
      <Input
        type="text"
        required={provider.profile?.endpoint === "required"}
        aria-label={t("providers.baseUrl.aria", {
          provider: providerDisplayName(provider.id),
        })}
        aria-describedby={
          [feedback, hint ? hintId : undefined, issue ? errorId : undefined]
            .filter(Boolean)
            .join(" ") || undefined
        }
        value={draft.baseURL(provider)}
        onChange={(event) => change(draft.withBaseURL(event.target.value))}
        placeholder={provider.profile?.endpointPolicy?.example}
        aria-invalid={error !== undefined || undefined}
        spellCheck={false}
        autoCorrect="off"
        autoCapitalize="none"
        {...stylex.props(vocab.mono)}
      />
      {hint && (
        <span id={hintId} style={{ color: token.color.muted }}>
          {hint}
        </span>
      )}
      {issue && (
        <span id={errorId} style={{ color: token.color.dangerSoftForeground }}>
          {issue}
        </span>
      )}
    </FormField>
  );
}
