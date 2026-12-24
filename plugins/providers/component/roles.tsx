import { useState, useSyncExternalStore } from "react";
import {
  modelKey,
  modelOptions,
  type ModelRef,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  FormField,
  FormRow,
  ListRow,
  RecordHeading,
  Select,
  type SelectOption,
} from "@flame/ui";
import { CommandFeedback } from "./feedback";
import type { ProviderSettings, RoleKind } from "./settings";

type Snapshot = ReturnType<ProviderSettings["getSnapshot"]>;
type Choice = ModelRef & { name: string };

const UNSET = "unset";

/** Undefined until they have been read. */
function roleChoices(
  role: RoleKind,
  { providers, models }: Snapshot,
): Choice[] | undefined {
  if (role === "utility") return models.value?.models;
  return providers.value?.flatMap(({ id, enabled, configured, profile }) => {
    const model = profile?.defaultEmbeddingModel;
    return enabled && configured && profile?.embeddingCapable && model
      ? [{ provider: id, model, name: model }]
      : [];
  });
}

export function RoleRow({
  role,
  context,
  settings,
  onSaved,
  t,
}: {
  role: RoleKind;
  context: WorkbenchContext;
  settings: ProviderSettings;
  onSaved(): void;
  t: Translate;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const [picked, setPicked] = useState<string>();
  const { providers, models } = state;
  const setting = state[role].value;
  const command = state.commands.get(role);
  const listed = roleChoices(role, state);
  const isRead = setting !== undefined && listed !== undefined;
  const isUnread = [state[role], role === "utility" ? models : providers].some(
    ({ error }) => error !== undefined,
  );
  const choices = listed ?? [];
  const chosen = setting?.model ?? undefined;
  const saved = chosen ? modelKey(chosen) : UNSET;
  const isListed = choices.some((choice) => modelKey(choice) === saved);
  const title = t(`providers.${role}`);

  const message = () => {
    if (!chosen)
      return {
        hint:
          role === "embedding" &&
          !choices.length &&
          t("providers.embedding.none"),
      };
    const { provider } = chosen;
    const isUsable = providers.value?.some(
      ({ id, enabled, configured }) => id === provider && enabled && configured,
    );
    if (!isUsable) return { error: t("providers.role.off") };
    const isCatalogRead = !models.value?.failures.some(
      (failed) => failed.provider === provider,
    );
    return {
      hint: !isListed && isCatalogRead && t("providers.role.unlisted"),
    };
  };

  const options: SelectOption<string>[] = [
    { value: UNSET, label: t(`providers.${role}.unset`) },
    ...modelOptions(
      chosen && !isListed
        ? [...choices, { ...chosen, name: chosen.model }]
        : choices,
    ).map((option) => ({
      ...option,
      disabled: !isListed && option.value === saved,
    })),
  ];

  async function pick(value: string) {
    const choice = choices.find((choice) => modelKey(choice) === value);
    setPicked(value);
    const { version } = setting!;
    const model = choice
      ? { provider: choice.provider, model: choice.model }
      : null;
    if (await settings.setRole(context, { role, version, model })) onSaved();
  }

  return (
    <ListRow>
      <FormRow>
        <RecordHeading title={title} description={t(`providers.${role}.use`)} />
        <FormField {...(isRead && message())}>
          <Select
            aria-label={title}
            disabled={!isRead || options.length === 1 || settings.isHeld(role)}
            placeholder={t(
              isUnread ? "providers.role.unread" : "common.loading",
            )}
            value={
              isRead ? (command?.phase === "running" && picked) || saved : null
            }
            onValueChange={(value) => void pick(value)}
            options={options}
            search={{
              label: t("common.search"),
              empty: t("common.noMatches"),
            }}
          />
        </FormField>
      </FormRow>
      <CommandFeedback context={context} command={command} t={t} />
    </ListRow>
  );
}
