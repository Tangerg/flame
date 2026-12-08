import * as token from "@flame/ui/tokens.stylex";
import { providerDisplayName } from "@flame/ui/provider-labels";
import { useId, useRef, useState, useSyncExternalStore } from "react";
import type { ComponentContext, Translate } from "@flame/component-sdk";
import type { Provider } from "@flame/runtime-client/wire";
import {
  Button,
  Disclosure,
  FormActions,
  FormField,
  FormRow,
  RecordSummary,
  Input,
  AlertDialog,
  ListRow,
} from "@flame/ui";
import { ProviderCredentialsDraft } from "./draft";
import {
  providerResource,
  type ConnectionRemoval,
  type ProviderSettings,
} from "./settings";
import { EndpointField } from "./endpointField";
import { CommandFeedback } from "./feedback";
const mono = { fontFamily: token.font.mono } as const;
const hint = { color: token.color.muted } as const;
const MASKED = "\u0000";

// A stored key replaces the effective key, whether that key was stored or read from the environment.
function apiKeyPlaceholder(provider: Provider, t: Translate) {
  return provider.credential ? t("providers.apiKey.replace") : undefined;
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
  context: ComponentContext;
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
  const [removal, setRemoval] = useState<{
    open: boolean;
    kind: ConnectionRemoval;
  }>({
    open: false,
    kind: "key",
  });
  const keyField = useRef<HTMLInputElement>(null);
  const cancelRemoval = useRef<HTMLButtonElement>(null);
  const focusKeyOnClose = useRef(false);
  const feedbackId = useId();
  const keyHintId = useId();
  const providerName = providerDisplayName(provider.id);
  const credential = provider.credential;
  const [keyPrefix, keySuffix] = credential
    ? t("providers.key", { masked: MASKED }).split(MASKED)
    : [];
  const dirty = draft.dirty(provider);
  const hasStoredKey = credential?.source === "stored";
  const hasAddress = Boolean(provider.baseUrl);
  const idle =
    !provider.configured &&
    !hasStoredKey &&
    !hasAddress &&
    !dirty &&
    !busy &&
    feedback === undefined;
  const error = draft.endpointError(provider);
  const valid = error === undefined;
  const describedBy =
    feedback?.kind === "error" || command?.phase === "unknown"
      ? feedbackId
      : undefined;
  const change = (value: ProviderCredentialsDraft) =>
    settings.edit(context, provider, value);
  const requestRemoval = (kind: ConnectionRemoval) => {
    focusKeyOnClose.current = false;
    setRemoval({ open: true, kind });
  };
  const changeRemovalOpen = (open: boolean) =>
    setRemoval((current) => ({ ...current, open }));
  const removalLabel =
    removal.kind === "connection"
      ? "providers.connection.remove"
      : "providers.apiKey.clear";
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
            <FormRow>
              <FormField label={t("providers.apiKey.label")}>
                <Input
                  ref={keyField}
                  type="password"
                  autoComplete="off"
                  aria-label={t("providers.apiKey.aria", {
                    provider: providerName,
                  })}
                  aria-describedby={
                    [credential ? keyHintId : undefined, describedBy]
                      .filter(Boolean)
                      .join(" ") || undefined
                  }
                  value={draft.apiKey}
                  onChange={(event) =>
                    change(draft.withAPIKey(event.target.value))
                  }
                  placeholder={apiKeyPlaceholder(provider, t)}
                />
                {credential && (
                  <span id={keyHintId} style={hint}>
                    {keyPrefix}
                    <span style={mono}>{credential.masked}</span>
                    {keySuffix}
                    {credential.source === "env" &&
                      ` · ${t("providers.fromEnv")}`}
                  </span>
                )}
              </FormField>
              <EndpointField
                provider={provider}
                draft={draft}
                error={dirty ? error : undefined}
                feedback={describedBy}
                change={change}
                t={t}
              />
            </FormRow>
            {!idle && (
              <FormActions
                label={t("providers.save")}
                auxiliaryAction={
                  (hasStoredKey || hasAddress) && (
                    <>
                      {hasStoredKey && (
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={busy}
                          onClick={() => requestRemoval("key")}
                        >
                          {t("providers.apiKey.clear")}
                        </Button>
                      )}
                      {hasAddress && (
                        <Button
                          variant="ghost"
                          size="sm"
                          disabled={busy}
                          onClick={() => requestRemoval("connection")}
                        >
                          {t("providers.connection.remove")}
                        </Button>
                      )}
                    </>
                  )
                }
              >
                <Button
                  disabled={
                    Boolean(command) || (dirty ? !valid : !provider.configured)
                  }
                  onClick={() => void settings.test(context, provider, draft)}
                  variant="outline"
                  size="sm"
                  isPending={probing}
                >
                  {t(testLabel(dirty, probing))}
                </Button>
                <Button
                  disabled={
                    !dirty || !valid || probing || command?.phase === "unknown"
                  }
                  onClick={() => void settings.save(context, provider, draft)}
                  variant="primary"
                  size="sm"
                  isPending={command?.phase === "running"}
                >
                  {command?.phase === "running"
                    ? t("providers.saving")
                    : t("providers.save")}
                </Button>
              </FormActions>
            )}
            <div id={feedbackId}>
              <CommandFeedback
                context={context}
                settings={settings}
                resource={resource}
                command={command}
                feedback={feedback}
                t={t}
              />
            </div>
            <AlertDialog open={removal.open} onOpenChange={changeRemovalOpen}>
              <AlertDialog.Backdrop>
                <AlertDialog.Container
                  size="sm"
                  initialFocus={cancelRemoval}
                  finalFocus={() =>
                    focusKeyOnClose.current ? (keyField.current ?? true) : true
                  }
                >
                  <AlertDialog.Dialog>
                    <AlertDialog.CloseTrigger aria-label={t("close")} />
                    <AlertDialog.Header>
                      <AlertDialog.Icon status="danger" />
                      <AlertDialog.Heading>
                        {t(`${removalLabel}.title`)}
                      </AlertDialog.Heading>
                    </AlertDialog.Header>
                    <AlertDialog.Body>
                      <AlertDialog.Description>
                        {t(`${removalLabel}.body`, {
                          provider: providerName,
                        })}
                      </AlertDialog.Description>
                    </AlertDialog.Body>
                    <AlertDialog.Footer>
                      <Button
                        ref={cancelRemoval}
                        onClick={() => changeRemovalOpen(false)}
                        variant="tertiary"
                      >
                        {t("cancel")}
                      </Button>
                      <Button
                        disabled={busy}
                        onClick={() => {
                          focusKeyOnClose.current = true;
                          changeRemovalOpen(false);
                          void settings.removeSaved(
                            context,
                            provider.id,
                            removal.kind,
                          );
                        }}
                        variant="danger"
                      >
                        {t(removalLabel)}
                      </Button>
                    </AlertDialog.Footer>
                  </AlertDialog.Dialog>
                </AlertDialog.Container>
              </AlertDialog.Backdrop>
            </AlertDialog>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </ListRow>
  );
}
