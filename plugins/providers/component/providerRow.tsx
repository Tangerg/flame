import { Trash } from "@flame/icons/react";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { useId, useRef, useState, useSyncExternalStore } from "react";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import type { Provider } from "@flame/runtime-client/wire";
import {
  Button,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  Form,
  FormActions,
  FormField,
  FormRow,
  Icon,
  RecordSummary,
  Input,
  ListRow,
  Tooltip,
} from "@flame/ui";
import { ProviderCredentialsDraft } from "./draft";
import {
  providerResource,
  type ConnectionRemoval,
  type ProviderSettings,
} from "./settings";
import { EndpointField } from "./endpointField";
import { CommandFeedback } from "./feedback";

function apiKeyPlaceholder(provider: Provider, t: Translate) {
  return provider.credential.configured
    ? t("providers.apiKey.replace")
    : undefined;
}

// An unsaved edit is saved before it is tested.
function testLabel(dirty: boolean, probing: boolean) {
  if (dirty) return "providers.saveAndTest";
  return probing ? "providers.testing" : "providers.test";
}

export function ProviderRow({
  context,
  settings,
  provider,
  t,
}: {
  context: WorkbenchContext;
  settings: ProviderSettings;
  provider: Provider;
  t: Translate;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const draft =
    state.drafts.get(provider.id) ?? ProviderCredentialsDraft.initial();
  const resource = providerResource(provider.id);
  const command = state.commands.get(resource);
  const feedback = state.feedback.get(resource);
  const probing = state.probing.has(provider.id);
  const busy = Boolean(command) || probing;
  const [removing, setRemoving] = useState<ConnectionRemoval>();
  const removed = useRef(false);
  const keyField = useRef<HTMLInputElement>(null);
  const feedbackId = useId();
  const providerName = providerDisplayName(provider.id);
  const credential = provider.credential.configured;
  const dirty = draft.dirty(provider);
  const managed = provider.credentialSource === "managed";
  const hasStoredKey = provider.credentialSource === "stored" || managed;
  const clearKeyLabel = managed ? "providers.unlink" : "providers.apiKey.clear";
  const hasAddress = Boolean(provider.baseUrl);
  const idle =
    !provider.configured &&
    !hasStoredKey &&
    !hasAddress &&
    !dirty &&
    !busy &&
    feedback === undefined;
  const error = draft.endpointError(provider);
  const valid = provider.profile !== null && error === undefined;
  const answered =
    !removing && (feedback !== undefined || command?.phase === "unknown");
  const describedBy = answered ? feedbackId : undefined;
  const savable = dirty && valid && !probing && command?.phase !== "unknown";
  const change = (value: ProviderCredentialsDraft) =>
    settings.edit(context, provider, value);
  const requestRemoval = (kind: ConnectionRemoval | undefined) => {
    removed.current = false;
    settings.dismissFeedback(resource);
    setRemoving(kind);
  };
  const settleRemoval = () => {
    removed.current = true;
    setRemoving(undefined);
  };
  const removalLabel =
    removing === "connection" ? "providers.connection.remove" : clearKeyLabel;
  const commandFeedback = (
    <CommandFeedback
      context={context}
      settings={settings}
      resource={resource}
      command={command}
      feedback={feedback}
      onSettled={settleRemoval}
      t={t}
    />
  );
  return (
    <ListRow>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            <RecordSummary title={providerName} />
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Form
              onSubmit={(event) => {
                event.preventDefault();
                if (savable) void settings.save(context, provider, draft);
              }}
            >
              {!provider.profile && (
                <p role="status">{t("providers.unavailable")}</p>
              )}
              <FormRow>
                <FormField
                  label={t("providers.apiKey.label")}
                  hint={
                    credential &&
                    [
                      t("providers.key"),
                      managed && t("providers.managed"),
                      provider.credentialSource === "env" &&
                        t("providers.fromEnv"),
                    ]
                      .filter(Boolean)
                      .join(" · ")
                  }
                  action={
                    hasStoredKey && (
                      <Tooltip.Button
                        aria-label={t(clearKeyLabel)}
                        variant="ghost"
                        isIconOnly
                        disabled={busy}
                        onClick={() => requestRemoval("key")}
                      >
                        <Icon glyph={Trash} size="md" />
                      </Tooltip.Button>
                    )
                  }
                >
                  <Input
                    ref={keyField}
                    disabled={!provider.profile}
                    type="password"
                    autoComplete="off"
                    aria-label={t("providers.apiKey.aria", {
                      provider: providerName,
                    })}
                    aria-describedby={describedBy}
                    value={draft.apiKey}
                    onChange={(event) =>
                      change(draft.withAPIKey(event.target.value))
                    }
                    placeholder={apiKeyPlaceholder(provider, t)}
                  />
                </FormField>
                {provider.profile && provider.profile.endpoint !== "fixed" && (
                  <EndpointField
                    provider={provider}
                    draft={draft}
                    error={dirty ? error : undefined}
                    feedback={describedBy}
                    change={change}
                    t={t}
                  />
                )}
              </FormRow>
              {!idle && (
                <FormActions
                  label={t("common.save")}
                  auxiliaryAction={
                    hasAddress && (
                      <Button
                        variant="ghost"
                        size="sm"
                        disabled={busy}
                        onClick={() => requestRemoval("connection")}
                      >
                        {t("providers.connection.remove")}
                      </Button>
                    )
                  }
                  feedback={
                    answered && <div id={feedbackId}>{commandFeedback}</div>
                  }
                >
                  <Button
                    disabled={
                      Boolean(command) ||
                      !provider.enabled ||
                      (dirty ? !valid : !provider.configured)
                    }
                    onClick={() => void settings.test(context, provider, draft)}
                    variant="outline"
                    size="sm"
                    isPending={probing}
                  >
                    {t(testLabel(dirty, probing))}
                  </Button>
                  <Button
                    type="submit"
                    disabled={!savable}
                    variant="primary"
                    size="sm"
                    isPending={command?.phase === "running"}
                  >
                    {command?.phase === "running"
                      ? t("common.saving")
                      : t("common.save")}
                  </Button>
                </FormActions>
              )}
            </Form>
            <DialogPresence>
              {removing && (
                <ConfirmDialog
                  open
                  title={t(`${removalLabel}.title`)}
                  description={t(`${removalLabel}.body`, {
                    provider: providerName,
                  })}
                  confirmLabel={t(removalLabel)}
                  cancelLabel={t("common.cancel")}
                  destructive
                  isPending={command?.phase === "running"}
                  disabled={busy}
                  // What was removed takes the button that asked for it along.
                  finalFocus={() =>
                    removed.current ? keyField.current : undefined
                  }
                  onConfirm={async () => {
                    if (await settings.removeSaved(context, provider, removing))
                      settleRemoval();
                  }}
                  onCancel={() => requestRemoval(undefined)}
                >
                  {commandFeedback}
                </ConfirmDialog>
              )}
            </DialogPresence>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </ListRow>
  );
}
