import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useState } from "react";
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
  TextField,
  vocab,
} from "@flame/ui";
import { useT, type Translate, type MessageKey } from "@/lib/i18n/index";
import { useRuntime, type RuntimeEndpointRejection } from "@/features/connection/public/endpoint";
import {
  CONNECTION_FIELDS,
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
    marginInlineStart: `calc(-1 * ${space.s3})`,
    borderRadius: radius.card,
    backgroundColor: surface.sunken,
    paddingInline: space.s3,
    paddingBlock: space.s2_5,
  },
  summary: { display: "grid", gap: space.s1, minWidth: 0 },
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

interface ConnectionFailure {
  reason: RuntimeEndpointRejection;
  section: "endpoint" | "registration";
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
  const service = useRuntimeServiceStatus();
  const [url, setUrl] = useState(appliedEndpoint);
  // null keeps the stored token; a string, even empty, replaces it on apply.
  const [tokenDraft, setTokenDraft] = useState<string | null>(null);
  const [failure, setFailure] = useState<ConnectionFailure | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const urlField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.url);
  const tokenField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.token);
  const remoteNameField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.remoteName);
  const knownStoreField = useSettingsField<HTMLInputElement>(CONNECTION_FIELDS.knownStore);
  const profile = trustedRuntime();
  const [name, setName] = useState(profile?.name ?? "");
  const [knownStore, setKnownStore] = useState("");
  const [registering, setRegistering] = useState(false);
  const register = async () => {
    const submittedFrom = remoteNameField.ref.current?.ownerDocument.activeElement;
    setRegistering(true);
    try {
      const result = await trustRuntime(url, name, knownStore, tokenDraft ?? undefined);
      if (result.kind === "rejected") {
        setFailure({ reason: result.reason, section: "registration", submittedFrom });
      } else {
        setUrl(result.endpoint);
        setTokenDraft(null);
        setKnownStore("");
        setFailure(null);
      }
    } finally {
      setRegistering(false);
    }
  };
  const forget = () => {
    const result = forgetTrustedRuntime();
    if (result.kind === "rejected") {
      setFailure({ reason: result.reason, section: "registration" });
    } else {
      setUrl(result.endpoint);
      setTokenDraft(null);
      setName("");
      setFailure(null);
    }
  };

  const trimmed = url.trim();
  const dirty = trimmed !== appliedEndpoint || tokenDraft !== null;
  const canReset = dirty || !usesDefaultRuntimeConnection();
  const error = failure?.reason;
  const urlError =
    error === "invalid_url" || error === "unsupported_scheme" || error === "insecure_bearer"
      ? error
      : null;
  const tokenError = error === "invalid_token";
  const actionError = !urlError && !tokenError ? error : null;
  const invalidField = tokenError ? tokenField.ref : urlError ? urlField.ref : null;

  useLayoutEffect(() => {
    const input = invalidField?.current;
    if (input && failure?.submittedFrom === input.ownerDocument.activeElement && !isConcealed(input))
      input.focus();
  }, [failure, invalidField]);

  const apply = (submittedFrom: Element | null) => {
    const result = applyRuntimeEndpoint(url, tokenDraft ?? undefined);
    if (result.kind === "rejected") {
      setFailure({ reason: result.reason, section: "endpoint", submittedFrom });
      return;
    }
    setUrl(result.endpoint);
    setFailure(null);
    setTokenDraft(null);
  };

  const reset = () => {
    const result = resetRuntimeEndpoint();
    if (result.kind === "rejected") {
      setFailure({ reason: result.reason, section: "endpoint" });
      return;
    }
    setUrl(result.endpoint);
    setTokenDraft(null);
    setFailure(null);
  };

  const updateTokenDraft = (value: string | null) => {
    setTokenDraft(value);
    if (tokenError || (value === "" && urlError === "insecure_bearer")) setFailure(null);
  };

  const discardToken = () => {
    updateTokenDraft(null);
    tokenField.ref.current?.focus();
  };

  const tokenStored = hasRuntimeAccessToken();
  const editingCurrentEndpoint = matchesCurrentRuntimeEndpoint(url);
  const tokenStoredForDraft = editingCurrentEndpoint && tokenStored;
  const tokenProblem = runtimeTokenProblem(service, tokenStored);
  const draftTokenProblem = editingCurrentEndpoint && tokenDraft === null ? tokenProblem : null;
  const tokenRejected = tokenStoredForDraft && draftTokenProblem !== null;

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
            if (dirty) apply(event.currentTarget.ownerDocument.activeElement);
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
                if (urlError) setFailure(null);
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
                draftTokenProblem ? "runtime-connection-status" : null,
                tokenError ? "runtime-connection-error" : null,
              ]
                .filter(Boolean)
                .join(" ")}
              value={tokenDraft ?? ""}
              onChange={(event) => updateTokenDraft(event.currentTarget.value)}
              // The masked field cannot show a stored token; its placeholder says one exists.
              placeholder={
                tokenDraft === null && tokenStoredForDraft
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
            feedback={
              actionError && failure?.section === "endpoint" && (
                <ConnectionError reason={actionError} />
              )
            }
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
                  disabled={!tokenDraft && !tokenStoredForDraft}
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
      </PanelSection>
      <PanelSection
        title={t("settings.connection.remoteTitle")}
        description={t("settings.connection.remoteDescription")}
      >
        <FormRow>
          <FormField label={remoteNameField.label}>
            <TextField
              ref={remoteNameField.ref}
              value={name}
              onChange={(event) => setName(event.target.value)}
              maxLength={80}
            />
          </FormField>
          <FormField label={knownStoreField.label}>
            <TextField
              ref={knownStoreField.ref}
              font="mono"
              value={knownStore}
              onChange={(event) => setKnownStore(event.target.value)}
            />
          </FormField>
        </FormRow>
        <FormActions
          label={t("settings.connection.trust")}
          feedback={
            actionError && failure?.section === "registration" && (
              <ConnectionError reason={actionError} />
            )
          }
        >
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
                  setFailure(null);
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
      </PanelSection>
    </>
  );
}
