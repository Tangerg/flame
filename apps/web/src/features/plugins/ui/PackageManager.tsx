import { useInstalledPlugins } from "@/features/plugins/context";
import { mutationSettlementIsUnknown, pluginContract } from "@flame/runtime-client";
import { use, useEffect, useId, useRef, useState, type ReactNode, type Ref, type RefObject } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  type PluginClientComponent,
  type PluginDiagnostic,
  type PluginInstallation,
  type PluginRealization,
  type PluginReleaseRef,
  type PluginRequest,
} from "@flame/runtime-client/wire";
import { useLocale, useT, type MessageKey, type Translate } from "@/lib/i18n/index";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useRuntime } from "@/features/connection/public/runtime";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { WORKSPACE_SETTINGS_VIEW, openWorkspaceSettingsPane, openWorkspaceView } from "@/features/workspace/public/navigation";
import { useNotifications } from "@/features/notifications/public/notifier";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { failureText } from "@/lib/rpcErrors";
import { useCodeActionLabels } from "@/ui/index";
import { DataError, DataView, SkeletonList } from "@/ui/index";
import {
  ActionMenu,
  Button,
  Checkbox,
  CodeBlock,
  ContentVisibility,
  Disclosure,
  Facts,
  FilterBar,
  FormField,
  isConcealed,
  isImeKey,
  Metadata,
  ModalDialog,
  PanelSection,
  PinnedList,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  SearchField,
  TextField,
  SystemMessage,
  TextEditorDialog,
  useContentVisible,
} from "@flame/ui";
import { face, layout, rowInset, space } from "@flame/ui/tokens.stylex";
import {
  REQUIRE_ISOLATION_FIELD,
  SettingsFieldFocus,
  useSettingsField,
} from "@/features/settings/public/fieldFocus";
import { useAsyncFeedback } from "@/lib/useAsyncFeedback";
import {
  PACKAGE_ID_PREFIX,
  packageId,
  packageScopedId,
  type PackageOperations,
  type PackageRealizationFailure,
  usePackages,
} from "@/features/plugins/adapters/packages";
import { ProviderSelections } from "@/features/plugins/ui/ProviderSelections";
import { ContributionRequirements } from "@/features/plugins/ui/ContributionRequirements";
import { PointInspection } from "@/features/plugins/ui/PointInspection";
import { PendingCommands } from "@/features/plugins/ui/PendingCommands";
import {
  PackageConfigurationDialog,
  packageConfigurationEdit,
  type PackageConfigurationEdit,
} from "@/features/plugins/ui/PackageConfigurationDialog";
import { pointMetadata } from "@/features/plugins/adapters/pointContracts";
const styles = stylex.create({
  // Warnings stay visible below a collapsed release, on the row's text edge.
  notices: {
    display: "grid",
    gap: layout.contentGap,
    paddingInline: rowInset.inline,
    paddingBlockEnd: space.s3,
  },
  installedList: { "--disclosure-row-padding": space.s1_5 },
  releaseSummary: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    columnGap: layout.contentGap,
    rowGap: space.s1,
  },
  releaseName: { flex: "1 1 10rem", minInlineSize: 0 },
  releaseMetadata: {
    display: "grid",
    gridTemplateColumns: "repeat(2, minmax(0, 1fr))",
    alignItems: "center",
    columnGap: layout.contentGap,
    flex: "0 1 12rem",
    minInlineSize: 0,
  },
});

type PackageEditDraft =
  | { type: "configure"; draft: PackageConfigurationEdit }
  | { type: "tracking"; target: PluginReleaseRef; value: string }
  | { type: "stage"; target: PluginRequest; value: string };

// The dialog presents the identity captured when the edit opened, so a live
// catalog replacement cannot relabel a task that still submits the old target.
type PackageEdit = PackageEditDraft & { name: string; version?: string; signal: AbortSignal };

type TextEdit = Exclude<PackageEdit, { type: "configure" }>;

const EDIT_LABEL: Record<TextEdit["type"], MessageKey> = {
  tracking: "packages.releaseTracking",
  stage: "packages.stage",
};

const EDIT_INPUT: Record<TextEdit["type"], MessageKey> = {
  tracking: "packages.releaseCatalog",
  stage: "packages.source",
};

const EDIT_SAVE: Record<TextEdit["type"], MessageKey> = {
  tracking: "packages.save",
  stage: "packages.stage",
};

function IsolationPreference({
  checked,
  disabled,
  onCheckedChange,
}: {
  checked: boolean;
  disabled: boolean;
  onCheckedChange: (value: boolean) => void;
}) {
  const field = useSettingsField(REQUIRE_ISOLATION_FIELD);
  return <Checkbox {...field} checked={checked} disabled={disabled} onCheckedChange={onCheckedChange} />;
}

function packagePresentation(installation: PluginInstallation, locale: string) {
  const only = (placement: PluginClientComponent["placement"]) => {
    const entries = installation.selected.components.filter((item) => item.placement === placement);
    return entries.length === 1 ? entries[0] : undefined;
  };
  const view = only("workspaceView");
  const { components, locales } = installation.selected;
  const component =
    only("settingsPane") ?? view ?? (components.length === 1 ? components[0] : undefined);
  const language = locales.length === 1 ? locales[0] : undefined;
  const title = component?.title ?? language?.title ?? installation.selected.name;
  const name = presentationTitle(title, component?.localizedTitles, locale);
  return {
    name,
    searchNames: [name, title, installation.selected.name],
    viewId: view ? packageScopedId(installation.id, view.id) : undefined,
  };
}

function matchesPackageFilter(needle: string, names: readonly string[]): boolean {
  return names.some((name) => name.toLowerCase().includes(needle));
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

export function PackageManager({ diagnostics }: { diagnostics: ReactNode }) {
  const packages = useInstalledPlugins();
  const workspace = useWorkspace();
  const { messages } = useNotifications();
  const locale = useLocale();
  const t = useT();
  const catalog = usePackages();
  const workspaceViewIds = new Set(useWorkspaceViews().map((view) => view.id));
  const visible = useContentVisible();
  const attention = use(SettingsFieldFocus);
  const installTrigger = useRef<HTMLButtonElement>(null);
  const sourceRef = useRef<HTMLInputElement>(null);
  const installedTrigger = useRef<HTMLButtonElement>(null);
  const targetTrigger = useRef<HTMLButtonElement>(null);
  const revealedPackage = useRef<string | null>(null);
  const revealOnClose = useRef(false);
  const [installIntent, setInstallIntent] = useState<"manual" | "field" | null>(null);
  if (attention?.key === REQUIRE_ISOLATION_FIELD && installIntent !== "field")
    setInstallIntent("field");
  const catalogTitle = useRef<HTMLSpanElement>(null);
  const catalogTitleId = useId();
  const [filter, setFilter] = useState("");
  const needle = filter.trim().toLowerCase();
  const catalogLabel = t("packages.installedTitle");
  const filterLabel = t("packages.filter.label");
  const retained = catalog.data !== undefined && catalog.data.length > 0;
  const realization = packages.useFailure();
  const operations = packages.useOperations();
  const target = workspace.navigation.useViewTarget(WORKSPACE_SETTINGS_VIEW);
  const targetId = target?.startsWith(PACKAGE_ID_PREFIX) ? target.slice(PACKAGE_ID_PREFIX.length) : null;
  const targetRelease = catalog.data?.find((item) => item.id === targetId);
  useEffect(() => {
    if (!targetId) {
      revealedPackage.current = null;
      return;
    }
    if (!visible || !targetRelease || !operations || revealedPackage.current === targetId) return;
    const trigger = targetTrigger.current;
    if (!trigger || isConcealed(trigger)) {
      if (needle) setFilter("");
      return;
    }
    trigger.scrollIntoView({ block: "nearest" });
    trigger.focus({ preventScroll: true });
    if (trigger.ownerDocument.activeElement === trigger) revealedPackage.current = targetId;
  }, [needle, operations, targetId, targetRelease, visible]);
  const [draft, setDraft] = useState({ signal: operations?.signal, source: "", isolated: false });
  if (draft.signal !== operations?.signal)
    setDraft({ signal: operations?.signal, source: "", isolated: false });
  const { source, isolated } = draft;
  const [installed, setInstalled] = useState<{ signal: AbortSignal; installationId: string }>();
  const installedId =
    installed?.signal === operations?.signal ? installed?.installationId : undefined;
  const installedRelease = catalog.data?.find((item) => item.id === installedId);
  const installedPresentation = installedRelease && packagePresentation(installedRelease, locale);
  const installedName = installedPresentation?.name ?? installedId;
  const { feedback, reset, run } = useAsyncFeedback(operations?.signal);
  const busy = feedback.state === "busy";
  const error = feedback.state === "error" ? feedback.reason : "";
  const install = () => {
    if (!operations || busy || !source.trim()) return;
    return run(async () => {
      const finish = messages.beginOperation("packages", t("packages.installProgress"), operations.signal);
      let receipt: PluginReleaseRef;
      try {
        receipt = await operations.install({ source, isolated });
      } catch (cause) {
        const message = t(mutationSettlementIsUnknown(cause) ? "packages.installUnconfirmed" : "packages.installFailed");
        finish?.({ level: "warn", message, detail: failureText(cause, "") || undefined });
        throw cause;
      }
      if (operations.signal.aborted) return { ok: true };
      setInstalled({ signal: operations.signal, installationId: receipt.installationId });
      setDraft({ signal: operations.signal, source: "", isolated: false });
      let completedName: string | undefined;
      try {
        // The installation can outlive the settings query's visible observer.
        const { data } = await operations.track((signal) => operations.list(signal));
        const release = data?.find(({ id }) => id === receipt.installationId);
        if (release) completedName = packagePresentation(release, locale).name;
      } finally {
        finish?.({
          level: "info",
          message: t("packages.installSucceeded"),
          detail: completedName,
          action: {
            label: t("packages.showInstalled"),
            open: (origin) => openWorkspaceSettingsPane(workspace, PLUGINS_PANE, origin, packageId(receipt.installationId)),
          },
        });
      }
      return { ok: true };
    }, t("packages.install"));
  };
  const showInstalled = () => {
    if (!installedPresentation) return;
    if (!matchesPackageFilter(needle, installedPresentation.searchNames))
      setFilter(installedPresentation.name);
    revealOnClose.current = true;
    setInstallIntent(null);
  };
  return (
    <>
      <PanelSection
        title={
          <span id={catalogTitleId} ref={catalogTitle} tabIndex={-1}>
            {catalogLabel}
          </span>
        }
      >
        <PinnedList
          controls={
            <FilterBar
              label={catalogLabel}
              search={
                retained && operations && (
                  <SearchField
                    size="sm"
                    aria-label={filterLabel}
                    placeholder={filterLabel}
                    value={filter}
                    onChange={(event) => setFilter(event.target.value)}
                    clearLabel={t("packages.filter.clear")}
                    onClear={() => setFilter("")}
                  />
                )
              }
              actions={
                <Button
                  ref={installTrigger}
                  variant="soft"
                  size="sm"
                  onClick={() => setInstallIntent("manual")}
                >
                  {t("packages.installTitle")}
                </Button>
              }
            />
          }
        >
          {realization && <RealizationFailure failure={realization} />}
          {targetId && catalog.isSuccess && !targetRelease && (
            <SystemMessage variant="warning">{t("packages.installUnavailable")}</SystemMessage>
          )}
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
              const entries = rows.map((installation) => {
                const { name, searchNames, viewId } = packagePresentation(installation, locale);
                const openable = viewId && workspaceViewIds.has(viewId);
                return {
                  installation,
                  name,
                  onOpen: openable
                    ? (origin: HTMLElement) => openWorkspaceView(workspace, viewId, origin)
                    : undefined,
                  visible: matchesPackageFilter(needle, searchNames),
                };
              });
              const hasMatches = entries.some(({ visible }) => visible);
              return (
                <>
                  <Metadata role="status" className={hasMatches ? "sr-only" : undefined}>
                    {!hasMatches && t("packages.filter.empty")}
                  </Metadata>
                  <RecordGroup
                    role="list"
                    aria-labelledby={catalogTitleId}
                    variant="list"
                    className={stylex.props(styles.installedList).className}
                    hidden={!hasMatches}
                  >
                    {entries.map(({ installation, name, onOpen, visible }) => (
                      <ContentVisibility key={installation.id} visible={visible}>
                        <PackageRow
                          triggerRef={(element) => {
                            if (installation.id === installedId) installedTrigger.current = element;
                            if (installation.id === targetId) targetTrigger.current = element;
                          }}
                          hidden={!visible}
                          installation={installation}
                          name={name}
                          onOpen={onOpen}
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
        </PinnedList>
      </PanelSection>
      {operations && <PendingCommands operations={operations} />}
      <Disclosure title={t("packages.advanced")} keepMounted>
        {operations && catalog.data && (
          <ProviderSelections installations={catalog.data} operations={operations} />
        )}
        {diagnostics}
      </Disclosure>
      <ModalDialog
        open={visible && installIntent !== null}
        onOpenChange={(open) => {
          if (!open) setInstallIntent(null);
        }}
        title={t("packages.installTitle")}
        description={t("packages.trust")}
        closeLabel={t("common.close")}
        initialFocus={installIntent === "field" && operations && !busy ? false : sourceRef}
        finalFocus={() => {
          const target = revealOnClose.current && visible ? installedTrigger.current : null;
          revealOnClose.current = false;
          // The dialog's focus restoration does not scroll the underlying list.
          target?.scrollIntoView({ block: "nearest" });
          return target ?? installTrigger.current ?? undefined;
        }}
        onSubmit={(event) => {
          event.preventDefault();
          void install();
        }}
        footer={
          <Button
            type="submit"
            variant="primary"
            pending={busy}
            disabled={!source.trim() || !operations}
          >
            {t("packages.install")}
          </Button>
        }
      >
        <FormField label={t("packages.source")}>
          <TextField
            ref={sourceRef}
            font="mono"
            value={source}
            onChange={(event) => {
              reset();
              setInstalled(undefined);
              setDraft({ ...draft, source: event.target.value });
            }}
            onKeyDown={(event) => {
              if (event.key === "Enter" && isImeKey(event.nativeEvent)) event.preventDefault();
            }}
            pending={busy}
          />
        </FormField>
        <IsolationPreference
          checked={isolated}
          disabled={busy || !operations}
          onCheckedChange={(isolated) => {
            reset();
            setInstalled(undefined);
            setDraft({ ...draft, isolated });
          }}
        />
        {error && <SystemMessage variant="warning">{error}</SystemMessage>}
        {installedName && (
          <SystemMessage
            variant="success"
            action={
              installedRelease && !busy
                ? { label: t("packages.showInstalled"), onClick: showInstalled }
                : undefined
            }
          >
            {t("packages.installed", { name: installedName })}
          </SystemMessage>
        )}
      </ModalDialog>
    </>
  );
}

function PackageProvenance({ installation }: { installation: PluginInstallation }) {
  const t = useT();
  const codeLabels = useCodeActionLabels();
  const selected = installation.selected;
  const manifestLabel = t("packages.manifest");
  const manifest = JSON.stringify(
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
  return (
    <>
      <Facts
        values={[
          [
            t("packages.source.label"),
            <span {...stylex.props(face.mono)}>{installation.source}</span>,
          ],
          [
            t("packages.digest"),
            <span {...stylex.props(face.mono)}>{selected.digest}</span>,
          ],
        ]}
      />
      <CodeBlock label={manifestLabel} caption={manifestLabel} language="json" labels={codeLabels}>
        {manifest}
      </CodeBlock>
    </>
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

function PackageRow({
  triggerRef,
  hidden,
  installation,
  name,
  onOpen,
  operations,
  refresh,
}: {
  triggerRef?: Ref<HTMLButtonElement>;
  hidden: boolean;
  installation: PluginInstallation;
  name: string;
  onOpen?: (origin: HTMLElement) => void;
  operations: PackageOperations;
  refresh: () => Promise<unknown>;
}) {
  const t = useT();
  const runtime = useRuntime();
  const [capturedEdit, setEdit] = useState<PackageEdit>();
  const edit = capturedEdit?.signal === operations.signal && !operations.signal.aborted
    ? capturedEdit
    : undefined;
  if (capturedEdit && !edit) setEdit(undefined);
  const configuration = edit?.type === "configure" ? edit : undefined;
  const textEdit = edit?.type !== "configure" ? edit : undefined;
  const editTrigger = useRef<HTMLButtonElement>(null);
  const { feedback, reset, run: runFeedback } = useAsyncFeedback(operations.signal);
  const busy = feedback.state === "busy";
  const error = feedback.state === "error" ? feedback.reason : "";
  const request = { installationId: installation.id, digest: installation.selected.digest };
  const identity = { name, version: installation.selected.version };
  const configureLabel = t("packages.configure");
  const actionsLabel = t("packages.actions");
  const { followCatalog, staged } = installation;
  const tracking = followCatalog
    ? t(staged ? "packages.releasePaused" : "packages.releaseFollowing", { catalog: followCatalog })
    : t("packages.releasePinned");
  const enabled = installation.enabled;
  const status = t(enabled ? "packages.enabled" : "packages.disabled");
  const { description, inputs, servers, skills } = installation.selected;
  const configurable = inputs.length + servers.length + skills.length > 0;
  const enablementLabel = enabled ? "packages.disable" : "packages.enable";
  const openEdit = (opener: HTMLButtonElement, next: PackageEditDraft) => {
    if (operations.signal.aborted) return;
    editTrigger.current = opener;
    reset();
    setEdit({ ...identity, ...next, signal: operations.signal });
  };
  const openConfiguration = (opener: HTMLButtonElement) => {
    const endpoint = runtime.endpoint.currentRuntimeEndpoint();
    const registration = runtime.endpoint.trustedRuntime();
    const name = registration?.endpoint === endpoint ? registration.name : endpoint;
    openEdit(opener, {
      type: "configure",
      draft: packageConfigurationEdit(installation, name),
    });
  };
  const run = (label: string, operation: () => Promise<unknown>) =>
    runFeedback(async () => {
      await operation();
      if (operations.signal.aborted) return { ok: true };
      await refresh();
      setEdit((current) => current === edit ? undefined : current);
      return { ok: true };
    }, label);
  const save = () => {
    if (!textEdit) return;
    if (textEdit.type === "stage")
      return run(t("packages.stage"), () =>
        operations.stage({ ...textEdit.target, source: textEdit.value }),
      );
    const catalog = textEdit.value.trim() || undefined;
    return run(t("packages.releaseTracking"), () =>
      operations.setReleaseTracking({ ...textEdit.target, catalog }),
    );
  };
  const notices = [
    ...realizationMessages(t, installation.realization),
    ...installation.selected.diagnostics.map((diagnostic) => describeDiagnostic(t, diagnostic)),
    ...(!edit && error ? [error] : []),
  ];
  return (
    <div role="listitem" hidden={hidden}>
      <Disclosure
        triggerRef={triggerRef}
        variant="row"
        indicator="leading"
        title={
          <span {...stylex.props(styles.releaseSummary)}>
            <span {...stylex.props(styles.releaseName)}>
              <RecordSummary title={name} />
            </span>
            <span {...stylex.props(styles.releaseMetadata)}>
              <RecordMeta>
                <span {...stylex.props(face.mono)}>{identity.version}</span>
              </RecordMeta>
              <RecordMeta>{status}</RecordMeta>
            </span>
          </span>
        }
        label={
          identity.version
            ? t("packages.details.label", { name, version: identity.version, status })
            : undefined
        }
        actions={
          <ActionMenu
            label={packageActionLabel(t, actionsLabel, identity)}
            disabled={busy}
            items={[
              ...(onOpen ? [{ label: t("packages.openView"), onSelect: onOpen }] : []),
              ...(configurable
                ? [{ label: configureLabel, onSelect: openConfiguration }]
                : []),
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
                onSelect: (opener) =>
                  openEdit(opener, {
                    type: "stage",
                    target: { installationId: installation.id },
                    value: installation.source,
                  }),
              },
              ...(staged
                ? [{
                    label: t("packages.select"),
                    onSelect: () =>
                      void run(t("packages.select"), () =>
                        operations.select({
                          installationId: installation.id,
                          digest: staged.digest,
                        }),
                      ),
                  }]
                : []),
              {
                label: t("packages.releaseTracking"),
                onSelect: (opener) =>
                  openEdit(opener, {
                    type: "tracking",
                    target: request,
                    value: followCatalog ?? "",
                  }),
              },
              {
                label: t("packages.uninstall"),
                tone: "negative",
                onSelect: () =>
                  void run(t("packages.uninstall"), () => operations.uninstall(installation.id)),
              },
            ]}
          />
        }
      >
        {description && <Metadata>{description}</Metadata>}
        <Facts
          values={[
            [
              t("packages.id.label"),
              <span {...stylex.props(face.mono)}>{installation.selected.name}</span>,
            ],
            [
              t("packages.profile"),
              t(installation.selected.isolated ? "packages.isolated" : "packages.standard"),
            ],
            [t("packages.releaseTracking"), tracking],
          ]}
        />
        <ContributionRequirements installation={installation} operations={operations} />
        <PointInspection installation={installation} operations={operations} />
        <Disclosure title={t("packages.sourceAndManifest")}>
          <PackageProvenance installation={installation} />
        </Disclosure>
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
      {(configurable || configuration) && (
        <PackageConfigurationDialog
          edit={configuration?.draft}
          title={configuration ? packageActionLabel(t, configureLabel, configuration) : ""}
          finalFocus={editTrigger}
          busy={busy}
          error={configuration ? error : ""}
          onClose={() => setEdit(undefined)}
          onChange={(draft) => {
            reset();
            setEdit((current) => current?.type === "configure" ? { ...current, draft } : current);
          }}
          onSave={(request) => void run(configureLabel, () => operations.configure(request))}
        />
      )}
      <TextEditorDialog
        open={textEdit !== undefined}
        onOpenChange={(open) => {
          if (!open) setEdit(undefined);
        }}
        title={textEdit ? packageActionLabel(t, t(EDIT_LABEL[textEdit.type]), textEdit) : ""}
        description={textEdit && t(
          textEdit.type === "tracking" ? "packages.releaseTrackingContext" : "packages.stageContext",
        )}
        closeLabel={t("common.close")}
        finalFocus={editTrigger}
        label={textEdit ? t(EDIT_INPUT[textEdit.type]) : ""}
        value={textEdit?.value ?? ""}
        onChange={(value) => {
          reset();
          setEdit((current) => current && current.type !== "configure"
            ? { ...current, value }
            : current,
          );
        }}
        cancelLabel={t("common.cancel")}
        saveLabel={textEdit ? t(EDIT_SAVE[textEdit.type]) : ""}
        savingLabel={t("packages.loading")}
        busy={busy}
        error={textEdit ? error : ""}
        onSave={() => void save()}
        font="mono"
      />
    </div>
  );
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
