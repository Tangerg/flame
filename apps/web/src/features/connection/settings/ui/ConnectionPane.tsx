import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { StatusDot } from "@/ui/index";
import {
  Button,
  FormActions,
  FormField,
  isImeKey,
  PanelSection,
  TextField,
  vocab,
} from "@flame/ui";
import { useT, type Translate, type MessageKey } from "@/lib/i18n/index";
import { useRuntime, type RuntimeEndpointRejection } from "@/features/connection/public/endpoint";
import {
  RUNTIME_TOKEN_FIELD,
  RUNTIME_URL_FIELD,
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
  notes: { display: "grid", minWidth: 0 },
  pending: { margin: 0, marginBottom: { default: space.s1, ":empty": 0 } },
  // The fill hangs like the fields above, so its text starts on the labels' edge.
  status: {
    marginTop: space.s1,
    marginInlineStart: `calc(-1 * ${space.s3})`,
    borderRadius: radius.card,
    backgroundColor: surface.sunken,
    paddingInline: space.s3,
    paddingBlock: space.s2_5,
  },
  facts: {
    marginTop: space.s2,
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
  tokenProblem,
  refreshing,
  onRefresh,
}: {
  service: ReturnType<typeof useRuntimeServiceStatus>;
  tokenProblem: ReturnType<typeof runtimeTokenProblem>;
  refreshing: boolean;
  onRefresh(): void;
}) {
  const t = useT();
  const unhealthyChecks = Object.entries(service.observation?.checks ?? {}).filter(
    ([, health]) => health !== "ready",
  );
  return (
    <div {...stylex.props(cp.status)}>
      <div {...stylex.props(ss.split)} aria-live="polite">
        <div {...stylex.props(vocab.line, vocab.min, vocab.muted, typeStep.uiMd)}>
          <StatusDot tone={STATUS_TONE[service.phase]} />
          <span id="runtime-connection-status">{t(tokenProblem ?? STATUS_KEY[service.phase])}</span>
        </div>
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
      {service.observation ? (
        <dl {...stylex.props(cp.facts, typeStep.uiSm)}>
          <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.server")}</dt>
          <dd {...stylex.props(vocab.truncate, vocab.muted, face.mono)}>
            {service.observation.server.name} {service.observation.server.version}
          </dd>
          <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.protocol")}</dt>
          <dd {...stylex.props(vocab.truncate, vocab.muted, face.mono)}>
            {service.observation.protocolVersion}
          </dd>
          {unhealthyChecks.length > 0 ? (
            <>
              <dt {...stylex.props(vocab.faint)}>{t("settings.connection.status.checks")}</dt>
              <dd {...stylex.props(cp.checks, face.mono)}>
                {unhealthyChecks.map(([name, health]) => (
                  <span key={name}>
                    {name} <span {...stylex.props(vocab.faint)}>{t(STATUS_KEY[health])}</span>
                  </span>
                ))}
              </dd>
            </>
          ) : null}
        </dl>
      ) : null}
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

export function ConnectionPane() {
  const runtime = useRuntime();
  const {
    applyRuntimeEndpoint,
    currentRuntimeEndpoint,
    resetRuntimeEndpoint,
    defaultRuntimeEndpoint,
    usesDefaultRuntimeConnection,
    hasRuntimeAccessToken,
    trustedRuntime,
    trustRuntime,
    forgetTrustedRuntime,
  } = runtime.endpoint;
  const t = useT();
  const initial = currentRuntimeEndpoint();
  const defaultEndpoint = defaultRuntimeEndpoint();
  const service = useRuntimeServiceStatus();
  const [url, setUrl] = useState(initial);
  // null keeps the stored token; a string, even empty, replaces it on apply.
  const [tokenDraft, setTokenDraft] = useState<string | null>(null);
  const [error, setError] = useState<RuntimeEndpointRejection | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const urlField = useSettingsField<HTMLInputElement>(RUNTIME_URL_FIELD);
  const tokenField = useSettingsField<HTMLInputElement>(RUNTIME_TOKEN_FIELD);
  const profile = trustedRuntime();
  const [name, setName] = useState(profile?.name ?? "");
  const [knownStore, setKnownStore] = useState("");
  const [registering, setRegistering] = useState(false);
  const register = async () => {
    setRegistering(true);
    try {
      const result = await trustRuntime(url, name, knownStore, tokenDraft ?? undefined);
      if (result.kind === "rejected") {
        setError(result.reason);
      } else {
        setUrl(result.endpoint);
        setTokenDraft(null);
        setKnownStore("");
        setError(null);
      }
    } finally {
      setRegistering(false);
    }
  };
  const forget = () => {
    const result = forgetTrustedRuntime();
    if (result.kind === "rejected") {
      setError(result.reason);
    } else {
      setUrl(result.endpoint);
      setTokenDraft(null);
      setName("");
      setError(null);
    }
  };

  const trimmed = url.trim();
  const dirty = trimmed !== initial.trim() || tokenDraft !== null;
  const canReset = dirty || !usesDefaultRuntimeConnection();
  const urlError =
    error === "invalid_url" || error === "unsupported_scheme" || error === "insecure_bearer"
      ? error
      : null;
  const tokenError = error === "invalid_token";

  const apply = () => {
    const result = applyRuntimeEndpoint(url, tokenDraft ?? undefined);
    if (result.kind === "rejected") {
      setError(result.reason);
      return;
    }
    setUrl(result.endpoint);
    setError(null);
    setTokenDraft(null);
  };

  const reset = () => {
    const result = resetRuntimeEndpoint();
    if (result.kind === "rejected") {
      setError(result.reason);
      return;
    }
    setUrl(result.endpoint);
    setTokenDraft(null);
    setError(null);
  };

  const updateTokenDraft = (value: string | null) => {
    setTokenDraft(value);
    if (tokenError || (value === "" && urlError === "insecure_bearer")) setError(null);
  };

  const discardToken = () => {
    updateTokenDraft(null);
    tokenField.ref.current?.focus();
  };

  const tokenStored = hasRuntimeAccessToken();
  const tokenProblem = runtimeTokenProblem(service, tokenStored);
  const tokenRejected = tokenStored && tokenProblem !== null && tokenDraft === null;

  const refresh = async () => {
    setRefreshing(true);
    try {
      await runtime.status.refresh();
    } finally {
      setRefreshing(false);
    }
  };

  return (
    <PanelSection title={t("settings.connection.title")}>
      <div {...stylex.props(cp.form)}>
        <form
          method="post"
          {...stylex.props(cp.form)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && isImeKey(event.nativeEvent)) event.preventDefault();
          }}
          onSubmit={(event) => {
            event.preventDefault();
            if (dirty) apply();
          }}
        >
          <FormField label={urlField.label}>
            <TextField
              ref={urlField.ref}
              font="mono"
              id="runtime-base-url"
              type="text"
              invalid={urlError !== null}
              aria-label={urlField.label}
              value={url}
              onChange={(event) => {
                setUrl(event.currentTarget.value);
                if (urlError) setError(null);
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
              invalid={tokenError || tokenRejected}
              aria-describedby={[
                "runtime-token-state",
                "runtime-token-hint",
                tokenProblem ? "runtime-connection-status" : null,
                tokenError ? "runtime-connection-error" : null,
              ]
                .filter(Boolean)
                .join(" ")}
              value={tokenDraft ?? ""}
              onChange={(event) => updateTokenDraft(event.currentTarget.value)}
              // The masked field cannot show a stored token; its placeholder says one exists.
              placeholder={
                tokenDraft === null && tokenStored
                  ? t("settings.connection.tokenReplace")
                  : undefined
              }
              spellCheck={false}
            />
            {tokenError && <ConnectionError reason="invalid_token" />}
          </FormField>
          <div {...stylex.props(cp.notes)}>
            {/* Stays mounted so a pending change is announced; empty, it takes no space. */}
            <p
              id="runtime-token-state"
              aria-live="polite"
              {...stylex.props(vocab.muted, typeStep.uiSm, cp.pending)}
            >
              {tokenDraft !== null && t("settings.connection.tokenPending")}
            </p>
            <p id="runtime-token-hint" {...stylex.props(vocab.muted, typeStep.uiSm)}>
              {t("settings.connection.tokenHint")}
            </p>
          </div>
          <FormActions
            label={t("settings.connection.apply")}
            auxiliaryAction={
              <>
                <Button
                  type="button"
                  variant="ghost"
                  size="md"
                  disabled={!canReset}
                  focusableWhenDisabled
                  onClick={reset}
                  styles={vocab.hold}
                >
                  {t("settings.connection.reset")}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  disabled={!tokenDraft && !hasRuntimeAccessToken()}
                  focusableWhenDisabled
                  onClick={() => updateTokenDraft("")}
                  styles={vocab.hold}
                >
                  {t("settings.connection.clearToken")}
                </Button>
                {tokenDraft !== null && (
                  <Button type="button" variant="ghost" onClick={discardToken} styles={vocab.hold}>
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
              disabled={!dirty}
              focusableWhenDisabled
              styles={vocab.hold}
            >
              {t("settings.connection.apply")}
            </Button>
          </FormActions>
        </form>
        <FormField label={t("settings.connection.remoteName")}>
          <TextField
            value={name}
            onChange={(event) => setName(event.target.value)}
            maxLength={80}
          />
        </FormField>
        <FormField label={t("settings.connection.knownStore")}>
          <TextField
            font="mono"
            value={knownStore}
            onChange={(event) => setKnownStore(event.target.value)}
          />
        </FormField>
        <FormActions label={t("settings.connection.trust")}>
          <Button
            type="button"
            disabled={registering || !name.trim()}
            onClick={() => void register()}
          >
            {t("settings.connection.trust")}
          </Button>
          {profile && (
            <>
              <Button
                type="button"
                variant="ghost"
                disabled={registering}
                onClick={() => {
                  setUrl(profile.endpoint);
                  setName(profile.name);
                  setTokenDraft(null);
                  setError(null);
                }}
              >
                {t("settings.connection.savedRemote", { name: profile.name })}
              </Button>
              <Button type="button" variant="ghost" disabled={registering} onClick={forget}>
                {t("settings.connection.forgetRemote")}
              </Button>
            </>
          )}
        </FormActions>
        {profile && (
          <FormField label={t("settings.connection.store")}>
            <TextField font="mono" value={profile.store} readOnly />
          </FormField>
        )}
        {error && !urlError && !tokenError && <ConnectionError reason={error} />}
        <RuntimeServiceStatus
          service={service}
          tokenProblem={tokenProblem}
          refreshing={refreshing}
          onRefresh={() => void refresh()}
        />
      </div>
    </PanelSection>
  );
}
