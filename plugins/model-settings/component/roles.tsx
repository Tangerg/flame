import { useRef, useState, useSyncExternalStore } from "react";
import {
  modelKey,
  modelOptions,
  type ModelRef,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { Provider } from "@flame/runtime-client/wire";
import { Button, ListRow, type SelectOption, SettingChoice } from "@flame/ui";
import { CommandFeedback } from "./feedback";
import { isHeld, type ProviderSettings, type RoleKind } from "./settings";

type Snapshot = ReturnType<ProviderSettings["getSnapshot"]>;
type Choice = ModelRef & { name: string };

const UNSET = "unset";

export const canEmbed = ({ enabled, configured, profile }: Provider) =>
  enabled &&
  configured &&
  !profile?.interactiveOnly &&
  profile?.embeddingCapable;

/** Undefined until they have been read. */
function roleChoices(
  role: RoleKind,
  { providers, models, embedding }: Snapshot,
): Choice[] | undefined {
  if (!providers.value) return;
  if (role === "utility") {
    const eligible = new Set(
      providers.value
        .filter(({ profile }) => profile && !profile.interactiveOnly)
        .map(({ id }) => id),
    );
    return models.value?.models.filter(({ provider }) =>
      eligible.has(provider),
    );
  }
  const chosen = embedding.value?.model;
  const choices: Choice[] = [];
  for (const { id, profile } of providers.value.filter(canEmbed)) {
    const model = profile?.defaultEmbeddingModel;
    if (model) choices.push({ provider: id, model, name: model });
    if (chosen?.provider === id && chosen.model !== model) {
      choices.push({ ...chosen, name: chosen.model });
    }
  }
  return choices;
}

export function RoleRow({
  role,
  context,
  settings,
  onCustom,
  editing,
  onSaved,
  t,
}: {
  role: RoleKind;
  context: WorkbenchContext;
  settings: ProviderSettings;
  onCustom?(button: HTMLButtonElement): void;
  editing: boolean;
  onSaved(): void;
  t: Translate;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const trigger = useRef<HTMLButtonElement>(null);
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

  function message() {
    if (!chosen) {
      return {
        hint:
          role === "embedding" && !onCustom && t("providers.embedding.none"),
      };
    }
    const { provider } = chosen;
    const source = providers.value?.find(({ id }) => id === provider);
    if (!source?.enabled || !source.configured) {
      return { error: t("providers.role.off") };
    }
    if (source.profile?.interactiveOnly) {
      return { error: t("providers.interactiveOnly") };
    }
    if (role === "embedding") {
      return canEmbed(source)
        ? {}
        : { error: t("providers.embedding.unavailable") };
    }
    const isCatalogRead = !models.value?.failures.some(
      (failed) => failed.provider === provider,
    );
    return {
      hint: !isListed && isCatalogRead && t("providers.role.unlisted"),
    };
  }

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
    setPicked(undefined);
  }

  const held = isHeld(command);
  return (
    <ListRow>
      <SettingChoice
        label={t(`providers.${role}`)}
        description={t(`providers.${role}.use`)}
        action={
          onCustom && (
            <Button
              variant="tertiary"
              aria-haspopup="dialog"
              aria-label={t("providers.embedding.customTitle")}
              focusableWhenDisabled
              disabled={held}
              onClick={(event) => onCustom(event.currentTarget)}
            >
              {t("providers.embedding.custom")}
            </Button>
          )
        }
        {...(isRead && message())}
        ref={trigger}
        disabled={!isRead || options.length === 1 || held}
        placeholder={t(isUnread ? "providers.role.unread" : "common.loading")}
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
      {!editing && (
        <CommandFeedback
          context={context}
          command={command}
          finalFocus={trigger}
          t={t}
        />
      )}
    </ListRow>
  );
}
