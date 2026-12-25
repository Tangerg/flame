import * as stylex from "@stylexjs/stylex";
import { use, useLayoutEffect, useState } from "react";
import { StatusDot } from "@/ui/index";
import {
  Button,
  Facts,
  type Fact,
  FormActions,
  FormField,
  FormRow,
  isConcealed,
  isImeKey,
  Notice,
  PanelSection,
  Popover,
  RecordHeading,
  SegmentedControl,
  vocab,
  Input,
} from "@flame/ui";
import { useT, type MessageKey } from "@/lib/i18n/index";
import {
  endpointRejectionText,
  useRuntime,
  type RuntimeEndpointRejection,
} from "@/features/connection/public/endpoint";
import { useRuntimeProcess } from "@/features/connection/public/runtime";
import { runtimeLocationLabel } from "@/features/connection/public/runtimeLocation";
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
import { face, layout, space, type as typeStep } from "@flame/ui/tokens.stylex";
const cp = stylex.create({
  form: { display: "grid", gap: layout.fieldGap, minWidth: 0 },
  value: { overflowWrap: "anywhere" },
  details: {
    minWidth: "min(16rem, var(--available-width))",
    maxWidth: "min(28rem, var(--available-width))",
    maxHeight: "var(--available-height)",
    overflowY: "auto",
    paddingInline: space.s3,
    paddingBlock: space.s2_5,
  },
});

const STATUS_TONE: Record<RuntimeServicePhase, "ok" | "running" | "waiting" | "err"> = {
  checking: "running",
  reconnecting: "running",
  ready: "ok",
  unhealthy: "err",
  unavailable: "err",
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
  const facts: Fact[] = [[t("settings.connection.status.address"), <Literal>{endpoint}</Literal>]];
  if (observation)
    facts.push(
      [
        t("settings.connection.status.server"),
        <Literal>{`${observation.server.name} ${observation.server.version}`}</Literal>,
      ],
      [t("settings.connection.status.protocol"), <Literal>{observation.revision}</Literal>],
    );
  if (failure?.reason === "failed")
    facts.push([t("settings.connection.status.diagnostic"), failure.detail]);
  return (
    <RecordHeading
      title={<bdi>{label}</bdi>}
      status={
        <span {...stylex.props(vocab.line, vocab.muted, typeStep.uiSm)}>
          <StatusDot tone={STATUS_TONE[phase]} />
          <span aria-live="polite">{t(status)}</span>
        </span>
      }
      actions={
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
            <Popover.Content
              placement="bottom end"
              aria-label={detailsLabel}
              className={stylex.props(cp.details).className}
            >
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

function Literal({ children }: { children: string }) {
  return (
    <bdi dir="ltr" {...stylex.props(cp.value, face.mono)}>
      {children}
    </bdi>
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
  const process = useRuntimeProcess();
  const appliedLabel =
    process?.endpoint === appliedEndpoint
      ? runtimeLocationLabel(runtime, process, t)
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
    urlField.ref.current?.focus();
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
          refusal={runtimeRefusal(service, tokenStored)}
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
          <FormField label={modeField.label}>
            <SegmentedControl
              disabled={registering}
              value={registration ? "registered" : "direct"}
              onValueChange={(next) => {
                setMode(next);
                setFailure(null);
              }}
            >
              <SegmentedControl.Item value="direct" ref={registration ? undefined : modeField.ref}>
                {t("settings.connection.direct")}
              </SegmentedControl.Item>
              <SegmentedControl.Item
                value="registered"
                ref={registration ? modeField.ref : undefined}
              >
                {t("settings.connection.registerRemote")}
              </SegmentedControl.Item>
            </SegmentedControl>
          </FormField>
          <FormField label={urlField.label} error={urlError && endpointRejectionText(urlError, t)}>
            <Input
              ref={urlField.ref}
              id="runtime-base-url"
              type="text"
              inputMode="url"
              value={url}
              onChange={(event) => {
                setUrl(event.currentTarget.value);
                if (urlError || tokenError === "token_required" || actionError === "trust_failed")
                  setFailure(null);
              }}
              placeholder={defaultEndpoint}
              disabled={registering}
              spellCheck={false}
              autoCorrect="off"
              autoCapitalize="none"
              {...stylex.props(vocab.mono)}
            />
          </FormField>
          <FormField
            label={tokenField.label}
            hint={<span aria-live="polite">{t(tokenHint)}</span>}
            error={
              tokenError
                ? endpointRejectionText(tokenError, t)
                : draftTokenProblem && t(draftTokenProblem)
            }
          >
            <Input
              ref={tokenField.ref}
              id="runtime-local-token"
              type="password"
              autoComplete="off"
              value={tokenDraft ?? ""}
              onChange={(event) => updateTokenDraft(event.currentTarget.value)}
              placeholder={
                tokenDraft === null && tokenStoredForDraft
                  ? t("settings.connection.tokenReplace")
                  : undefined
              }
              spellCheck={false}
              disabled={registering}
            />
          </FormField>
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
                  disabled={registering}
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
                  disabled={registering}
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
            feedback={
              actionError && (
                <Notice status="danger">{endpointRejectionText(actionError, t)}</Notice>
              )
            }
            auxiliaryAction={
              <>
                {canReset && (
                  <Button type="button" disabled={registering} onClick={reset} variant="ghost">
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
            description={<Literal>{profile.endpoint}</Literal>}
            actions={
              <>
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
              </>
            }
          />
          <Facts
            layout="rows"
            values={[[t("settings.connection.store"), <Literal>{profile.store}</Literal>]]}
          />
        </PanelSection>
      )}
    </>
  );
}
