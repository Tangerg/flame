import type { ModelCatalog } from "@flame/runtime-client";
import * as token from "@flame/ui/tokens.stylex";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { useId, useSyncExternalStore, type CSSProperties } from "react";
import {
  failureText,
  type ComponentContext,
  type Translate,
} from "@flame/component-sdk";
import type { ModelInfo } from "@flame/runtime-client/wire";
import {
  Button,
  FormRow,
  ListRow,
  Metadata,
  RecordBody,
  RecordHeading,
  Select,
  type ListBoxItemData,
  ListBox,
  Label,
  Description,
} from "@flame/ui";
import type { ProviderSettings, Read, RoleKind } from "./settings";
import { CommandFeedback } from "./feedback";
const column = {
  display: "grid",
  minWidth: 0,
  gap: token.layout.fieldGap,
} as const;
// The control sits in a FormRow's second column like the provider forms above it: the
// Select's fill hangs by the row bleed so its text starts on that column's label line.
const control = {
  ...column,
  "--field-hang": token.space.s3,
} as CSSProperties;
type ModelRef = { provider: string; model: string };
type Choice = ModelRef & { label: string };
const choiceKey = (value: ModelRef) =>
  JSON.stringify([value.provider, value.model]);
function modelChoice(model: ModelInfo): Choice {
  return {
    provider: model.provider,
    model: model.model,
    label: model.name,
  };
}
type Snapshot = ReturnType<ProviderSettings["getSnapshot"]>;

const ROLES = {
  utility: {
    title: "providers.utility.title",
    description: "providers.utility.desc",
    unset: "providers.utility.main",
  },
  embedding: {
    title: "providers.embedding.title",
    description: "providers.embedding.desc",
    unset: "providers.embedding.off",
  },
} as const satisfies Record<RoleKind, Record<string, string>>;

// A utility role may use any listed model; an embedding role uses the preset
// embedding model of a configured provider that can embed.
function roleChoices(kind: RoleKind, state: Snapshot): Choice[] {
  if (kind === "utility")
    return (state.models.data?.models ?? []).map(modelChoice);
  return (state.providers.data ?? [])
    .filter(
      (provider) =>
        provider.enabled &&
        provider.configured &&
        provider.embeddingCapable &&
        provider.defaultEmbeddingModel,
    )
    .map((provider) => ({
      provider: provider.id,
      model: provider.defaultEmbeddingModel!,
      label: provider.defaultEmbeddingModel!,
    }));
}

const DEFAULT_ROLE = "default";

interface RoleOption extends ListBoxItemData {
  value: string;
  detail?: string;
}

function roleOptions(
  choices: Choice[],
  unsetLabel: string,
  unlisted: ModelRef | undefined,
): RoleOption[] {
  const rows = unlisted
    ? [...choices, { ...unlisted, label: unlisted.model }]
    : choices;
  const unlistedKey = unlisted && choiceKey(unlisted);
  const showProvider = new Set(rows.map((choice) => choice.provider)).size > 1;
  const labelKey = (choice: Choice) =>
    JSON.stringify([choice.label, providerDisplayName(choice.provider)]);
  const labelCounts = new Map<string, number>();
  for (const choice of rows) {
    const label = labelKey(choice);
    labelCounts.set(label, (labelCounts.get(label) ?? 0) + 1);
  }
  return [
    { value: DEFAULT_ROLE, label: unsetLabel },
    ...rows.map((choice) => {
      const value = choiceKey(choice);
      const provider = providerDisplayName(choice.provider);
      const ambiguous = (labelCounts.get(labelKey(choice)) ?? 0) > 1;
      const detail = [
        showProvider ? (ambiguous ? choice.provider : provider) : undefined,
        ambiguous && choice.model !== choice.label ? choice.model : undefined,
      ]
        .filter(Boolean)
        .join(" · ");
      return {
        value,
        label: choice.label,
        detail: detail || undefined,
        disabled: value === unlistedKey,
      };
    }),
  ];
}

function RoleNotes({
  t,
  kind,
  stale,
  unavailable,
  catalogNotice,
  choiceCount,
  embeddingProviderCount,
}: {
  t: Translate;
  kind: RoleKind;
  stale: boolean;
  unavailable: boolean;
  catalogNotice?: string;
  choiceCount: number;
  embeddingProviderCount: number;
}) {
  return (
    <>
      {stale && <Metadata>{t("providers.role.stale")}</Metadata>}
      {unavailable && <Metadata>{t("providers.notConfigured")}</Metadata>}
      {catalogNotice && <Metadata>{catalogNotice}</Metadata>}
      {kind === "embedding" && choiceCount === 0 && (
        <Metadata>
          {t(
            embeddingProviderCount
              ? "providers.embedding.noPreset"
              : "providers.embedding.none",
          )}
        </Metadata>
      )}
    </>
  );
}

function RolePending({
  t,
  title,
  failed,
  onRetry,
}: {
  t: Translate;
  title: string;
  failed: boolean;
  onRetry(): void;
}) {
  if (!failed)
    return (
      <Button disabled aria-label={title} variant="tertiary">
        {t("reading")}
      </Button>
    );
  return (
    <>
      <p role="alert">{t("providers.role.loadError")}</p>
      <Button
        aria-label={`${t("retry")} · ${title}`}
        onClick={onRetry}
        variant="ghost"
      >
        {t("retry")}
      </Button>
    </>
  );
}

export function RoleSection({
  kind,
  context,
  settings,
  t,
}: {
  kind: RoleKind;
  context: ComponentContext;
  settings: ProviderSettings;
  t: Translate;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const read = state[kind];
  const role = read.data;
  const descriptionId = useId();
  const known = role !== undefined && state.providers.data !== undefined;
  const labels = ROLES[kind];
  const title = t(labels.title);
  const saved = role?.model ?? undefined;
  const configured =
    state.providers.data?.filter(
      (provider) => provider.enabled && provider.configured,
    ) ?? [];
  const embeddingProviders = configured.filter(
    (provider) => provider.embeddingCapable,
  );
  const choices = roleChoices(kind, state);
  const value = saved ? choiceKey(saved) : DEFAULT_ROLE;
  const unlisted =
    saved && !choices.some((choice) => choiceKey(choice) === value)
      ? saved
      : undefined;
  const options = roleOptions(choices, t(labels.unset), unlisted);
  const selected = options.find((option) => option.value === value);
  const command = state.commands.get(kind);
  const feedback = state.feedback.get(kind);
  const failed = read.phase === "failed" || state.providers.phase === "failed";
  const pick = (value: string) => {
    const choice = choices.find((choice) => choiceKey(choice) === value);
    if (role && (value === DEFAULT_ROLE || choice))
      void settings.setRole(context, {
        role: kind,
        version: role.version,
        model: choice
          ? { provider: choice.provider, model: choice.model }
          : null,
      });
  };
  const unavailable =
    saved !== undefined &&
    !configured.some((provider) => provider.id === saved.provider);
  const catalogReady =
    kind === "embedding"
      ? state.providers.phase === "ready"
      : state.models.phase === "ready" &&
        !state.models.data.failures.some(
          ({ provider }) => provider === saved?.provider,
        );
  const catalogNotice =
    unlisted && !unavailable && read.phase === "ready" && catalogReady
      ? t("providers.role.unlisted")
      : undefined;
  return (
    <ListRow aria-busy={command?.phase === "running" || undefined}>
      <div data-focus-unit="">
        <FormRow>
          <div style={column}>
            <RecordHeading title={title} description={t(labels.description)} />
            {known && (
              <RoleNotes
                t={t}
                kind={kind}
                stale={failed}
                unavailable={unavailable}
                catalogNotice={catalogNotice}
                choiceCount={choices.length}
                embeddingProviderCount={embeddingProviders.length}
              />
            )}
          </div>
          <div style={control}>
            {!known ? (
              <RolePending
                t={t}
                title={title}
                failed={failed}
                onRetry={() => {
                  settings.refreshRead(context, kind);
                  settings.refreshRead(context, "providers");
                }}
              />
            ) : (
              <>
                <Select
                  value={value}
                  disabled={options.length === 1 || Boolean(command)}
                  onValueChange={(value) => value !== null && pick(value)}
                  items={options}
                >
                  <Select.Trigger
                    aria-label={title}
                    aria-describedby={descriptionId}
                  >
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {options.map((option) => (
                        <ListBox.Item
                          key={option.value}
                          id={option.value}
                          textValue={option.label}
                          disabled={option.disabled}
                        >
                          <div style={column}>
                            <Label>{option.label}</Label>
                            {option.detail && (
                              <Description>{option.detail}</Description>
                            )}
                          </div>
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      ))}
                    </ListBox>
                  </Select.Popover>
                </Select>
                <span id={descriptionId} hidden>
                  {[selected?.label, selected?.detail, catalogNotice]
                    .filter(Boolean)
                    .join(" ")}
                </span>
                {command?.phase === "running" && (
                  <p role="status">{t("providers.saving")}</p>
                )}
              </>
            )}
            {kind === "utility" && (
              <ModelCatalogStatus
                read={state.models}
                t={t}
                refresh={() => settings.refreshRead(context, "models")}
              />
            )}
            <CommandFeedback
              context={context}
              settings={settings}
              resource={kind}
              command={command}
              feedback={feedback}
              t={t}
            />
          </div>
        </FormRow>
      </div>
    </ListRow>
  );
}

function ModelCatalogStatus({
  read,
  refresh,
  t,
}: {
  read: Read<ModelCatalog>;
  refresh(): void;
  t: Translate;
}) {
  if (read.data === undefined && read.phase === "loading")
    return <p role="status">{t("reading")}</p>;
  const issue =
    read.phase === "failed"
      ? failureText(read.error)
      : read.data?.failures
          .map(
            ({ provider, error }) =>
              `${providerDisplayName(provider)}: ${failureText(error)}`,
          )
          .join("\n");
  if (!issue) return null;
  return (
    <div role="alert">
      <RecordBody>
        {t("providers.models.error")} {issue}
      </RecordBody>
      {read.phase === "failed" && read.data !== undefined && (
        <Metadata>{t("read.retained")}</Metadata>
      )}
      <Button onClick={refresh} variant="ghost">
        {t("retry")}
      </Button>
    </div>
  );
}
