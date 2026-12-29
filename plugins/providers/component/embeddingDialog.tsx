import { useRef, useState, useSyncExternalStore } from "react";
import {
  confirmationIssue,
  isVersionConflict,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  MAXIMUM_MODEL_IDENTITY_CHARACTERS,
  type Provider,
  type RoleModel,
} from "@flame/runtime-client/wire";
import {
  FormDialog,
  FormField,
  Input,
  Select,
  type FormDialogProps,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { CommandFeedback } from "./feedback";
import type { ProviderSettings } from "./settings";

export function EmbeddingDialog({
  context,
  settings,
  original,
  providers,
  finalFocus,
  t,
  onDone,
  onClose,
}: {
  context: WorkbenchContext;
  settings: ProviderSettings;
  original: RoleModel;
  providers: readonly Provider[];
  finalFocus: FormDialogProps["finalFocus"];
  t: Translate;
  onDone(): void;
  onClose(): void;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const { role, version, model } = original;
  const command = state.commands.get(role);
  const held = settings.isHeld(role);
  const input = useRef<HTMLInputElement>(null);
  const [source, setSource] = useState(() =>
    providers.length === 1
      ? providers[0]
      : providers.find(({ id }) => id === model?.provider),
  );
  const [names, setNames] = useState(
    () => new Map(model ? [[model.provider, model.model]] : []),
  );
  const [sent, setSent] = useState(false);
  const value = source ? (names.get(source.id) ?? "") : "";
  const name = value.trim();
  const invalid =
    !/^[\p{L}\p{M}\p{N}\p{P}\p{S}]+$/u.test(name) ||
    [...name].length > MAXIMUM_MODEL_IDENTITY_CHARACTERS;
  const unchanged = model?.provider === source?.id && model?.model === name;
  const invalidated =
    !held &&
    (confirmationIssue(
      t,
      version,
      state.embedding.value?.version,
      command?.phase === "refused" && isVersionConflict(command.error),
    ) ||
      (source &&
        confirmationIssue(
          t,
          source.version,
          state.providers.value?.find(({ id }) => id === source.id)?.version,
        )));
  return (
    <FormDialog
      open
      title={t("providers.embedding.customTitle")}
      initialFocus={source ? input : undefined}
      finalFocus={finalFocus}
      submitLabel={t("common.save")}
      cancelLabel={t("common.cancel")}
      disabled={held || unchanged}
      isPending={command?.phase === "running"}
      invalidated={invalidated}
      feedback={
        <CommandFeedback
          context={context}
          command={command}
          onSettled={onDone}
          t={t}
        />
      }
      onClose={() => {
        settings.dismissRefusal(role);
        onClose();
      }}
      onSubmit={async () => {
        setSent(true);
        if (!source || invalid) return;
        if (
          await settings.setRole(context, {
            role,
            version,
            model: { provider: source.id, model: name },
          })
        ) {
          onDone();
        }
      }}
    >
      <FormField
        label={t("providers.embedding.provider")}
        error={sent && !source && t("providers.embedding.choose")}
      >
        <Select
          value={source?.id ?? null}
          placeholder={t("providers.embedding.choose")}
          disabled={held || !!invalidated || providers.length === 1}
          options={providers.map(({ id }) => ({
            value: id,
            label: providerDisplayName(id),
          }))}
          onValueChange={(id) => {
            settings.dismissRefusal(role);
            setSource(providers.find((provider) => provider.id === id));
            setSent(false);
          }}
        />
      </FormField>
      <FormField
        label={t("providers.embedding.name")}
        error={
          sent &&
          source &&
          invalid &&
          t("providers.embedding.invalid", {
            limit: MAXIMUM_MODEL_IDENTITY_CHARACTERS,
          })
        }
      >
        <Input
          ref={input}
          spellCheck={false}
          autoCapitalize="none"
          autoComplete="off"
          autoCorrect="off"
          value={value}
          disabled={!source}
          readOnly={held || !!invalidated}
          onChange={({ currentTarget }) => {
            if (!source) return;
            settings.dismissRefusal(role);
            setNames(new Map(names).set(source.id, currentTarget.value));
          }}
        />
      </FormField>
    </FormDialog>
  );
}
