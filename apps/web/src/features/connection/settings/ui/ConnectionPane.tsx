import * as stylex from "@stylexjs/stylex";
import { use, useLayoutEffect, useState } from "react";
import { StatusDot } from "@/ui/index";
import {
  Button,
  FormActions,
  FormField,
  FormRow,
  isConcealed,
  isImeKey,
  PanelSection,
  Popover,
  Segmented,
  TextField,
  vocab,
} from "@flame/ui";
import { useT, type Translate, type MessageKey } from "@/lib/i18n/index";
import { useRuntime, type RuntimeEndpointRejection } from "@/features/connection/public/endpoint";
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
import {
  color,
  face,
  layout,
  radius,
  space,
  surface,
  type as typeStep,
} from "@flame/ui/tokens.stylex";
import { settingStyles as ss } from "@/ui/settings/settingStyles";
const cp = stylex.create({
  form: { display: "grid", gap: layout.fieldGap, minWidth: 0 },
  // The fill hangs like the fields above, so its text starts on the labels' edge.
  status: {
    marginInlineStart: `calc(-1 * ${space.s3})`,
    borderRadius: radius.card,
    backgroundColor: surface.sunken,
    paddingInline: space.s3,
    paddingBlock: space.s2_5,
  },
  summary: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    columnGap: layout.contentGap,
    rowGap: space.s1,
    minWidth: 0,
  },
  profile: { display: "grid", gap: space.s1, minWidth: 0 },
  address: {
    display: "flex",
    flexWrap: "wrap",
    columnGap: space.s2,
    rowGap: space.s0_5,
    minWidth: 0,
  },
  value: { minWidth: 0, overflowWrap: "anywhere" },
  details: {
    minWidth: "min(16rem, var(--available-width))",
    paddingInline: space.s3,
    paddingBlock: space.s2_5,
  },
  facts: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    columnGap: space.s3,
    rowGap: space.s1,
  },
  warnings: { marginTop: space.s2 },
  checks: {
    display: "flex",
    minWidth: 0,
    flexWrap: "wrap",
    columnGap: space.s2,
    color: color.warning,
  },
  detail: { marginTop: space.s2, overflowWrap: "break-word", color: color.negative },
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
      {...stylex.props(vocab.lineTight, vocab.negative, typeStep.uiSm)}
    >
      <StatusDot tone="err" />
      <span>{rejectionMessage(reason, t)}</span>
    </span>
  );
}

function RuntimeServiceStatus({
  service,
  endpoint,
  tokenProblem,
  refreshing,
  onRefresh,
}: {
  service: ReturnType<typeof useRuntimeServiceStatus>;
  endpoint: string;
  tokenProblem: ReturnType<typeof runtimeTokenProblem>;
  refreshing: boolean;
  onRefresh(): void;
}) {
  const t = useT();
  const observation = service.observation;
  const detailsLabel = t("settings.connection.status.details");
  const unhealthyChecks = Object.entries(observation?.checks ?? {}).filter(
    ([, health]) => health !== "ready",
  );
  return (
    <div {...stylex.props(cp.status)}>
      <div {...stylex.props(ss.split)}>
        <div {...stylex.props(cp.summary)}>
          <div {...stylex.props(vocab.line, vocab.min, vocab.muted, typeStep.uiMd)}>
            <StatusDot tone={STATUS_TONE[service.phase]} />
            <span id="runtime-connection-status" aria-live="polite">
              {t(tokenProblem ?? STATUS_KEY[service.phase])}
            </span>
          </div>
          <div {...stylex.props(cp.address, typeStep.uiSm)}>
            <span {...stylex.props(vocab.faint)}>{t("settings.connection.status.address")}</span>
            <bdi dir="ltr" {...stylex.props(cp.value, vocab.muted, face.mono)}>
              {endpoint}
            </bdi>
          </div>
        </div>
        <div {...stylex.props(ss.lineWrap)}>
          {observation && (
            <Popover.Root>
              <Popover.Trigger render={<Button type="button" variant="ghost" size="sm" />}>
                {detailsLabel}
              </Popover.Trigger>
              <Popover.Content
                aria-label={detailsLabel}
                align="end"
                sideOffset={8}
                className={stylex.props(cp.details).className}
              >
                <dl {...stylex.props(cp.facts, typeStep.uiSm)}>
                  <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.server")}</dt>
                  <dd {...stylex.props(cp.value, vocab.muted, face.mono)}>
                    {observation.server.name} {observation.server.version}
                  </dd>
                  <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.protocol")}</dt>
                  <dd {...stylex.props(cp.value, vocab.muted, face.mono)}>
                    {observation.protocolVersion}
                  </dd>
                </dl>
              </Popover.Content>
            </Popover.Root>
          )}
          <Button
            type="button"
            variant="soft"
            size="sm"
            pending={refreshing}
            disabled={service.phase === "checking" || service.phase === "reconnecting"}
            onClick={onRefresh}
          >
            {t("settings.connection.status.refresh")}
          </Button>
        </div>
      </div>
      {unhealthyChecks.length > 0 && (
        <dl {...stylex.props(cp.facts, cp.warnings, typeStep.uiSm)}>
          <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.checks")}</dt>
          <dd {...stylex.props(cp.checks, face.mono)}>
            {unhealthyChecks.map(([name, health]) => (
              <span key={name}>
                {name} <span {...stylex.props(vocab.faint)}>{t(STATUS_KEY[health])}</span>
              </span>
            ))}
          </dd>
        </dl>
      )}
      {service.failure && service.failure.reason !== "unauthenticated" ? (
        <p {...stylex.props(cp.detail, typeStep.uiSm)}>
          {service.failure.reason === "timeout"
            ? t("settings.connection.status.timeout")
            : service.failure.detail}
        </p>
      ) : null}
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
  const defaultEndpoint = defaultRuntimeEndpoint();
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
  const urlField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.url);
  const tokenField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.token);
  const remoteNameField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.remoteName);
  const knownStoreField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.knownStore);

  const dirty = url.trim() !== appliedEndpoint || tokenDraft !== null;
  const canReset = dirty || !usesDefaultRuntimeConnection();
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
      ? "settings.connection.tokenHint"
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
          tokenProblem={tokenProblem}
          refreshing={refreshing}
          onRefresh={() => void refresh()}
        />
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
          <div {...stylex.props(ss.split)}>
            <span {...stylex.props(vocab.muted, typeStep.uiSm)}>
              {t("settings.connection.mode")}
            </span>
            <Segmented<ConnectionMode>
              ariaLabel={t("settings.connection.mode")}
              value={registration ? "registered" : "direct"}
              options={[
                { value: "direct", label: t("settings.connection.direct") },
                { value: "registered", label: t("settings.connection.remoteTitle") },
              ]}
              disabled={registering}
              onChange={(value) => {
                setMode(value);
                setFailure(null);
              }}
            />
          </div>
          <FormField label={urlField.label}>
            <TextField
              ref={urlField.ref}
              font="mono"
              id="runtime-base-url"
              type="text"
              inputMode="url"
              invalid={urlError !== null}
              aria-label={urlField.label}
              value={url}
              pending={registering}
              onChange={(event) => {
                setUrl(event.currentTarget.value);
                if (urlError || tokenError === "token_required" || actionError === "trust_failed")
                  setFailure(null);
              }}
              aria-describedby={urlError ? "runtime-connection-error" : undefined}
              placeholder={defaultEndpoint}
            />
            {urlError && <ConnectionError reason={urlError} />}
          </FormField>
          <FormField label={tokenField.label}>
            <TextField
              ref={tokenField.ref}
              id="runtime-local-token"
              type="password"
              autoComplete="off"
              aria-label={tokenField.label}
              invalid={tokenError !== null || tokenRejected}
              aria-describedby={[
                "runtime-token-hint",
                draftTokenProblem ? "runtime-connection-status" : null,
                tokenError ? "runtime-connection-error" : null,
              ]
                .filter(Boolean)
                .join(" ")}
              value={tokenDraft ?? ""}
              pending={registering}
              onChange={(event) => updateTokenDraft(event.currentTarget.value)}
              placeholder={
                tokenDraft === null && tokenStoredForDraft
                  ? t("settings.connection.tokenReplace")
                  : undefined
              }
              spellCheck={false}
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
          {registration && (
            <FormRow>
              <FormField label={remoteNameField.label}>
                <TextField
                  ref={remoteNameField.ref}
                  value={name}
                  onChange={(event) => {
                    setName(event.currentTarget.value);
                    if (actionError === "trust_failed") setFailure(null);
                  }}
                  pending={registering}
                  maxLength={80}
                />
              </FormField>
              <FormField label={knownStoreField.label}>
                <TextField
                  ref={knownStoreField.ref}
                  font="mono"
                  value={knownStore}
                  onChange={(event) => {
                    setKnownStore(event.currentTarget.value);
                    if (actionError === "trust_failed") setFailure(null);
                  }}
                  pending={registering}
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
                  variant="ghost"
                  size="md"
                  disabled={!canReset || registering}
                  focusableWhenDisabled
                  onClick={reset}
                  styles={vocab.hold}
                >
                  {t("settings.connection.reset")}
                </Button>
                {!registration && (
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={
                      registering || tokenDraft === "" || (!tokenDraft && !tokenStoredForDraft)
                    }
                    focusableWhenDisabled
                    onClick={() => updateTokenDraft("")}
                    styles={vocab.hold}
                  >
                    {t("settings.connection.clearToken")}
                  </Button>
                )}
                {tokenDraft !== null && (
                  <Button
                    type="button"
                    variant="ghost"
                    disabled={registering}
                    onClick={() => {
                      updateTokenDraft(null);
                      tokenField.ref.current?.focus();
                    }}
                    styles={vocab.hold}
                  >
                    {t("settings.connection.discardToken")}
                  </Button>
                )}
              </>
            }
          >
            <Button
              type="submit"
              variant="primary"
              size="md"
              disabled={!canSubmit}
              pending={registering}
              focusableWhenDisabled
              styles={vocab.hold}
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
                variant="soft"
                size="sm"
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
              >
                {t("settings.connection.savedRemote")}
              </Button>
              <Button type="button" size="sm" disabled={registering} onClick={forget}>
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
