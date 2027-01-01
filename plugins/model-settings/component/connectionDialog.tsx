import { useState, useSyncExternalStore } from "react";
import {
  failureText,
  isErrorType,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { Provider } from "@flame/runtime-client/wire";
import {
  LiteralField,
  FormDialog,
  FormField,
  SecretField,
  type FormDialogProps,
} from "@flame/ui";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { ProviderEdit, type ProviderFields } from "./edit";
import { CommandFeedback } from "./feedback";
import { isHeld, type ProviderSettings } from "./settings";

/** What to know about a plan before its key is entered. */
const PLAN_NOTES = new Map([
  ["nanogpt-pro", "providers.nano"],
  ["poe", "providers.poe"],
  ["ollama-cloud", "providers.ollama"],
  ["opencode-go", "providers.goBalance"],
  ["minimax-m-plan-cn", "providers.minimaxCredits"],
  ["minimax-m-plan-global", "providers.minimaxCredits"],
  ["xiaomi-token-plan-cn", "providers.mimoKeys"],
  ["xiaomi-token-plan-sgp", "providers.mimoKeys"],
  ["xiaomi-token-plan-ams", "providers.mimoKeys"],
]);

function addressHint(
  { provider: { profile }, fields, destination }: ProviderEdit,
  t: Translate,
) {
  const { appendsPath, requiredSuffix } = profile?.endpointPolicy ?? {};
  if (requiredSuffix) {
    return t("providers.form.baseUrl.suffix", { suffix: requiredSuffix });
  }
  if (!fields.baseUrl.trim() && profile?.endpoint !== "required") {
    return t("providers.form.baseUrl.optional");
  }
  if (!appendsPath) return t("providers.form.baseUrl.version");
  return destination
    ? t("providers.form.baseUrl.sends", { address: destination })
    : t("providers.form.baseUrl.mount", { suffix: appendsPath });
}

export function ConnectionDialog({
  context,
  settings,
  provider,
  finalFocus,
  t,
  onDone,
  onClose,
}: {
  context: WorkbenchContext;
  settings: ProviderSettings;
  provider: Provider;
  finalFocus: FormDialogProps["finalFocus"];
  t: Translate;
  onDone(): void;
  onClose(): void;
}) {
  const { commands } = useSyncExternalStore(
    settings.subscribe,
    settings.getSnapshot,
  );
  // What it was opened for stands while it closes on the saved provider.
  const [{ configured, credential, connectionSource }] = useState(provider);
  const [changes, setChanges] = useState<Partial<ProviderFields>>({});
  const [attempted, setAttempted] = useState(false);
  const { id, profile } = provider;
  const note = PLAN_NOTES.get(id);
  const edit = new ProviderEdit(provider, changes);
  const { fields, problems } = edit;
  const command = commands.get(id);
  const held = isHeld(command);
  const refusal = command?.phase === "refused" ? command.error : undefined;
  const refusesKey = isErrorType(refusal, "secret_invalid");
  const refusesAddress = isErrorType(refusal, "endpoint_forbidden");

  const keyMessage = () => {
    if (refusesKey) return { error: t("providers.form.apiKey.refused") };
    if (problems.apiKey && attempted) {
      return { error: t(`providers.form.apiKey.${problems.apiKey}`) };
    }
    if (problems.apiKey === "retargeted") {
      return { hint: t("providers.form.apiKey.retargeted") };
    }
    return {
      hint:
        credential.configured &&
        t(`providers.form.apiKey.${connectionSource!}`),
    };
  };
  const addressMessage = () => {
    if (refusesAddress) return { error: failureText(refusal, t) };
    if (!problems.baseUrl || !attempted) return { hint: addressHint(edit, t) };
    return {
      error: t(`providers.form.baseUrl.${problems.baseUrl}`, {
        suffix: profile?.endpointPolicy?.requiredSuffix ?? "",
      }),
    };
  };

  function change(field: keyof ProviderFields, value: string) {
    settings.dismissRefusal(id);
    setChanges({ ...changes, [field]: value });
  }
  const key = (
    <FormField
      key="apiKey"
      label={t("providers.form.apiKey")}
      {...keyMessage()}
    >
      <SecretField
        showLabel={t("common.secret.show")}
        hideLabel={t("common.secret.hide")}
        value={fields.apiKey}
        disabled={held}
        onChange={({ currentTarget }) => change("apiKey", currentTarget.value)}
      />
    </FormField>
  );
  const address = profile?.endpoint !== "fixed" && (
    <LiteralField
      key="baseUrl"
      label={t("providers.form.baseUrl")}
      {...addressMessage()}
      inputMode="url"
      placeholder={profile?.endpointPolicy?.example}
      disabled={held}
      value={fields.baseUrl}
      onValueChange={(value) => change("baseUrl", value)}
    />
  );

  return (
    <FormDialog
      open
      title={t(
        configured ? "providers.edit.title" : "providers.connect.named",
        {
          provider: providerDisplayName(id),
        },
      )}
      description={note && t(note)}
      feedback={
        !refusesKey &&
        !refusesAddress && (
          <CommandFeedback
            context={context}
            command={command}
            onSettled={onDone}
            t={t}
          />
        )
      }
      submitLabel={t(configured ? "common.save" : "providers.connect")}
      cancelLabel={t("common.cancel")}
      isPending={command?.phase === "running"}
      disabled={held}
      finalFocus={finalFocus}
      onSubmit={async () => {
        if (!edit.isValid) {
          setAttempted(true);
        } else if (await settings.save(context, edit)) {
          onDone();
        }
      }}
      onClose={() => {
        settings.dismissRefusal(id);
        onClose();
      }}
    >
      {profile?.endpoint === "required" ? [address, key] : [key, address]}
    </FormDialog>
  );
}
