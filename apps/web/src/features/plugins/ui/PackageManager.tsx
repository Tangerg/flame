import { useInstalledPlugins } from "@/features/plugins/context";
import { checkRequest, pluginContract, RpcProtocolError } from "@flame/runtime-client";
import { parseJSON } from "@frame/sdk/json";
import { useRef, useState, type RefObject } from "react";
import * as stylex from "@stylexjs/stylex";
import { z } from "zod";
import {
  type PluginDiagnostic,
  type PluginInstallation,
  type PluginRealization,
  type PluginReleaseRef,
  type PluginRequest,
} from "@flame/runtime-client/wire";
import { useT, type MessageKey, type Translate } from "@/lib/i18n/index";
import { useCodeActionLabels } from "@/ui/index";
import { DataError, DataView, SkeletonList } from "@/ui/index";
import {
  ActionMenu,
  Badge,
  Button,
  Checkbox,
  CodeBlock,
  ContentVisibility,
  Disclosure,
  Facts,
  Hang,
  Metadata,
  PanelSection,
  RecordGroup,
  RecordSummary,
  SearchField,
  TextField,
  Toolbar,
  SystemMessage,
  TextEditorDialog,
} from "@flame/ui";
import { layout, rowInset, space } from "@flame/ui/tokens.stylex";
import { REQUIRE_ISOLATION_FIELD, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import { failureText } from "@/lib/rpcErrors";
import {
  type PackageOperations,
  type PackageRealizationFailure,
  usePackages,
} from "@/features/plugins/adapters/packages";
import { ProviderSelections } from "@/features/plugins/ui/ProviderSelections";
import { ContributionRequirements } from "@/features/plugins/ui/ContributionRequirements";
import { PointInspection } from "@/features/plugins/ui/PointInspection";
import { PendingCommands } from "@/features/plugins/ui/PendingCommands";
import { pointMetadata } from "@/features/plugins/adapters/pointContracts";
const styles = stylex.create({
  install: {
    display: "grid",
    gridTemplateColumns: {
      default: "minmax(0,1fr) auto",
      "@container (max-width: 440px)": "minmax(0,1fr)",
    },
    alignItems: "start",
    gap: space.s2,
    minWidth: 0,
  },
  // Warnings stay visible below a collapsed release, on the row's text edge.
  notices: {
    display: "grid",
    gap: layout.contentGap,
    paddingInline: rowInset.inline,
    paddingBlockEnd: space.s3,
  },
  filterFeedback: {
    display: "grid",
    justifyItems: "start",
    gap: space.s2,
    minWidth: 0,
  },
});

// The dialog presents the identity captured when the edit opened, so a live
// catalog replacement cannot relabel a task that still submits the old target.
type PackageEdit = { name: string; version?: string; value: string; validationError?: string } & (
  | { type: "configure"; target: PluginReleaseRef }
  | { type: "tracking"; target: PluginReleaseRef }
  | { type: "stage"; target: PluginRequest }
);

const EDIT_LABEL: Record<PackageEdit["type"], MessageKey> = {
  configure: "packages.configure",
  tracking: "packages.releaseTracking",
  stage: "packages.stage",
};

const EDIT_INPUT: Record<PackageEdit["type"], MessageKey> = {
  configure: "packages.configureInput",
  tracking: "packages.releaseCatalog",
  stage: "packages.source",
};

const EDIT_SAVE: Record<PackageEdit["type"], MessageKey> = {
  configure: "packages.save",
  tracking: "packages.save",
  stage: "packages.stage",
};

function InstallFeedback({
  error,
  installed,
  realization,
}: {
  error: string;
  installed: string | undefined;
  realization: ReturnType<ReturnType<typeof useInstalledPlugins>["useFailure"]>;
}) {
  const t = useT();
  return (
    <>
      {error && <SystemMessage variant="warning">{error}</SystemMessage>}
      {installed && <SystemMessage>{t("packages.installed", { name: installed })}</SystemMessage>}
      {realization && <RealizationFailure failure={realization} />}
    </>
  );
}

// A failed refresh keeps the listed packages and offers a retry above them.
function CatalogRefreshFailure({
  catalog,
  focusTarget,
}: {
  catalog: ReturnType<typeof usePackages>;
  focusTarget: RefObject<HTMLSpanElement | null>;
}) {
  const t = useT();
  if (catalog.isFetching)
    return <SkeletonList count={1} variant="compact" label={t("common.loading")} />;
  return (
    <div role="status">
      <DataError
        failure={catalog.error}
        focusTarget={focusTarget}
        title={t("packages.refreshError.title")}
        sub={t("packages.refreshError.sub")}
        size="compact"
        unsupported={{
          icon: "plug",
          sub: t("packages.refreshError.sub"),
          size: "compact",
        }}
        onRetry={catalog.refetch}
      />
    </div>
  );
}

export function PackageManager() {
  const packages = useInstalledPlugins();
  const isolationField = useSettingsField(REQUIRE_ISOLATION_FIELD);
  const t = useT();
  const catalog = usePackages();
  const catalogTitle = useRef<HTMLSpanElement>(null);
  const filterInput = useRef<HTMLInputElement>(null);
  const [filter, setFilter] = useState("");
  const query = filter.trim();
  const needle = query.toLowerCase();
  const filterLabel = t("packages.filter.label");
  const retained = catalog.data !== undefined && catalog.data.length > 0;
  const realization = packages.useFailure();
  const operations = packages.useOperations();
  const [draft, setDraft] = useState({ signal: operations?.signal, source: "", isolated: false });
  if (draft.signal !== operations?.signal)
    setDraft({ signal: operations?.signal, source: "", isolated: false });
  const { source, isolated } = draft;
  const [installed, setInstalled] = useState<{ signal: AbortSignal; installationId: string }>();
  const installedId =
    installed?.signal === operations?.signal ? installed?.installationId : undefined;
  const installedName = catalog.data?.find((item) => item.id === installedId)?.selected.name;
  const { feedback, reset, run } = useAsyncFeedback(operations?.signal);
  const busy = feedback.state === "busy";
  const error = feedback.state === "error" ? feedback.reason : "";
  const install = () => {
    if (!operations) return;
    return run(async () => {
      const receipt = await operations.install({ source, isolated });
      if (operations.signal.aborted) return { ok: true };
      setInstalled({ signal: operations.signal, installationId: receipt.installationId });
      setDraft({ signal: operations.signal, source: "", isolated: false });
      await catalog.refetch();
      return { ok: true };
    }, t("packages.install"));
  };
  return (
    <>
      <PanelSection title={t("packages.installTitle")} description={t("packages.trust")}>
        <div {...stylex.props(styles.install)}>
          <Hang>
            <TextField
              font="mono"
              aria-label={t("packages.source")}
              placeholder={t("packages.source")}
              value={source}
              onChange={(event) => {
                reset();
                setInstalled(undefined);
                setDraft({ ...draft, source: event.target.value });
              }}
              pending={busy}
            />
          </Hang>
          <Button
            variant="primary"
            pending={busy}
            aria-busy={busy || undefined}
            disabled={!source || !operations}
            onClick={() => void install()}
          >
            {t("packages.install")}
          </Button>
        </div>
        <Checkbox
          label={isolationField.label}
          ref={isolationField.ref}
          checked={isolated}
          disabled={busy || !operations}
          onCheckedChange={(isolated) => {
            reset();
            setInstalled(undefined);
            setDraft({ ...draft, isolated });
          }}
        />
        <InstallFeedback
          error={error}
          installed={installedName ?? installedId}
          realization={realization}
        />
      </PanelSection>
      <PanelSection
        title={
          <span ref={catalogTitle} tabIndex={-1}>
            {t("packages.installedTitle")}
          </span>
        }
      >
        {retained && catalog.error != null && (
          <CatalogRefreshFailure catalog={catalog} focusTarget={catalogTitle} />
        )}
        <DataView
          items={catalog.data ?? []}
          isLoading={catalog.isPending}
          failure={retained ? undefined : catalog.error}
          onRetry={catalog.refetch}
          empty={{ icon: "plug", title: t("packages.empty") }}
        >
          {(rows) => {
            if (!operations) return null;
            const entries = rows.map((installation) => ({
              installation,
              visible: installation.selected.name.toLowerCase().includes(needle),
            }));
            const hasMatches = entries.some(({ visible }) => visible);
            return (
              <>
                <Hang>
                  <SearchField
                    ref={filterInput}
                    size="sm"
                    aria-label={filterLabel}
                    placeholder={filterLabel}
                    value={filter}
                    onChange={(event) => setFilter(event.target.value)}
                    clearLabel={t("packages.filter.clear")}
                    onClear={() => setFilter("")}
                  />
                </Hang>
                <div
                  className={hasMatches ? "sr-only" : stylex.props(styles.filterFeedback).className}
                >
                  <Metadata role="status">
                    {!hasMatches && t("packages.filter.empty", { query })}
                  </Metadata>
                  {!hasMatches && (
                    <Button
                      size="sm"
                      variant="soft"
                      onClick={() => {
                        setFilter("");
                        filterInput.current?.focus();
                      }}
                    >
                      {t("packages.filter.clear")}
                    </Button>
                  )}
                </div>
                <RecordGroup variant="list" hidden={!hasMatches}>
                  {entries.map(({ installation, visible }) => (
                    <ContentVisibility key={installation.id} visible={visible}>
                      <PackageRow
                        hidden={!visible}
                        installation={installation}
                        operations={operations}
                        refresh={catalog.refetch}
                      />
                    </ContentVisibility>
                  ))}
                </RecordGroup>
              </>
            );
          }}
        </DataView>
      </PanelSection>
      {operations && catalog.data && (
        <ProviderSelections installations={catalog.data} operations={operations} />
      )}
      {operations && <PendingCommands operations={operations} />}
    </>
  );
}

// The manifest projection shown for review: contracts by reference, plus the
// installation's own configuration state.
function manifestPreview(installation: PluginInstallation): string {
  const selected = installation.selected;
  return JSON.stringify(
    {
      contributions: selected.contributions.map((value) => ({
        id: value.id,
        server: value.server,
        export: value.export,
        contract: pluginContract(value.contract).reference,
        composition: pluginContract(value.contract).composition,
        requires: value.requires.map((required) => ({
          id: required.id,
          contract: pluginContract(required.contract).reference,
          optional: required.optional,
        })),
      })),
      components: selected.components,
      locales: selected.locales,
      points: selected.points.map((value) => ({
        id: value.id,
        ...pointMetadata(value.contract),
      })),
      pointValues: selected.pointValues.map((value) => ({
        id: value.id,
        contract: pointMetadata(value.contract).reference,
      })),
      servers: selected.servers,
      inputs: selected.inputs,
      skills: selected.skills,
      inputStates: installation.inputStates,
      disabledServers: installation.disabledServers,
      disabledSkills: installation.disabledSkills,
    },
    null,
    2,
  );
}

function packageActionLabel(
  t: Translate,
  action: string,
  { name, version }: Pick<PackageEdit, "name" | "version">,
): string {
  return version
    ? t("packages.editTitleVersion", { action, name, version })
    : t("packages.editTitle", { action, name });
}

function editContext(t: Translate, edit: PackageEdit): string {
  switch (edit.type) {
    case "configure":
      return t("packages.configureContext", { digest: edit.target.digest });
    case "tracking":
      return t("packages.releaseTrackingContext");
    case "stage":
      return t("packages.stageContext");
  }
}

function PackageRow({
  hidden,
  installation,
  operations,
  refresh,
}: {
  hidden: boolean;
  installation: PluginInstallation;
  operations: PackageOperations;
  refresh: () => Promise<unknown>;
}) {
  const t = useT();
  const codeLabels = useCodeActionLabels();
  const [edit, setEdit] = useState<PackageEdit>();
  const { feedback, reset, run: runFeedback } = useAsyncFeedback(operations.signal);
  const busy = feedback.state === "busy";
  const error = feedback.state === "error" ? feedback.reason : "";
  const request = { installationId: installation.id, digest: installation.selected.digest };
  const identity = { name: installation.selected.name, version: installation.selected.version };
  const configureLabel = t("packages.configure");
  const actionsLabel = t("packages.actions");
  const { followCatalog, staged } = installation;
  const tracking = followCatalog
    ? t(staged ? "packages.releasePaused" : "packages.releaseFollowing", { catalog: followCatalog })
    : t("packages.releasePinned");
  const enabled = installation.enabled;
  const { inputs, servers, skills } = installation.selected;
  const configurable = inputs.length + servers.length + skills.length > 0;
  const enablementLabel = enabled ? "packages.disable" : "packages.enable";
  const run = (label: string, operation: () => Promise<unknown>) =>
    runFeedback(async () => {
      await operation();
      if (operations.signal.aborted) return { ok: true };
      setEdit(undefined);
      await refresh();
      return { ok: true };
    }, label);
  const manifestLabel = t("packages.manifest");
  const preview = manifestPreview(installation);
  const save = () => {
    if (!edit) return;
    if (edit.type === "stage")
      return run(t("packages.stage"), () =>
        operations.stage({ ...edit.target, source: edit.value }),
      );
    if (edit.type === "tracking") {
      const catalog = edit.value.trim() || undefined;
      return run(t("packages.releaseTracking"), () =>
        operations.setReleaseTracking({ ...edit.target, catalog }),
      );
    }
    try {
      const changes = z.record(z.string(), z.unknown()).parse(parseJSON(edit.value));
      for (const field of Object.keys(edit.target)) {
        if (Object.hasOwn(changes, field)) throw new Error(t("packages.reviewedField", { field }));
      }
      const configuration = checkRequest("plugins.configure", { ...edit.target, ...changes });
      return run(configureLabel, () => operations.configure(configuration));
    } catch (error) {
      const validationError = configurationErrorText(error, t);
      setEdit((current) => current && { ...current, validationError });
    }
  };
  const notices = [
    ...realizationMessages(t, installation.realization),
    ...installation.selected.diagnostics.map((diagnostic) => describeDiagnostic(t, diagnostic)),
    ...(!edit && error ? [error] : []),
  ];
  return (
    <div hidden={hidden}>
      <Disclosure
        variant="row"
        title={
          <RecordSummary
            title={installation.selected.name}
            status={enabled ? undefined : <Badge tone="neutral">{t("packages.disabled")}</Badge>}
            description={identity.version || undefined}
          />
        }
        label={
          identity.version
            ? t("packages.details.label", { name: identity.name, version: identity.version })
            : undefined
        }
        actions={
          <Toolbar label={actionsLabel}>
            {configurable && (
              <Button
                variant="soft"
                size="sm"
                aria-label={packageActionLabel(t, configureLabel, identity)}
                disabled={busy}
                onClick={() => {
                  reset();
                  setEdit({
                    type: "configure",
                    target: request,
                    ...identity,
                    value: JSON.stringify(
                      { valueChanges: {}, serverChanges: {}, skillChanges: {} },
                      null,
                      2,
                    ),
                  });
                }}
              >
                {configureLabel}
              </Button>
            )}
            <ActionMenu
              label={packageActionLabel(t, actionsLabel, identity)}
              disabled={busy}
              items={[
                {
                  label: t(enablementLabel),
                  onSelect: () =>
                    void run(t(enablementLabel), () =>
                      operations.setEnablement({
                        installationId: installation.id,
                        enabled: !enabled,
                      }),
                    ),
                },
                {
                  label: t("packages.stage"),
                  onSelect: () => {
                    reset();
                    setEdit({
                      type: "stage",
                      target: { installationId: installation.id },
                      ...identity,
                      value: installation.source,
                    });
                  },
                },
                ...(staged
                  ? [
                      {
                        label: t("packages.select"),
                        onSelect: () =>
                          void run(t("packages.select"), () =>
                            operations.select({
                              installationId: installation.id,
                              digest: staged.digest,
                            }),
                          ),
                      },
                    ]
                  : []),
                {
                  label: t("packages.releaseTracking"),
                  onSelect: () => {
                    reset();
                    setEdit({
                      type: "tracking",
                      target: request,
                      ...identity,
                      value: followCatalog ?? "",
                    });
                  },
                },
                {
                  label: t("packages.uninstall"),
                  tone: "negative",
                  onSelect: () =>
                    void run(t("packages.uninstall"), () => operations.uninstall(installation.id)),
                },
              ]}
            />
          </Toolbar>
        }
      >
        <Facts
          values={[
            [
              t("packages.profile"),
              t(installation.selected.isolated ? "packages.isolated" : "packages.standard"),
            ],
            [t("packages.digest"), request.digest],
            [t("packages.source.label"), installation.source],
            [t("packages.releaseTracking"), tracking],
          ]}
        />
        <ContributionRequirements installation={installation} operations={operations} />
        <PointInspection installation={installation} operations={operations} />
        <CodeBlock
          label={manifestLabel}
          caption={manifestLabel}
          language="json"
          labels={codeLabels}
        >
          {preview}
        </CodeBlock>
      </Disclosure>
      {notices.length > 0 && (
        <div {...stylex.props(styles.notices)}>
          {notices.map((message, index) => (
            <SystemMessage key={`${index}:${message}`} variant="warning">
              {message}
            </SystemMessage>
          ))}
        </div>
      )}
      <TextEditorDialog
        open={edit !== undefined}
        onOpenChange={(open) => {
          if (!open) setEdit(undefined);
        }}
        title={edit ? packageActionLabel(t, t(EDIT_LABEL[edit.type]), edit) : ""}
        description={edit && editContext(t, edit)}
        closeLabel={t("common.close")}
        label={edit ? t(EDIT_INPUT[edit.type]) : ""}
        value={edit?.value ?? ""}
        onChange={(value) => {
          reset();
          setEdit((current) => current && { ...current, value, validationError: undefined });
        }}
        cancelLabel={t("common.cancel")}
        saveLabel={edit ? t(EDIT_SAVE[edit.type]) : ""}
        savingLabel={t("packages.loading")}
        busy={busy}
        error={edit?.validationError ?? error}
        invalid={edit?.validationError !== undefined}
        onSave={() => void save()}
        font="mono"
      />
    </div>
  );
}

function configurationErrorText(error: unknown, t: Translate): string {
  if (error instanceof SyntaxError) return t("packages.configureJson");
  if (error instanceof z.ZodError) return t("packages.configureObject");
  if (error instanceof RpcProtocolError) {
    return error.violations
      .map(({ path, detail }) =>
        t("packages.configureField", {
          field: path.replace(/^plugins\.configure\.params\./, ""),
          reason: detail,
        }),
      )
      .join("\n");
  }
  return failureText(error, t("packages.configure"));
}

function describeDiagnostic(t: Translate, diagnostic: PluginDiagnostic): string {
  const { component } = diagnostic;
  const name = "name" in component ? component.name : "";
  const label = t(`packages.component.${component.type}`, { name });
  return t(`packages.diagnostic.${diagnostic.code}`, { component: label });
}

function realizationMessages(t: Translate, realization: PluginRealization): string[] {
  if (realization.type === "releaseUnavailable") return [t("packages.releaseUnavailable")];
  return (realization.unavailableBackends ?? []).map((name) =>
    t("packages.backendUnavailable", { name }),
  );
}

function RealizationFailure({ failure }: { failure: PackageRealizationFailure }) {
  const t = useT();
  return (
    <SystemMessage
      variant="warning"
      action={failure.retry ? { label: t("common.retry"), onClick: failure.retry } : undefined}
    >
      {t("packages.realizationFailed", { reason: failure.reason })}
    </SystemMessage>
  );
}
