import * as token from "@flame/ui/tokens.stylex";
import { useId, useRef, useState, useSyncExternalStore } from "react";
import type { ComponentContext, Translate } from "@flame/component-sdk";
import type { Provider } from "@flame/runtime-client/wire";
import {
  Badge,
  Button,
  Disclosure,
  FormActions,
  FormField,
  FormRow,
  ModalDialog,
  RecordSummary,
  TextField,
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
const MASKED = "\u0000";

function ProviderCredentialBadge({
  provider,
  t,
}: {
  provider: Provider;
  t: Translate;
}) {
  const credential = provider.credential;
  if (credential?.source === "env")
    return (
      <Badge tone="info" title={credential.masked}>
        {t("providers.fromEnv")}
      </Badge>
    );
  if (!provider.configured) return null;
  if (!credential) return <Badge tone="success">{t("providers.ready")}</Badge>;
  // Only the masked key is data; the surrounding words keep the body face.
  const [before = "", after = ""] = t("providers.key", {
    masked: MASKED,
  }).split(MASKED);
  return (
    <Badge tone="success">
      {before}
      <span style={mono}>{credential.masked}</span>
      {after}
    </Badge>
  );
}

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
  const dirty = draft.dirty(provider);
  const hasStoredKey = provider.credential?.source === "stored";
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
    removal.kind === "connection" ? "providers.connection.remove" : "providers.apiKey.clear";
  return (
    <Disclosure
      variant="row"
      defaultOpen={provider.configured}
      title={
        <RecordSummary
          title={provider.id}
          status={<ProviderCredentialBadge provider={provider} t={t} />}
        />
      }
    >
      <FormRow>
        <FormField label={t("providers.apiKey.label")}>
          <TextField
            ref={keyField}
            type="password"
            autoComplete="off"
            aria-label={t("providers.apiKey.aria", { provider: provider.id })}
            aria-describedby={describedBy}
            value={draft.apiKey}
            onChange={(event) => change(draft.withAPIKey(event.target.value))}
            placeholder={apiKeyPlaceholder(provider, t)}
          />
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
          auxiliaryAction={(hasStoredKey || hasAddress) && (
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
          )}
        >
          <Button
            variant="outline"
            size="sm"
            disabled={
              Boolean(command) || (dirty ? !valid : !provider.configured)
            }
            pending={probing}
            onClick={() => void settings.test(context, provider, draft)}
          >
            {t(testLabel(dirty, probing))}
          </Button>
          <Button
            variant="primary"
            size="sm"
            disabled={
              !dirty || !valid || probing || command?.phase === "unknown"
            }
            pending={command?.phase === "running"}
            onClick={() => void settings.save(context, provider, draft)}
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
      <ModalDialog
        open={removal.open}
        onOpenChange={changeRemovalOpen}
        title={t(`${removalLabel}.title`)}
        description={t(`${removalLabel}.body`, {
          provider: provider.id,
        })}
        role="alertdialog"
        size="sm"
        initialFocus={cancelRemoval}
        finalFocus={() => (focusKeyOnClose.current ? (keyField.current ?? true) : true)}
        closeLabel={t("close")}
        footer={
          <>
            <Button ref={cancelRemoval} onClick={() => changeRemovalOpen(false)}>
              {t("cancel")}
            </Button>
            <Button
              tone="negative"
              disabled={busy}
              onClick={() => {
                focusKeyOnClose.current = true;
                changeRemovalOpen(false);
                void settings.removeSaved(context, provider.id, removal.kind);
              }}
            >
              {t(removalLabel)}
            </Button>
          </>
        }
      />
    </Disclosure>
  );
}
