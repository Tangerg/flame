import { readConfiguredModelCatalog } from "@flame/runtime-client";
import type { ModelInfo } from "@flame/runtime-client/wire";
import {
  failureText,
  modelKey,
  modelOptions,
  snapshotWithdrawn,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { FormField, FormRow, Notice, Select } from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { effortName } from "./effort";
import type { Fields } from "./fields";

type Selection = Fields["modelSelection"];

export const DEFAULT_MODEL: Selection = {
  provider: "",
  model: "",
  reasoningEffort: "",
};
const DEFAULT = "default";

interface Offered {
  models: ModelInfo[];
  /** Providers whose models could not be read, with the reason. */
  failed: ReadonlyMap<string, unknown>;
}

export function ModelFields({
  value,
  error,
  disabled,
  onChange,
  context,
  t,
}: {
  value: Selection;
  error: string | undefined;
  disabled: boolean;
  onChange(value: Selection): void;
  context: WorkbenchContext;
  t: Translate;
}) {
  const reading = useRuntimeSnapshot<Offered>(
    context,
    [{ name: "models" }],
    async (signal, previous) => {
      const { models, failures } = await readConfiguredModelCatalog(
        context.runtime,
        signal,
      );
      const failed = new Map(
        failures.map(({ provider, error }) => [provider, error]),
      );
      const kept = previous?.models.filter(
        ({ provider }) =>
          failed.has(provider) && !snapshotWithdrawn(failed.get(provider)),
      );
      return { models: [...models, ...(kept ?? [])], failed };
    },
  );
  const { models = [], failed } = reading.value ?? {};
  const chosen = value.model ? modelKey(value) : DEFAULT;
  const model = models.find((candidate) => modelKey(candidate) === chosen);
  const efforts = [...(model?.capabilities.efforts ?? [])];
  if (value.reasoningEffort && !efforts.includes(value.reasoningEffort)) {
    efforts.push(value.reasoningEffort);
  }
  const problems =
    reading.error !== undefined
      ? [failureText(reading.error, t)]
      : [...(failed ?? [])].map(
          ([provider, reason]) =>
            `${providerDisplayName(provider)}: ${failureText(reason, t)}`,
        );
  const missing =
    chosen !== DEFAULT && !model && failed && !failed.has(value.provider);
  return (
    <>
      <FormRow>
        <FormField
          label={t("field.model")}
          hint={
            model?.deprecated
              ? t("model.deprecated")
              : missing && t("model.unavailable")
          }
          error={error}
        >
          <Select
            value={chosen}
            disabled={disabled}
            onValueChange={(key) => {
              const next = models.find(
                (candidate) => modelKey(candidate) === key,
              );
              if (next) {
                onChange({
                  provider: next.provider,
                  model: next.model,
                  reasoningEffort: next.capabilities.efforts.includes(
                    value.reasoningEffort,
                  )
                    ? value.reasoningEffort
                    : "",
                });
              } else if (key === DEFAULT) {
                onChange(DEFAULT_MODEL);
              }
            }}
            // A saved model stays a choice once it is no longer offered.
            options={[
              { value: DEFAULT, label: t("model.default") },
              ...modelOptions([
                ...models.filter(
                  (candidate) => !candidate.deprecated || candidate === model,
                ),
                ...(chosen !== DEFAULT && !model
                  ? [{ ...value, name: value.model }]
                  : []),
              ]),
            ]}
            search={{
              label: t("common.search"),
              empty: t("common.noMatches"),
            }}
          />
        </FormField>
        {efforts.length > 0 && (
          <FormField label={t("field.effort")}>
            <Select
              value={value.reasoningEffort || DEFAULT}
              disabled={disabled}
              onValueChange={(effort) =>
                onChange({
                  ...value,
                  reasoningEffort: effort === DEFAULT ? "" : effort,
                })
              }
              options={[
                { value: DEFAULT, label: t("effort.default") },
                ...efforts.map((effort) => ({
                  value: effort,
                  label: effortName(effort, t),
                })),
              ]}
            />
          </FormField>
        )}
      </FormRow>
      {problems.length > 0 && (
        <Notice
          status="danger"
          title={t("models.failed")}
          action={{
            label: t("common.retry"),
            onClick: reading.reload,
            isPending: reading.loading,
          }}
        >
          {problems.join("\n")}
        </Notice>
      )}
    </>
  );
}
