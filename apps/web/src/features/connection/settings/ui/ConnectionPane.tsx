import * as stylex from "@stylexjs/stylex";
import { use, useLayoutEffect, useState } from "react";
import {
  LiteralField,
  LimitedTextField,
  StatusDot,
  type StatusDotState,
  Button,
  Facts,
  type Fact,
  FormActions,
  FormField,
  FormRow,
  InlineLiteral,
  isConcealed,
  isImeKey,
  Notice,
  PanelSection,
  Popover,
  RecordHeading,
  SegmentedControl,
  vocab,
  SecretField,
} from "@flame/ui";
import { useT, type MessageKey } from "@/lib/i18n/index";
import {
  endpointRejectionText,
  useRuntime,
  type RuntimeEndpointChange,
  type RuntimeEndpointRejection,
} from "@/features/connection/public/endpoint";
import { useRuntimeEndpoint, useRuntimeProcess } from "@/features/connection/public/runtime";
import { useRuntimeLocationLabel } from "@/features/connection/public/runtimeLocation";
import {
  CONNECTION_FIELDS,
  SettingsFieldFocus,
  useSettingsField,
} from "@/features/settings/public/fieldFocus";
import {
  runtimeRefusal,
  runtimeTokenProblem,
  useRuntimeServiceStatus,
  type RuntimeServicePhase,
} from "@/features/connection/public/serviceStatus";
import { layout } from "@flame/ui/tokens.stylex";
const cp = stylex.create({
  form: { display: "grid", gap: layout.fieldGap, minWidth: 0 },
});

const DOT_STATE: Record<RuntimeServicePhase, StatusDotState> = {
  checking: "running",
  reconnecting: "running",
  ready: "success",
  unhealthy: "danger",
  unavailable: "danger",
};

const STATUS_KEY: Record<RuntimeServicePhase, MessageKey> = {
  checking: "settings.connection.status.checking",
  reconnecting: "runtime.connection.reconnecting",
  ready: "settings.connection.status.ready",
  unhealthy: "settings.connection.status.unhealthy",
  unavailable: "settings.connection.status.unavailable",
};

function RuntimeServiceStatus({
  service,
  endpoint,
  label,
  refusal,
  refreshing,
  onRefresh,
}: {
  service: ReturnType<typeof useRuntimeServiceStatus>;
  endpoint: string;
  label: string;
  refusal: ReturnType<typeof runtimeRefusal>;
  refreshing: boolean;
  onRefresh(): void;
}) {
  const t = useT();
  const { observation, failure, phase } = service;
  const detailsLabel = t("settings.connection.status.details");
  const status =
    refusal ??
    (failure?.reason === "timeout" ? "settings.connection.status.timeout" : STATUS_KEY[phase]);
  const facts: Fact[] = [
    [t("settings.connection.status.address"), <InlineLiteral>{endpoint}</InlineLiteral>],
  ];
  if (observation) {
    facts.push(
      [
        t("settings.connection.status.server"),
        <InlineLiteral>{`${observation.server.name} ${observation.server.version}`}</InlineLiteral>,
      ],
      [
        t("settings.connection.status.protocol"),
        <InlineLiteral>{observation.revision}</InlineLiteral>,
      ],
    );
  }
  if (failure?.reason === "failed") {
    facts.push([t("settings.connection.status.diagnostic"), failure.detail]);
  }
  return (
    <RecordHeading
      title={<bdi>{label}</bdi>}
      status={
        <StatusDot state={DOT_STATE[phase]}>
          <span aria-live="polite">{t(status)}</span>
        </StatusDot>
      }
      controls={
        <>
          <Button
            type="button"
            disabled={phase === "checking" || phase === "reconnecting"}
            onClick={onRefresh}
            variant="tertiary"
            size="sm"
            isPending={refreshing}
          >
            {t("settings.connection.status.refresh")}
          </Button>
          <Popover>
            <Button type="button" variant="ghost" size="sm">
              {detailsLabel}
            </Button>
            <Popover.Content placement="bottom end" aria-label={detailsLabel}>
              <Popover.Dialog>
                <Facts layout="rows" values={facts} />
              </Popover.Dialog>
            </Popover.Content>
          </Popover>
        </>
      }
    />
  );
}

type ConnectionMode = "direct" | "registered";

interface ConnectionFailure {
  reason: RuntimeEndpointRejection;
  submittedFrom?: Element | null;
}

export function ConnectionPane() {
  const runtime = useRuntime();
  const { applyRuntimeEndpoint, resetRuntimeEndpoint, trustRuntime, forgetTrustedRuntime } =
    runtime.endpoint;
  const t = useT();
  const appliedEndpoint = useRuntimeEndpoint((endpoint) => endpoint.currentRuntimeEndpoint());
  const defaultEndpoint = useRuntimeEndpoint((endpoint) => endpoint.defaultRuntimeEndpoint());
  const usingDefaultConnection = useRuntimeEndpoint((endpoint) =>
    endpoint.usesDefaultRuntimeConnection(),
  );
  const tokenStored = useRuntimeEndpoint((endpoint) => endpoint.hasRuntimeAccessToken());
  const profile = useRuntimeEndpoint((endpoint) => endpoint.trustedRuntime());
  const process = useRuntimeProcess();
  const location = useRuntimeLocationLabel(
    process?.endpoint === appliedEndpoint ? process : undefined,
  );
  const service = useRuntimeServiceStatus();
  const [mode, setMode] = useState<ConnectionMode>("direct");
  const [url, setUrl] = useState(appliedEndpoint);
  const editingCurrentEndpoint = useRuntimeEndpoint((endpoint) =>
    endpoint.matchesCurrentRuntimeEndpoint(url),
  );
  // null keeps the current address's token; an empty string removes it.
  const [tokenDraft, setTokenDraft] = useState<string | null>(null);
  const [name, setName] = useState(profile?.name ?? "");
  const [knownStore, setKnownStore] = useState("");
  const [failure, setFailure] = useState<ConnectionFailure | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [registering, setRegistering] = useState(false);

  const searchField = use(SettingsFieldFocus)?.key;
  const openRegistration =
    searchField === CONNECTION_FIELDS.remoteName || searchField === CONNECTION_FIELDS.knownStore;
  const registration = mode === "registered" || openRegistration;
  useLayoutEffect(() => {
    if (openRegistration) setMode("registered");
  }, [openRegistration]);
  const { ref: modeRef } = useSettingsField<HTMLButtonElement>(CONNECTION_FIELDS.mode);
  const { ref: urlRef } = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.url);
  const { ref: tokenRef } = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.token);
  const { ref: remoteNameRef } = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.remoteName);
  const { ref: knownStoreRef } = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.knownStore);

  const dirty = url.trim() !== appliedEndpoint || tokenDraft !== null;
  const canReset = dirty || !usingDefaultConnection;
  const canSubmit = registration ? Boolean(name.trim()) : dirty;
  const submitLabel = t(registration ? "settings.connection.trust" : "settings.connection.apply");
  const error = failure?.reason;
  const urlError =
    error === "invalid_url" || error === "unsupported_scheme" || error === "insecure_bearer"
      ? error
      : null;
  const tokenError = error === "invalid_token" || error === "token_required" ? error : null;
  const actionError = !urlError && !tokenError ? error : null;
  const invalidField = tokenError ? "token" : urlError ? "url" : null;

  useLayoutEffect(() => {
    if (!invalidField) return;
    const input = (invalidField === "token" ? tokenRef : urlRef).current;
    if (
      input &&
      failure?.submittedFrom === input.ownerDocument.activeElement &&
      !isConcealed(input)
    ) {
      input.focus();
    }
  }, [failure, invalidField, tokenRef, urlRef]);

  const register = () => {
    setRegistering(true);
    return trustRuntime(url, name, knownStore, tokenDraft ?? undefined).finally(() =>
      setRegistering(false),
    );
  };
  const submit = async (submittedFrom: Element | null) => {
    if (registering || !canSubmit) return;
    setFailure(null);
    const result = registration
      ? await register()
      : applyRuntimeEndpoint(url, tokenDraft ?? undefined);
    if (result.kind === "rejected") {
      setFailure({ reason: result.reason, submittedFrom });
      return;
    }
    setUrl(result.endpoint);
    setTokenDraft(null);
    setKnownStore("");
  };

  const fill = (next: ConnectionMode, endpoint: string, remoteName: string) => {
    setMode(next);
    setUrl(endpoint);
    setName(remoteName);
    setTokenDraft(null);
    setKnownStore("");
    setFailure(null);
    urlRef.current?.focus();
  };
  const startOver = (result: RuntimeEndpointChange, remoteName: string) => {
    if (result.kind === "rejected") {
      setFailure({ reason: result.reason });
    } else {
      fill("direct", result.endpoint, remoteName);
    }
  };

  const updateTokenDraft = (value: string | null) => {
    setTokenDraft(value);
    if (tokenError || urlError === "insecure_bearer" || actionError === "trust_failed") {
      setFailure(null);
    }
  };

  const tokenStoredForDraft = editingCurrentEndpoint && tokenStored;
  const tokenProblem = runtimeTokenProblem(service, tokenStored);
  const draftTokenProblem = editingCurrentEndpoint && tokenDraft === null ? tokenProblem : null;
  const tokenHint =
    tokenDraft === null
      ? tokenStoredForDraft && usingDefaultConnection
        ? "settings.connection.tokenFromApp"
        : "settings.connection.tokenHint"
      : !registration && tokenDraft === ""
        ? "settings.connection.tokenRemovalPending"
        : "settings.connection.tokenPending";

  const refresh = () => {
    setRefreshing(true);
    void runtime.status.refresh().finally(() => setRefreshing(false));
  };

  return (
    <>
      <PanelSection title={t("settings.connection.title")}>
        <RuntimeServiceStatus
          service={service}
          endpoint={appliedEndpoint}
          label={location ?? appliedEndpoint}
          refusal={runtimeRefusal(service, tokenStored)}
          refreshing={refreshing}
          onRefresh={refresh}
        />
      </PanelSection>
      <PanelSection title={t("settings.connection.configure")}>
        <form
          method="post"
          {...stylex.props(cp.form)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && isImeKey(event.nativeEvent)) event.preventDefault();
          }}
          onSubmit={(event) => {
            event.preventDefault();
            void submit(event.currentTarget.ownerDocument.activeElement);
          }}
        >
          <FormField label={t(CONNECTION_FIELDS.mode)}>
            <SegmentedControl
              disabled={registering}
              value={registration ? "registered" : "direct"}
              onValueChange={(next) => {
                setMode(next);
                setFailure(null);
              }}
              selectedRef={modeRef}
              options={[
                { value: "direct", label: t("settings.connection.direct") },
                { value: "registered", label: t("settings.connection.registerRemote") },
              ]}
            />
          </FormField>
          <LiteralField
            label={t(CONNECTION_FIELDS.url)}
            error={urlError && endpointRejectionText(urlError, t)}
            ref={urlRef}
            id="runtime-base-url"
            inputMode="url"
            value={url}
            onValueChange={(next) => {
              setUrl(next);
              if (urlError || tokenError === "token_required" || actionError === "trust_failed") {
                setFailure(null);
              }
            }}
            placeholder={defaultEndpoint}
            disabled={registering}
          />
          <FormField
            label={t(CONNECTION_FIELDS.token)}
            hint={<span aria-live="polite">{t(tokenHint)}</span>}
            error={
              tokenError
                ? endpointRejectionText(tokenError, t)
                : draftTokenProblem && t(draftTokenProblem)
            }
          >
            <SecretField
              ref={tokenRef}
              id="runtime-local-token"
              showLabel={t("common.secret.show")}
              hideLabel={t("common.secret.hide")}
              value={tokenDraft ?? ""}
              onChange={(event) => updateTokenDraft(event.currentTarget.value)}
              placeholder={
                tokenDraft === null && tokenStoredForDraft
                  ? t("settings.connection.tokenReplace")
                  : undefined
              }
              disabled={registering}
            />
          </FormField>
          {registration && (
            <FormRow>
              <LimitedTextField
                label={t(CONNECTION_FIELDS.remoteName)}
                ref={remoteNameRef}
                value={name}
                onValueChange={(next) => {
                  setName(next);
                  if (actionError === "trust_failed") setFailure(null);
                }}
                maxLength={80}
                limitLabel={t("common.textLimit")}
                disabled={registering}
              />
              <LiteralField
                label={t(CONNECTION_FIELDS.knownStore)}
                ref={knownStoreRef}
                value={knownStore}
                onValueChange={(next) => {
                  setKnownStore(next);
                  if (actionError === "trust_failed") setFailure(null);
                }}
                disabled={registering}
              />
            </FormRow>
          )}
          <FormActions
            label={submitLabel}
            feedback={
              actionError && (
                <Notice status="danger">{endpointRejectionText(actionError, t)}</Notice>
              )
            }
            auxiliaryAction={
              <>
                {canReset && (
                  <Button
                    type="button"
                    disabled={registering}
                    onClick={() => startOver(resetRuntimeEndpoint(), profile?.name ?? "")}
                    variant="ghost"
                  >
                    {t("settings.connection.reset")}
                  </Button>
                )}
                {(tokenDraft !== null || (tokenStoredForDraft && !registration)) && (
                  <Button
                    type="button"
                    disabled={registering}
                    onClick={() => updateTokenDraft(tokenDraft === null ? "" : null)}
                    variant="ghost"
                  >
                    {t(
                      tokenDraft === null
                        ? "settings.connection.clearToken"
                        : "settings.connection.discardToken",
                    )}
                  </Button>
                )}
              </>
            }
          >
            <Button
              type="submit"
              disabled={!canSubmit}
              focusableWhenDisabled
              variant="primary"
              size="md"
              isPending={registering}
              {...stylex.props(vocab.hold)}
            >
              {submitLabel}
            </Button>
          </FormActions>
        </form>
      </PanelSection>
      {profile && (
        <PanelSection title={t("settings.connection.savedTitle")}>
          <RecordHeading
            title={profile.name}
            description={<InlineLiteral>{profile.endpoint}</InlineLiteral>}
            controls={
              <>
                <Button
                  type="button"
                  disabled={registering}
                  onClick={() => fill("registered", profile.endpoint, profile.name)}
                  variant="tertiary"
                  size="sm"
                >
                  {t("settings.connection.savedRemote")}
                </Button>
                <Button
                  type="button"
                  disabled={registering}
                  onClick={() => startOver(forgetTrustedRuntime(), "")}
                  variant="ghost"
                  size="sm"
                >
                  {t("settings.connection.forgetRemote")}
                </Button>
              </>
            }
          />
          <Facts
            layout="rows"
            values={[
              [t("settings.connection.store"), <InlineLiteral>{profile.store}</InlineLiteral>],
            ]}
          />
        </PanelSection>
      )}
    </>
  );
}
