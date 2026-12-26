import { use, useEffect, useRef, useState, useSyncExternalStore } from "react";
import {
  Announcement,
  Button,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  EmptyState,
  FilterBar,
  Icon,
  isConcealed,
  Notice,
  PanelSection,
  PinnedList,
  RecordGroup,
  RecordMeta,
  reveal,
  SearchField,
  SkeletonList,
  useContentVisible,
  useFocusReturn,
} from "@flame/ui";
import { usePluginErrorStore } from "@/extensions/errors";
import { useRuntime, useRuntimeProcess } from "@/features/connection/public/runtime";
import { runtimeLocationLabel } from "@/features/connection/public/runtimeLocation";
import { useNotifications } from "@/features/notifications/public/notifier";
import type { PackageChoice } from "@/features/plugins/adapters/packageSource";
import {
  installationOf,
  packageId,
  useBackends,
  usePackages,
  type PackageOperations,
  type PackageRealizationFailure,
} from "@/features/plugins/adapters/packages";
import {
  configurePlugin,
  INSTALLING,
  installPlugin,
  uninstallPlugin,
} from "@/features/plugins/adapters/pluginTasks";
import { isHeld } from "@/features/plugins/adapters/trackedCommands";
import { useInstalledPlugins } from "@/features/plugins/context";
import { REQUIRE_ISOLATION_FIELD, SettingsFieldFocus } from "@/features/settings/public/fieldFocus";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { useSettingsPanes } from "@/features/settings/public/panes";
import {
  openWorkspaceSettingsPane,
  openWorkspaceView,
  WORKSPACE_SETTINGS_VIEW,
} from "@/features/workspace/public/navigation";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useLocale, useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { iconGlyph } from "@/ui/icons/index";
import { CommandNotice } from "./CommandNotice";
import { InstallDialog } from "./InstallDialog";
import { PendingCommands } from "./PendingCommands";
import { PluginErrors } from "./PluginErrors";
import { labelIn, listedPlugin, type ListedPlugin } from "./pluginPresentation";
import { PluginRow, type PluginTask } from "./PluginRow";
import { PluginSettingsDialog } from "./PluginSettingsDialog";
import { ProviderSelections } from "./ProviderSelections";
import { SharedEffectSettings } from "./SharedEffects";
import { UpdateDialog } from "./UpdateDialog";

type Task = { kind: "install" } | { kind: PluginTask; plugin: ListedPlugin };

export function PluginsPane() {
  const operations = useInstalledPlugins().useOperations();
  const process = useRuntimeProcess();
  const t = useT();
  if (!operations) return <SkeletonList label={t("common.loading")} />;
  // What was begun for one Runtime must not reach the next.
  return <InstalledPlugins key={process?.id} operations={operations} />;
}

function RealizationFailure({ failure }: { failure: PackageRealizationFailure }) {
  const t = useT();
  const locale = useLocale();
  const { label, reason, retry } = failure;
  return (
    <Notice
      status="warning"
      title={
        label
          ? t("plugins.unloaded", { name: labelIn(locale, label).name })
          : t("plugins.unloaded.all")
      }
      action={retry && { label: t("common.retry"), onClick: retry }}
    >
      {reason}
    </Notice>
  );
}

function InstalledPlugins({ operations }: { operations: PackageOperations }) {
  const t = useT();
  const locale = useLocale();
  const workspace = useWorkspace();
  const runtime = useRuntime();
  const process = useRuntimeProcess();
  const { messages } = useNotifications();
  const settlement = useInstalledPlugins().useSettlement();
  const installed = usePackages();
  const backends = useBackends();
  const errors = usePluginErrorStore((store) => store.log);
  const viewIds = new Set(useWorkspaceViews().map(({ id }) => id));
  const paneIds = new Set(useSettingsPanes().map(({ id }) => id));
  const { commands } = operations;
  const states = useSyncExternalStore(commands.subscribe, commands.snapshot);

  const [task, setTask] = useState<Task>();
  const [said, setSaid] = useState<string>();
  const [search, setSearch] = useState("");
  const [expanded, setExpanded] = useState<ReadonlySet<string>>(() => new Set());
  const [newest, setNewest] = useState<string>();
  const field = useRef<HTMLInputElement>(null);
  const installButton = useRef<HTMLButtonElement>(null);
  const triggers = useRef(new Map<string, HTMLButtonElement>());
  const landing = useRef<string>(undefined);
  const { openedFrom, finalFocus } = useFocusReturn();

  // A refusal that has been seen is not worth coming back to.
  useEffect(
    () => () => {
      for (const subject of commands.snapshot().keys()) commands.forget(subject);
    },
    [commands],
  );

  const sought = use(SettingsFieldFocus)?.key === REQUIRE_ISOLATION_FIELD;
  if (sought && task?.kind !== "install") setTask({ kind: "install" });

  const visible = useContentVisible();
  const linked = installationOf(workspace.navigation.useViewTarget(WORKSPACE_SETTINGS_VIEW) ?? "");
  const [followed, setFollowed] = useState<string>();
  if (linked !== followed) {
    setFollowed(linked);
    if (linked) {
      setSearch("");
      setExpanded((ids) => new Set(ids).add(linked));
    }
  }
  const revealed = useRef<string>(undefined);
  const isLinkedListed = installed.data?.some(({ id }) => id === linked);
  useEffect(() => {
    if (!linked) revealed.current = undefined;
    if (!linked || !visible || !isLinkedListed || revealed.current === linked) return;
    const trigger = triggers.current.get(linked);
    if (!trigger || isConcealed(trigger)) return;
    revealed.current = linked;
    reveal(trigger);
    trigger.focus({ preventScroll: true });
  }, [linked, isLinkedListed, visible]);

  const { compare } = new Intl.Collator(locale, { numeric: true });
  const plugins = installed.data
    ?.map((installation) => listedPlugin(installation, locale))
    .sort((a, b) => compare(a.name, b.name));
  const query = search.trim().toLowerCase();
  const shown = plugins?.filter(({ searchText }) => searchText.includes(query)) ?? [];
  const groups = [true, false]
    .map((isOwn) => ({ isOwn, plugins: shown.filter((plugin) => plugin.isOwn === isOwn) }))
    .filter((group) => group.plugins.length);
  const isMixed = plugins?.some(({ isOwn }) => isOwn !== plugins[0]!.isOwn) === true;
  const errorsOf = Map.groupBy(errors, ({ plugin }) => installationOf(plugin));
  const otherErrors = errors.filter(({ plugin }) => {
    const owner = installationOf(plugin);
    return !installed.data?.some(({ id }) => id === owner);
  });

  const backendOf = new Map(
    backends.data?.map(({ installationId, state }) => [installationId, state]),
  );

  const installing = states.get(INSTALLING);
  const concerned = task && "plugin" in task ? task : undefined;
  const latest =
    concerned &&
    (plugins?.find(({ installation }) => installation.id === concerned.plugin.installation.id) ??
      concerned.plugin);
  const command = latest && states.get(latest.installation.id);

  const begin = (kind: PluginTask, plugin: ListedPlugin, opener: HTMLElement) => {
    const { id } = plugin.installation;
    openedFrom(opener, triggers.current.get(id));
    commands.forget(id);
    setSaid(undefined);
    setTask({ kind, plugin });
  };
  // A dialog that makes way for the next one is closed as well.
  const close = () => setTask((current) => (current === task ? undefined : current));
  // The person may have gone on to something else before the answer came.
  const finish = (mine: Task, outcome: string, next?: Task) => {
    setTask((current) => (current === mine ? next : current));
    setSaid(outcome);
  };

  const beginInstallation = () => {
    commands.forget(INSTALLING);
    landing.current = undefined;
    setSaid(undefined);
    setTask({ kind: "install" });
  };
  const install = async (mine: Task, choice: PackageChoice, isolated: boolean) => {
    const settle = messages.beginOperation("packages", t("plugins.installing"), operations.signal);
    const show = (id?: string) => ({
      label: t("workspace.view.showPlugin"),
      open: (origin: HTMLElement) =>
        openWorkspaceSettingsPane(workspace, PLUGINS_PANE, origin, id && packageId(id)),
    });
    const stop = commands.subscribe(() => {
      const state = commands.snapshot().get(INSTALLING);
      if (state?.phase === "refused")
        settle?.({
          level: "warn",
          message: t("plugins.install.failed"),
          detail: failureText(state.error, "") || undefined,
        });
      if (state?.phase === "unanswered")
        settle?.({ level: "warn", message: t("common.commandUnknown"), action: show() });
    });
    const installation = await installPlugin(operations, choice, isolated).finally(stop);
    if (!installation) return;
    const { id, selected } = installation;
    const message = t("plugins.said.installed", { name: labelIn(locale, selected).name });
    settle?.({ level: "info", message, action: show(id) });
    landing.current = id;
    setNewest(id);
    setExpanded((ids) => new Set(ids).add(id));
    setSearch("");
    finish(mine, message);
  };

  return (
    <>
      <PendingCommands operations={operations} installations={installed.data} />
      <PinnedList
        controls={
          <FilterBar
            label={t("settings.pane.plugins")}
            search={
              <SearchField
                ref={field}
                aria-label={t("plugins.search")}
                placeholder={t("plugins.search")}
                clearLabel={t("common.clearSearch")}
                value={search}
                onValueChange={setSearch}
              />
            }
            actions={
              <Button ref={installButton} variant="primary" onClick={beginInstallation}>
                <Icon glyph={iconGlyph("plus")} size="sm" /> {t("plugins.install")}
              </Button>
            }
          />
        }
      >
        <Announcement>{said}</Announcement>
        {task?.kind !== "install" &&
          (installing?.phase === "running" ? (
            <Notice>{t("plugins.installing")}</Notice>
          ) : (
            <CommandNotice
              command={installing}
              title={t("plugins.install.failed")}
              remedy={{ label: t("common.close"), onClick: () => commands.forget(INSTALLING) }}
            />
          ))}
        {settlement?.failure && !installed.error && (
          <RealizationFailure failure={settlement.failure} />
        )}
        {settlement?.installations &&
          Array.from(settlement.failures, ([id, failure]) => (
            <RealizationFailure key={id} failure={failure} />
          ))}
        {linked && installed.isSuccess && !isLinkedListed && (
          <Notice status="warning">{t("plugins.gone")}</Notice>
        )}
        {installed.isPending && <SkeletonList label={t("common.loading")} />}
        {installed.error && (
          <Notice
            status="danger"
            title={t("plugins.unread")}
            action={{
              label: t("common.retry"),
              onClick: settlement?.failure?.retry ?? (() => void installed.refetch()),
              isPending: installed.isFetching,
            }}
          >
            {failureText(installed.error, t("common.failed"))}
          </Notice>
        )}
        {backends.error && !installed.error && (
          <Notice
            status="warning"
            title={t("plugins.backends.unread")}
            action={{
              label: t("common.retry"),
              onClick: () => void backends.refetch(),
              isPending: backends.isFetching,
            }}
          >
            {failureText(backends.error, t("common.failed"))}
          </Notice>
        )}
        {plugins && !groups.length && (
          <EmptyState
            icon={iconGlyph("plug")}
            size="compact"
            title={t(plugins.length ? "plugins.search.none" : "plugins.empty")}
            action={
              plugins.length > 0 && (
                <Button
                  variant="tertiary"
                  size="sm"
                  onClick={() => {
                    setSearch("");
                    field.current?.focus();
                  }}
                >
                  {t("common.clearSearch")}
                </Button>
              )
            }
          />
        )}
        {groups.map((group) => (
          <PanelSection
            key={String(group.isOwn)}
            title={isMixed && t(group.isOwn ? "plugins.group.own" : "plugins.group.flame")}
          >
            <RecordGroup variant="list">
              {group.plugins.map((plugin) => {
                const { installation, viewId, settingsId } = plugin;
                const { id } = installation;
                return (
                  <PluginRow
                    key={id}
                    plugin={plugin}
                    backend={backendOf.get(id)}
                    operations={operations}
                    command={states.get(id)}
                    errors={errorsOf.get(id) ?? []}
                    isExpanded={expanded.has(id)}
                    isInDialog={latest?.installation.id === id}
                    isNew={newest === id}
                    triggerRef={(trigger) => {
                      if (trigger) triggers.current.set(id, trigger);
                      else triggers.current.delete(id);
                    }}
                    onExpandedChange={(isExpanded) =>
                      setExpanded((ids) => {
                        const next = new Set(ids);
                        if (isExpanded) next.add(id);
                        else next.delete(id);
                        return next;
                      })
                    }
                    onOpenView={
                      viewId && viewIds.has(viewId)
                        ? (opener) => openWorkspaceView(workspace, viewId, opener)
                        : undefined
                    }
                    onOpenSettings={
                      settingsId && paneIds.has(settingsId)
                        ? (opener) => openWorkspaceSettingsPane(workspace, settingsId, opener)
                        : undefined
                    }
                    onTask={(kind, opener) => begin(kind, plugin, opener)}
                  />
                );
              })}
            </RecordGroup>
          </PanelSection>
        ))}
      </PinnedList>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("plugins.advanced")}
            {otherErrors.length > 0 && (
              <RecordMeta tone="danger">
                {t("plugins.errors", { count: otherErrors.length })}
              </RecordMeta>
            )}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            {plugins && <ProviderSelections plugins={plugins} operations={operations} />}
            <SharedEffectSettings />
            {otherErrors.length > 0 && <PluginErrors errors={otherErrors} areNamed />}
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      <DialogPresence>
        {task?.kind === "install" && (
          <InstallDialog
            installed={installed.data ?? []}
            command={installing}
            initialFocus={sought ? false : undefined}
            finalFocus={() =>
              (landing.current && triggers.current.get(landing.current)) || installButton.current
            }
            onEdit={() => commands.forget(INSTALLING)}
            onInstall={(choice, isolated) => void install(task, choice, isolated)}
            onClose={close}
          />
        )}
        {concerned && latest && (concerned.kind === "configure" || concerned.kind === "enable") && (
          <PluginSettingsDialog
            key={concerned.kind}
            installation={latest.installation}
            name={latest.name}
            runtime={
              process && !runtime.localWorkspaceAvailable()
                ? runtimeLocationLabel(runtime, process, t)
                : undefined
            }
            enables={concerned.kind === "enable"}
            command={command}
            finalFocus={finalFocus}
            onEdit={() => commands.forget(latest.installation.id)}
            onSave={async (request) => {
              const enable = concerned.kind === "enable";
              if (await configurePlugin(operations, latest.installation, request, { enable }))
                finish(
                  concerned,
                  enable
                    ? t("plugins.said.enabled", { name: latest.name })
                    : t("plugins.said.saved"),
                );
            }}
            onClose={close}
          />
        )}
        {concerned && latest && (concerned.kind === "update" || concerned.kind === "replace") && (
          <UpdateDialog
            plugin={latest}
            offered={concerned.plugin.installation.staged?.digest}
            isChosenHere={concerned.kind === "replace"}
            operations={operations}
            command={command}
            finalFocus={finalFocus}
            onDone={({ version, needsSettings }) =>
              finish(
                concerned,
                t("plugins.said.updated", { name: latest.name, version }),
                needsSettings ? { kind: "enable", plugin: latest } : undefined,
              )
            }
            onClose={close}
          />
        )}
        {concerned?.kind === "uninstall" && latest && (
          <ConfirmDialog
            open
            title={t("plugins.uninstall.title", { name: latest.name })}
            description={t("plugins.uninstall.body")}
            confirmLabel={t("plugins.uninstall")}
            cancelLabel={t("common.cancel")}
            destructive
            isPending={command?.phase === "running"}
            disabled={isHeld(command)}
            finalFocus={finalFocus}
            onConfirm={async () => {
              if (await uninstallPlugin(operations, latest.installation))
                finish(concerned, t("plugins.said.uninstalled", { name: latest.name }));
            }}
            onCancel={close}
          >
            <CommandNotice command={command} />
          </ConfirmDialog>
        )}
      </DialogPresence>
    </>
  );
}
