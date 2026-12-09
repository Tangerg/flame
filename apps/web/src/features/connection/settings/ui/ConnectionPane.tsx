import * as stylex from "@stylexjs/stylex";
import { use, useLayoutEffect, useState } from "react";
import { StatusDot } from "@/ui/index";
import {
  Button,
  FormActions,
  FormField,
  FormGroup,
  FormRow,
  isConcealed,
  isImeKey,
  PanelSection,
  Popover,
  vocab,
  Input,
  ToggleButtonGroup,
  ToggleButton,
} from "@flame/ui";
import { useT, type Translate, type MessageKey } from "@/lib/i18n/index";
import { useRuntime, type RuntimeEndpointRejection } from "@/features/connection/public/endpoint";
import { useRuntimeGeneration } from "@/features/connection/public/runtime";
import { runtimeLocationLabel } from "@/features/connection/public/runtimeLocation";
import {
  CONNECTION_FIELDS,
  SettingsFieldFocus,
  useSettingsField,
} from "@/features/settings/public/fieldFocus";
import {
  runtimeTokenProblem,
  useRuntimeServiceStatus,
  type RuntimeServicePhase,
} from "@/features/connection/public/serviceStatus";
import { color, face, layout, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { settingStyles as ss } from "@/ui/settings/settingStyles";
const cp = stylex.create({
  form: { display: "grid", gap: layout.fieldGap, minWidth: 0 },
  credential: { display: "grid", gap: layout.labelGap, minWidth: 0 },
  profile: { display: "grid", gap: space.s1, minWidth: 0 },
  value: { minWidth: 0, overflowWrap: "anywhere" },
  details: {
    minWidth: "min(16rem, var(--available-width))",
    maxWidth: "min(28rem, var(--available-width))",
    maxHeight: "var(--available-height)",
    overflowY: "auto",
    paddingInline: space.s3,
    paddingBlock: space.s2_5,
  },
  facts: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    columnGap: space.s3,
    rowGap: space.s1,
  },
  checks: {
    display: "flex",
    minWidth: 0,
    flexWrap: "wrap",
    columnGap: space.s2,
    color: color.warningSoftForeground,
  },
});

const STATUS_TONE: Record<RuntimeServicePhase, "ok" | "running" | "waiting" | "err"> = {
  checking: "running",
  reconnecting: "running",
  ready: "ok",
  degraded: "waiting",
  unhealthy: "err",
  unavailable: "err",
};

const STATUS_KEY: Record<RuntimeServicePhase, MessageKey> = {
  checking: "settings.connection.status.checking",
  reconnecting: "settings.connection.status.reconnecting",
  ready: "settings.connection.status.ready",
  degraded: "settings.connection.status.degraded",
  unhealthy: "settings.connection.status.unhealthy",
  unavailable: "settings.connection.status.unavailable",
};

function rejectionMessage(reason: RuntimeEndpointRejection, translate: Translate): string {
  switch (reason) {
    case "invalid_url":
      return translate("connection.error.invalidUrl");
    case "unsupported_scheme":
      return translate("connection.error.urlScheme");
    case "insecure_bearer":
      return translate("connection.error.insecureBearer");
    case "storage_failed":
      return translate("connection.error.storage");
    case "invalid_token":
      return translate("connection.error.token");
    case "token_required":
      return translate("connection.error.tokenRequired");
    case "trust_failed":
      return translate("connection.error.trust");
  }
}

function ConnectionError({ reason }: { reason: RuntimeEndpointRejection }) {
  const t = useT();
  return (
    <span
      id="runtime-connection-error"
      role="alert"
      {...stylex.props(vocab.lineTight, vocab.danger, typeStep.uiSm)}
    >
      <StatusDot tone="err" />
      <span>{rejectionMessage(reason, t)}</span>
    </span>
  );
}

function RuntimeServiceStatus({
  service,
  endpoint,
  label,
  tokenProblem,
  refreshing,
  onRefresh,
}: {
  service: ReturnType<typeof useRuntimeServiceStatus>;
  endpoint: string;
  label: string;
  tokenProblem: ReturnType<typeof runtimeTokenProblem>;
  refreshing: boolean;
  onRefresh(): void;
}) {
  const t = useT();
  const { observation, failure, phase } = service;
  const detailsLabel = t("settings.connection.status.details");
  const addressLabel = t("settings.connection.status.address");
  const status =
    tokenProblem ??
    (failure?.reason === "timeout" ? "settings.connection.status.timeout" : STATUS_KEY[phase]);
  const unhealthyChecks = Object.entries(observation?.checks ?? {}).filter(
    ([, health]) => health !== "ready",
  );
  return (
    <div {...stylex.props(ss.split)}>
      <div {...stylex.props(ss.lineWrap)}>
        <bdi {...stylex.props(cp.value, typeStep.uiMd)}>{label}</bdi>
        <div {...stylex.props(vocab.line, vocab.muted, typeStep.uiSm)}>
          <StatusDot tone={STATUS_TONE[phase]} />
          <span id="runtime-connection-status" aria-live="polite">
            {t(status)}
          </span>
        </div>
      </div>
      <div {...stylex.props(ss.lineWrap)}>
        <Popover>
          <Button type="button" variant="ghost" size="sm">
            {detailsLabel}
          </Button>
          <Popover.Content
            placement="bottom end"
            aria-label={detailsLabel}
            className={stylex.props(cp.details).className}
          >
            <Popover.Dialog>
              <dl {...stylex.props(cp.facts, typeStep.uiSm)}>
                <dt {...stylex.props(vocab.faint)}>{addressLabel}</dt>
                <dd {...stylex.props(cp.value, vocab.muted, face.mono)}>
                  <bdi dir="ltr">{endpoint}</bdi>
                </dd>
                {observation && (
                  <>
                    <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.server")}</dt>
                    <dd {...stylex.props(cp.value, vocab.muted, face.mono)}>
                      {observation.server.name} {observation.server.version}
                    </dd>
                    <dt {...stylex.props(vocab.faint)}>
                      {t("settings.connection.status.protocol")}
                    </dt>
                    <dd {...stylex.props(cp.value, vocab.muted, face.mono)}>
                      {observation.protocolVersion}
                    </dd>
                  </>
                )}
                {unhealthyChecks.length > 0 && (
                  <>
                    <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.checks")}</dt>
                    <dd {...stylex.props(cp.checks, cp.value, face.mono)}>
                      {unhealthyChecks.map(([name, health]) => (
                        <span key={name}>
                          {name} <span {...stylex.props(vocab.faint)}>{t(STATUS_KEY[health])}</span>
                        </span>
                      ))}
                    </dd>
                  </>
                )}
                {failure?.reason === "failed" && (
                  <>
                    <dt {...stylex.props(vocab.faint)}>
                      {t("settings.connection.status.diagnostic")}
                    </dt>
                    <dd {...stylex.props(cp.value, vocab.muted)}>{failure.detail}</dd>
                  </>
                )}
              </dl>
            </Popover.Dialog>
          </Popover.Content>
        </Popover>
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
      </div>
    </div>
  );
}

type ConnectionMode = "direct" | "registered";

interface ConnectionFailure {
  reason: RuntimeEndpointRejection;
  submittedFrom?: Element | null;
}

export function ConnectionPane() {
  const runtime = useRuntime();
  const {
    applyRuntimeEndpoint,
    currentRuntimeEndpoint,
    matchesCurrentRuntimeEndpoint,
    resetRuntimeEndpoint,
    defaultRuntimeEndpoint,
    usesDefaultRuntimeConnection,
    hasRuntimeAccessToken,
    trustedRuntime,
    trustRuntime,
    forgetTrustedRuntime,
  } = runtime.endpoint;
  const t = useT();
  const appliedEndpoint = currentRuntimeEndpoint();
  const generation = useRuntimeGeneration();
  const appliedLabel =
    generation?.endpoint === appliedEndpoint
      ? runtimeLocationLabel(runtime, generation, t)
      : appliedEndpoint;
  const defaultEndpoint = defaultRuntimeEndpoint();
  const usingDefaultConnection = usesDefaultRuntimeConnection();
  const profile = trustedRuntime();
  const service = useRuntimeServiceStatus();
  const [mode, setMode] = useState<ConnectionMode>("direct");
  const [url, setUrl] = useState(appliedEndpoint);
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
  const modeField = useSettingsField<HTMLButtonElement>(CONNECTION_FIELDS.mode);
  const urlField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.url);
  const tokenField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.token);
  const remoteNameField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.remoteName);
  const knownStoreField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.knownStore);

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
  const invalidField = tokenError ? tokenField.ref : urlError ? urlField.ref : null;

  useLayoutEffect(() => {
    const input = invalidField?.current;
    if (
      input &&
      failure?.submittedFrom === input.ownerDocument.activeElement &&
      !isConcealed(input)
    )
      input.focus();
  }, [failure, invalidField]);

  const submit = async (submittedFrom: Element | null) => {
    if (registering || !canSubmit) return;
    setFailure(null);
    if (registration) setRegistering(true);
    try {
      const result = registration
        ? await trustRuntime(url, name, knownStore, tokenDraft ?? undefined)
        : applyRuntimeEndpoint(url, tokenDraft ?? undefined);
      if (result.kind === "rejected") {
        setFailure({ reason: result.reason, submittedFrom });
        return;
      }
      setUrl(result.endpoint);
      setTokenDraft(null);
      setKnownStore("");
    } finally {
      if (registration) setRegistering(false);
    }
  };

  const reset = () => {
    const result = resetRuntimeEndpoint();
    if (result.kind === "rejected") {
      setFailure({ reason: result.reason });
      return;
    }
    setUrl(result.endpoint);
    setTokenDraft(null);
    setName(profile?.name ?? "");
    setKnownStore("");
    setFailure(null);
    setMode("direct");
  };

  const forget = () => {
    const result = forgetTrustedRuntime();
    if (result.kind === "rejected") {
      setFailure({ reason: result.reason });
      return;
    }
    setUrl(result.endpoint);
    setTokenDraft(null);
    setName("");
    setKnownStore("");
    setFailure(null);
    setMode("direct");
    urlField.ref.current?.focus();
  };

  const updateTokenDraft = (value: string | null) => {
    setTokenDraft(value);
    if (tokenError || urlError === "insecure_bearer" || actionError === "trust_failed")
      setFailure(null);
  };

  const tokenStored = hasRuntimeAccessToken();
  const editingCurrentEndpoint = matchesCurrentRuntimeEndpoint(url);
  const tokenStoredForDraft = editingCurrentEndpoint && tokenStored;
  const tokenProblem = runtimeTokenProblem(service, tokenStored);
  const draftTokenProblem = editingCurrentEndpoint && tokenDraft === null ? tokenProblem : null;
  const tokenRejected = tokenStoredForDraft && draftTokenProblem !== null;
  const tokenHint =
    tokenDraft === null
      ? tokenStoredForDraft && usingDefaultConnection
        ? "settings.connection.tokenFromApp"
        : "settings.connection.tokenHint"
      : !registration && tokenDraft === ""
        ? "settings.connection.tokenRemovalPending"
        : "settings.connection.tokenPending";

  const refresh = async () => {
    setRefreshing(true);
    try {
      await runtime.status.refresh();
    } finally {
      setRefreshing(false);
    }
  };

  return (
    <>
      <PanelSection title={t("settings.connection.title")}>
        <RuntimeServiceStatus
          service={service}
          endpoint={appliedEndpoint}
          label={appliedLabel}
          tokenProblem={tokenProblem}
          refreshing={refreshing}
          onRefresh={() => void refresh()}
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
          <FormGroup label={modeField.label}>
            <ToggleButtonGroup
              disabled={registering}
              isDetached
              className={stylex.props(ss.segmented).className}
              disallowEmptySelection
              value={[registration ? "registered" : "direct"]}
              onValueChange={([value]) => {
                if (value === undefined) return;
                setMode(value);
                setFailure(null);
              }}
            >
              <ToggleButton value="direct" ref={registration ? undefined : modeField.ref}>
                {t("settings.connection.direct")}
              </ToggleButton>
              <ToggleButton value="registered" ref={registration ? modeField.ref : undefined}>
                {t("settings.connection.registerRemote")}
              </ToggleButton>
            </ToggleButtonGroup>
          </FormGroup>
          <FormField label={urlField.label}>
            <Input
              ref={urlField.ref}
              id="runtime-base-url"
              type="text"
              inputMode="url"
              aria-label={urlField.label}
              value={url}
              onChange={(event) => {
                setUrl(event.currentTarget.value);
                if (urlError || tokenError === "token_required" || actionError === "trust_failed")
                  setFailure(null);
              }}
              aria-describedby={urlError ? "runtime-connection-error" : undefined}
              placeholder={defaultEndpoint}
              aria-invalid={urlError !== null || undefined}
              readOnly={registering}
              aria-disabled={registering || undefined}
              spellCheck={false}
              autoCorrect="off"
              autoCapitalize="none"
              {...stylex.props(vocab.mono)}
            />
            {urlError && <ConnectionError reason={urlError} />}
          </FormField>
          <div {...stylex.props(cp.credential)}>
            <FormField label={tokenField.label}>
              <Input
                ref={tokenField.ref}
                id="runtime-local-token"
                type="password"
                autoComplete="off"
                aria-label={tokenField.label}
                aria-describedby={[
                  "runtime-token-hint",
                  draftTokenProblem ? "runtime-connection-status" : null,
                  tokenError ? "runtime-connection-error" : null,
                ]
                  .filter(Boolean)
                  .join(" ")}
                value={tokenDraft ?? ""}
                onChange={(event) => updateTokenDraft(event.currentTarget.value)}
                placeholder={
                  tokenDraft === null && tokenStoredForDraft
                    ? t("settings.connection.tokenReplace")
                    : undefined
                }
                spellCheck={false}
                aria-invalid={tokenError !== null || tokenRejected || undefined}
                readOnly={registering}
                aria-disabled={registering || undefined}
              />
              {tokenError && <ConnectionError reason={tokenError} />}
            </FormField>
            <p
              id="runtime-token-hint"
              aria-live="polite"
              {...stylex.props(vocab.muted, typeStep.uiSm)}
            >
              {t(tokenHint)}
            </p>
          </div>
          {registration && (
            <FormRow>
              <FormField label={remoteNameField.label}>
                <Input
                  ref={remoteNameField.ref}
                  value={name}
                  onChange={(event) => {
                    setName(event.currentTarget.value);
                    if (actionError === "trust_failed") setFailure(null);
                  }}
                  maxLength={80}
                  readOnly={registering}
                  aria-disabled={registering || undefined}
                />
              </FormField>
              <FormField label={knownStoreField.label}>
                <Input
                  ref={knownStoreField.ref}
                  value={knownStore}
                  onChange={(event) => {
                    setKnownStore(event.currentTarget.value);
                    if (actionError === "trust_failed") setFailure(null);
                  }}
                  readOnly={registering}
                  aria-disabled={registering || undefined}
                  spellCheck={false}
                  autoCorrect="off"
                  autoCapitalize="none"
                  {...stylex.props(vocab.mono)}
                />
              </FormField>
            </FormRow>
          )}
          <FormActions
            label={submitLabel}
            feedback={actionError && <ConnectionError reason={actionError} />}
            auxiliaryAction={
              <>
                <Button
                  type="button"
                  disabled={!canReset || registering}
                  focusableWhenDisabled
                  onClick={reset}
                  variant="ghost"
                  size="md"
                  {...stylex.props(vocab.hold)}
                >
                  {t("settings.connection.reset")}
                </Button>
                {!registration && (
                  <Button
                    type="button"
                    disabled={
                      registering || tokenDraft === "" || (!tokenDraft && !tokenStoredForDraft)
                    }
                    focusableWhenDisabled
                    onClick={() => updateTokenDraft("")}
                    variant="ghost"
                    {...stylex.props(vocab.hold)}
                  >
                    {t("settings.connection.clearToken")}
                  </Button>
                )}
                {tokenDraft !== null && (
                  <Button
                    type="button"
                    disabled={registering}
                    onClick={() => {
                      updateTokenDraft(null);
                      tokenField.ref.current?.focus();
                    }}
                    variant="ghost"
                    {...stylex.props(vocab.hold)}
                  >
                    {t("settings.connection.discardToken")}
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
          <div {...stylex.props(ss.split)}>
            <div {...stylex.props(cp.profile)}>
              <span {...stylex.props(cp.value, typeStep.uiMd)}>{profile.name}</span>
              <bdi dir="ltr" {...stylex.props(cp.value, vocab.muted, face.mono, typeStep.uiSm)}>
                {profile.endpoint}
              </bdi>
            </div>
            <div {...stylex.props(ss.lineWrap)}>
              <Button
                type="button"
                disabled={registering}
                onClick={() => {
                  setUrl(profile.endpoint);
                  setName(profile.name);
                  setTokenDraft(null);
                  setKnownStore("");
                  setFailure(null);
                  setMode("registered");
                  urlField.ref.current?.focus();
                }}
                variant="tertiary"
                size="sm"
              >
                {t("settings.connection.savedRemote")}
              </Button>
              <Button
                type="button"
                disabled={registering}
                onClick={forget}
                variant="ghost"
                size="sm"
              >
                {t("settings.connection.forgetRemote")}
              </Button>
            </div>
          </div>
          <dl {...stylex.props(cp.facts, typeStep.uiSm)}>
            <dt {...stylex.props(vocab.faint)}>{t("settings.connection.store")}</dt>
            <dd {...stylex.props(cp.value, vocab.muted, face.mono)}>{profile.store}</dd>
          </dl>
        </PanelSection>
      )}
    </>
  );
}
