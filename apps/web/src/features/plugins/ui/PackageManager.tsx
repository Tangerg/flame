import { PackageSourceField } from "./PackageSourceField";
import { type PackageChoice, preparePackageSource } from "../adapters/packageSource";
import { installationTarget } from "../adapters/packages";
import type { PluginInstallation, UninstallPluginRequest } from "@flame/runtime-client/wire";
import { stringifyJSON } from "@frame/sdk/json";

import type { InstalledPackage } from "@/features/plugins/adapters/packages";
import { useInstalledPlugins } from "@/features/plugins/context";
import { mutationSettlementIsUnknown } from "@flame/runtime-client";
import {
  use,
  useEffect,
  useId,
  useRef,
  useState,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import * as stylex from "@stylexjs/stylex";
import { type PluginClientComponent, type PluginDiagnostic } from "@flame/runtime-client/wire";
import { useLocale, useT, type Translate } from "@/lib/i18n/index";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useRuntime } from "@/features/connection/public/runtime";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import {
  WORKSPACE_SETTINGS_VIEW,
  openWorkspaceSettingsPane,
  openWorkspaceView,
} from "@/features/workspace/public/navigation";
import { useNotifications } from "@/features/notifications/public/notifier";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { failureText } from "@/lib/rpcErrors";
import { useCodeActionLabels } from "@/ui/index";
import { DataError, DataView, Icon, SkeletonList } from "@/ui/index";
import {
  Dropdown,
  Button,
  Checkbox,
  CodeBlock,
  ContentVisibility,
  Disclosure,
  Facts,
  FilterBar,
  isConcealed,
  Metadata,
  PanelSection,
  PinnedList,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  SearchField,
  TextEditorDialog,
  useContentVisible,
  Alert,
  Label,
  Modal,
  ListRow,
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
    flex: "1 1 auto",
    minInlineSize: 0,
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
  | { type: "tracking"; target: ReturnType<typeof installationTarget>; value: string }
  | { type: "stage"; target: UninstallPluginRequest; value?: PackageChoice };

// The dialog presents the identity captured when the edit opened, so a live
// catalog replacement cannot relabel a task that still submits the old target.
type PackageEdit = PackageEditDraft & { name: string; version?: string; signal: AbortSignal };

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
  return (
    <Checkbox {...field} checked={checked} disabled={disabled} onCheckedChange={onCheckedChange}>
      <Checkbox.Content>
        <Checkbox.Control>
          <Checkbox.Indicator />
        </Checkbox.Control>
      </Checkbox.Content>
    </Checkbox>
  );
}

function packagePresentation(installation: InstalledPackage, locale: string) {
  const only = (placement: PluginClientComponent["placement"]) => {
    const entries = installation.release.components.filter((item) => item.placement === placement);
    return entries.length === 1 ? entries[0] : undefined;
  };
  const view = only("workspaceView");
  const { components, locales } = installation.release;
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
  const sourceRef = useRef<HTMLButtonElement>(null);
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
  const realization = packages.useSettlement();
  const operations = packages.useOperations();
  const target = workspace.navigation.useViewTarget(WORKSPACE_SETTINGS_VIEW);
  const targetId = target?.startsWith(PACKAGE_ID_PREFIX)
    ? target.slice(PACKAGE_ID_PREFIX.length)
    : null;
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
  const [draft, setDraft] = useState<{
    signal?: AbortSignal;
    source?: PackageChoice;
    isolated: boolean;
  }>({ signal: operations?.signal, isolated: false });
  if (draft.signal !== operations?.signal)
    setDraft({ signal: operations?.signal, isolated: false });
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
    if (!operations || busy || !source) return;
    return run(async () => {
      const finish = messages.beginOperation(
        "packages",
        t("packages.installProgress"),
        operations.signal,
      );
      let receipt: PluginInstallation;
      try {
        const prepared = await preparePackageSource(operations, source);
        operations.signal.throwIfAborted();
        receipt = await operations.plugins.install({ source: prepared, isolated });
      } catch (cause) {
        const message = t(
          mutationSettlementIsUnknown(cause)
            ? "packages.installUnconfirmed"
            : "packages.installFailed",
        );
        finish?.({ level: "warn", message, detail: failureText(cause, "") || undefined });
        throw cause;
      }
      if (operations.signal.aborted) return { ok: true };
      setInstalled({ signal: operations.signal, installationId: receipt.id });
      setDraft({ signal: operations.signal, isolated: false });
      await catalog.refetch().finally(() => {
        finish?.({
          level: "info",
          message: t("packages.installSucceeded"),
          detail: receipt.selected.name,
          action: {
            label: t("packages.showInstalled"),
            open: (origin) =>
              openWorkspaceSettingsPane(workspace, PLUGINS_PANE, origin, packageId(receipt.id)),
          },
        });
      });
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
      {operations && <PendingCommands operations={operations} installations={catalog.data} />}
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
                retained &&
                operations && (
                  <SearchField value={filter} onClear={() => setFilter("")}>
                    <SearchField.Group>
                      <SearchField.SearchIcon />
                      <SearchField.Input
                        aria-label={filterLabel}
                        placeholder={filterLabel}
                        onChange={(event) => setFilter(event.target.value)}
                      />
                      <SearchField.ClearButton aria-label={t("packages.filter.clear")} />
                    </SearchField.Group>
                  </SearchField>
                )
              }
              actions={
                <Button
                  ref={installTrigger}
                  onClick={() => setInstallIntent("manual")}
                  variant="tertiary"
                  size="sm"
                >
                  {t("packages.installTitle")}
                </Button>
              }
            />
          }
        >
          {realization?.failure && <RealizationFailure failure={realization.failure} />}
          {realization &&
            !realization.failure &&
            Array.from(realization.failures, ([id, failure]) => (
              <RealizationFailure key={id} failure={failure} />
            ))}
          {targetId && catalog.isSuccess && !targetRelease && (
            <Alert status="warning">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>{t("packages.installUnavailable")}</Alert.Description>
              </Alert.Content>
            </Alert>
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
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("packages.advanced")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content keepMounted>
          <Disclosure.Body>
            {operations && catalog.data && (
              <ProviderSelections installations={catalog.data} operations={operations} />
            )}
            {diagnostics}
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      <Modal
        open={visible && installIntent !== null}
        onOpenChange={(open) => {
          if (!open) setInstallIntent(null);
        }}
      >
        <Modal.Backdrop>
          <Modal.Container
            initialFocus={installIntent === "field" && operations && !busy ? false : sourceRef}
            finalFocus={() => {
              const target = revealOnClose.current && visible ? installedTrigger.current : null;
              revealOnClose.current = false;
              // The dialog's focus restoration does not scroll the underlying list.
              target?.scrollIntoView({ block: "nearest" });
              return target ?? installTrigger.current ?? undefined;
            }}
          >
            <Modal.Dialog>
              <form
                onSubmit={(event) => {
                  event.preventDefault();
                  void install();
                }}
                style={{ display: "contents" }}
              >
                <Modal.CloseTrigger aria-label={t("common.close")} />
                <Modal.Header>
                  <Modal.Heading>{t("packages.installTitle")}</Modal.Heading>
                </Modal.Header>
                <Modal.Body>
                  <Modal.Description>{t("packages.trust")}</Modal.Description>
                  {operations && (
                    <PackageSourceField
                      operations={operations}
                      value={source}
                      fileTrigger={sourceRef}
                      disabled={busy}
                      onChange={(source) => {
                        reset();
                        setInstalled(undefined);
                        setDraft({ ...draft, source });
                      }}
                    />
                  )}
                  <IsolationPreference
                    checked={isolated}
                    disabled={busy || !operations}
                    onCheckedChange={(isolated) => {
                      reset();
                      setInstalled(undefined);
                      setDraft({ ...draft, isolated });
                    }}
                  />
                  {error && (
                    <Alert status="warning">
                      <Alert.Indicator />
                      <Alert.Content>
                        <Alert.Description>{error}</Alert.Description>
                      </Alert.Content>
                    </Alert>
                  )}
                  {installedName && (
                    <Alert status="success">
                      <Alert.Indicator />
                      <Alert.Content>
                        <Alert.Description>
                          {t("packages.installed", { name: installedName })}
                        </Alert.Description>
                      </Alert.Content>
                      {installedRelease && !busy && (
                        <Button size="sm" variant="tertiary" onClick={showInstalled}>
                          {t("packages.showInstalled")}
                        </Button>
                      )}
                    </Alert>
                  )}
                </Modal.Body>
                <Modal.Footer>
                  <Button
                    type="submit"
                    disabled={!source || !operations}
                    variant="primary"
                    isPending={busy}
                  >
                    {t("packages.install")}
                  </Button>
                </Modal.Footer>
              </form>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>
    </>
  );
}

function PackageProvenance({ installation }: { installation: InstalledPackage }) {
  const t = useT();
  const codeLabels = useCodeActionLabels();
  const manifestLabel = t("packages.manifest");
  const manifest = stringifyJSON(installation);
  return (
    <>
      <Facts
        values={[
          [
            t("packages.source.label"),
            <span {...stylex.props(face.mono)}>
              {installation.source.kind === "catalog"
                ? `${installation.source.catalogId} · ${installation.source.entryId}`
                : installation.source.sha256}
            </span>,
          ],
          [
            t("packages.digest"),
            <span {...stylex.props(face.mono)}>{installation.selected.digest}</span>,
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
  installation: InstalledPackage;
  name: string;
  onOpen?: (origin: HTMLElement) => void;
  operations: PackageOperations;
  refresh: () => Promise<unknown>;
}) {
  const t = useT();
  const runtime = useRuntime();
  const [capturedEdit, setEdit] = useState<PackageEdit>();
  const edit =
    capturedEdit?.signal === operations.signal && !operations.signal.aborted
      ? capturedEdit
      : undefined;
  if (capturedEdit && !edit) setEdit(undefined);
  const configuration = edit?.type === "configure" ? edit : undefined;
  const trackingEdit = edit?.type === "tracking" ? edit : undefined;
  const stage = edit?.type === "stage" ? edit : undefined;
  const editTrigger = useRef<HTMLButtonElement>(null);
  const { feedback, reset, run: runFeedback } = useAsyncFeedback(operations.signal);
  const busy = feedback.state === "busy";
  const error = feedback.state === "error" ? feedback.reason : "";
  const request = installationTarget(installation);
  const target = { installationId: installation.id, version: installation.version };
  const identity = { name, version: installation.selected.packageVersion };
  const configureLabel = t("packages.configure");
  const actionsMenuLabel = packageActionLabel(t, t("packages.actions"), identity);
  const { followCatalogId: followCatalog, staged, distributionDigest, management } = installation;
  const managed = management === "distribution";
  const managementLabel = t(managed ? "packages.pinRelease" : "packages.followDistribution");
  const tracking = managed
    ? t(staged ? "packages.distributionPaused" : "packages.distributionManaged")
    : followCatalog
      ? t(staged ? "packages.releasePaused" : "packages.releaseFollowing", {
          catalog: followCatalog,
        })
      : t("packages.releasePinned");
  const enabled = installation.enabled;
  const status = t(enabled ? "packages.enabled" : "packages.disabled");
  const { description } = installation.selected;
  const { inputs, servers, skills } = installation.release;
  const configurable = inputs.length + servers.length + skills.length > 0;
  const enablementLabel = enabled ? "packages.disable" : "packages.enable";
  const openEdit = (next: PackageEditDraft) => {
    if (operations.signal.aborted) return;
    reset();
    setEdit({ ...identity, ...next, signal: operations.signal });
  };
  const openConfiguration = () => {
    const endpoint = runtime.endpoint.currentRuntimeEndpoint();
    const registration = runtime.endpoint.trustedRuntime();
    const name = registration?.endpoint === endpoint ? registration.name : endpoint;
    openEdit({
      type: "configure",
      draft: packageConfigurationEdit(installation, name),
    });
  };
  const run = (label: string, operation: () => Promise<unknown>) =>
    runFeedback(async () => {
      await operation();
      if (operations.signal.aborted) return { ok: true };
      await refresh();
      setEdit((current) => (current === edit ? undefined : current));
      return { ok: true };
    }, label);
  const saveStage = () => {
    const choice = stage?.value;
    if (!stage || !choice || busy) return;
    return run(t("packages.stage"), async () => {
      const source = await preparePackageSource(operations, choice);
      operations.signal.throwIfAborted();
      return operations.plugins.stage({ ...stage.target, source });
    });
  };
  const notices = [
    ...realizationMessages(t, installation),
    ...(managed && !staged && distributionDigest !== installation.selected.digest
      ? [t(distributionDigest ? "packages.distributionPending" : "packages.distributionMissing")]
      : []),
    ...installation.release.diagnostics.map((diagnostic) => describeDiagnostic(t, diagnostic)),
    ...(!edit && error ? [error] : []),
  ];
  return (
    <div role="listitem" hidden={hidden}>
      <ListRow>
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger
              ref={triggerRef}
              aria-label={
                identity.version
                  ? t("packages.details.label", { name, version: identity.version, status })
                  : undefined
              }
            >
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
              <Disclosure.Indicator />
            </Disclosure.Trigger>
            <Dropdown>
              <Button
                ref={editTrigger}
                aria-label={actionsMenuLabel}
                disabled={busy}
                variant="ghost"
                isIconOnly
              >
                <Icon name="more" />
              </Button>
              <Dropdown.Popover placement="bottom end" aria-label={actionsMenuLabel}>
                <Dropdown.Menu>
                  {onOpen && (
                    <Dropdown.Item onClick={() => onOpen(editTrigger.current!)}>
                      {t("packages.openView")}
                    </Dropdown.Item>
                  )}
                  {configurable && (
                    <Dropdown.Item onClick={openConfiguration}>{configureLabel}</Dropdown.Item>
                  )}
                  <Dropdown.Item
                    onClick={() =>
                      void run(t(enablementLabel), () =>
                        operations.plugins.setEnabled({ ...request, enabled: !enabled }),
                      )
                    }
                  >
                    {t(enablementLabel)}
                  </Dropdown.Item>
                  <Dropdown.Item
                    onClick={() =>
                      openEdit({
                        type: "stage",
                        target,
                      })
                    }
                  >
                    {t("packages.stage")}
                  </Dropdown.Item>
                  {staged && (
                    <Dropdown.Item
                      onClick={() =>
                        void run(t("packages.select"), () =>
                          operations.plugins.select({ ...target, release: staged.digest }),
                        )
                      }
                    >
                      {t("packages.select")}
                    </Dropdown.Item>
                  )}
                  {(managed || (distributionDigest && !followCatalog && !staged)) && (
                    <Dropdown.Item
                      onClick={() =>
                        void run(managementLabel, () =>
                          operations.plugins.setManagement({
                            ...request,
                            management: managed ? "manual" : "distribution",
                          }),
                        )
                      }
                    >
                      {managementLabel}
                    </Dropdown.Item>
                  )}
                  {!managed && (
                    <Dropdown.Item
                      onClick={() =>
                        openEdit({
                          type: "tracking",
                          target: request,
                          value: followCatalog ?? "",
                        })
                      }
                    >
                      {t("packages.releaseTracking")}
                    </Dropdown.Item>
                  )}
                  {!enabled && (
                    <Dropdown.Item
                      variant="danger"
                      onClick={() =>
                        void run(t("packages.uninstall"), () =>
                          operations.plugins.uninstall(target),
                        )
                      }
                    >
                      {t("packages.uninstall")}
                    </Dropdown.Item>
                  )}
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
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
              <Disclosure>
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    {t("packages.sourceAndManifest")}
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                </Disclosure.Heading>
                <Disclosure.Content>
                  <Disclosure.Body>
                    <PackageProvenance installation={installation} />
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      </ListRow>
      {notices.length > 0 && (
        <div {...stylex.props(styles.notices)}>
          {notices.map((message, index) => (
            <Alert key={`${index}:${message}`} status="warning">
              <Alert.Indicator />
              <Alert.Content>
                <Alert.Description>{message}</Alert.Description>
              </Alert.Content>
            </Alert>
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
            setEdit((current) => (current?.type === "configure" ? { ...current, draft } : current));
          }}
          onSave={(request) =>
            void run(configureLabel, () => operations.plugins.configure(request))
          }
        />
      )}
      <TextEditorDialog
        open={!!trackingEdit}
        onOpenChange={(open) => {
          if (!open) setEdit(undefined);
        }}
        title={
          trackingEdit ? packageActionLabel(t, t("packages.releaseTracking"), trackingEdit) : ""
        }
        description={t("packages.releaseTrackingContext")}
        closeLabel={t("common.close")}
        finalFocus={editTrigger}
        label={t("packages.releaseCatalog")}
        value={trackingEdit?.value ?? ""}
        onChange={(value) => {
          reset();
          setEdit((current) => (current?.type === "tracking" ? { ...current, value } : current));
        }}
        cancelLabel={t("common.cancel")}
        saveLabel={t("packages.save")}
        savingLabel={t("packages.loading")}
        busy={busy}
        error={trackingEdit ? error : ""}
        onSave={() => {
          if (trackingEdit)
            void run(t("packages.releaseTracking"), () =>
              operations.plugins.track({
                ...trackingEdit.target,
                catalogId: trackingEdit.value.trim() || null,
              }),
            );
        }}
        font="mono"
      />
      <Modal
        open={!!stage}
        onOpenChange={(open) => {
          if (!open) setEdit(undefined);
        }}
      >
        <Modal.Backdrop>
          <Modal.Container finalFocus={editTrigger}>
            <Modal.Dialog>
              <Modal.CloseTrigger aria-label={t("common.close")} />
              <Modal.Header>
                <Modal.Heading>
                  {stage && packageActionLabel(t, t("packages.stage"), stage)}
                </Modal.Heading>
              </Modal.Header>
              <Modal.Body>
                <Modal.Description>{t("packages.stageContext")}</Modal.Description>
                {stage && (
                  <PackageSourceField
                    operations={operations}
                    value={stage.value}
                    disabled={busy}
                    onChange={(value) => {
                      reset();
                      setEdit((current) =>
                        current?.type === "stage" ? { ...current, value } : current,
                      );
                    }}
                  />
                )}
                {error && (
                  <Alert status="warning">
                    <Alert.Indicator />
                    <Alert.Content>
                      <Alert.Description>{error}</Alert.Description>
                    </Alert.Content>
                  </Alert>
                )}
              </Modal.Body>
              <Modal.Footer>
                <Button
                  variant="primary"
                  disabled={!stage?.value}
                  isPending={busy}
                  onClick={() => void saveStage()}
                >
                  {t("packages.stage")}
                </Button>
              </Modal.Footer>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>
    </div>
  );
}

function describeDiagnostic(t: Translate, diagnostic: PluginDiagnostic): string {
  const label = t(`packages.component.${diagnostic.kind}`, { name: diagnostic.componentId ?? "" });
  return t(`packages.diagnostic.${diagnostic.code}`, { component: label });
}

function realizationMessages(t: Translate, installation: InstalledPackage): string[] {
  if (installation.realization === "unavailable") return [t("packages.releaseUnavailable")];
  return installation.unavailableBackends.map((name) => t("packages.backendUnavailable", { name }));
}

function RealizationFailure({ failure }: { failure: PackageRealizationFailure }) {
  const t = useT();
  return (
    <Alert status="warning">
      <Alert.Indicator />
      <Alert.Content>
        <Alert.Description>
          {t("packages.realizationFailed", { reason: failure.reason })}
        </Alert.Description>
      </Alert.Content>
      {failure.retry && (
        <Button size="sm" variant="tertiary" onClick={failure.retry}>
          {t("common.retry")}
        </Button>
      )}
    </Alert>
  );
}
