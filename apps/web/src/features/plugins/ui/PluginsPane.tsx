import { use, useEffect, useEffectEvent, useRef, useState, useSyncExternalStore } from "react";
import {
  Announcement,
  AsyncContent,
  Button,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  handoffFocus,
  Icon,
  isConcealed,
  Notice,
  PanelSection,
  SearchList,
  RecordGroup,
  RecordMeta,
  reveal,
  SkeletonList,
  useContentVisible,
  useFocusReturn,
} from "@flame/ui";
import { usePluginErrorStore } from "@/extensions/errors";
import { useOnThisComputer, useRuntimeProcess } from "@/features/connection/public/runtime";
import { useRuntimeLocationLabel } from "@/features/connection/public/runtimeLocation";
import { useNotifications } from "@/features/notifications/public/notifier";
import type { PackageChoice } from "@/features/plugins/application/packageSource";
import {
  configurationId,
  installationOf,
  packageId,
  useBackends,
  usePackages,
  type PackageOperations,
  type PackageRealizationFailure,
} from "@/features/plugins/application/packages";
import {
  configurePlugin,
  INSTALLING,
  installPlugin,
  takeRelease,
  uninstallPlugin,
} from "@/features/plugins/application/pluginTasks";
import { isHeld } from "@/features/plugins/application/trackedCommands";
import { useInstalledPlugins } from "@/features/plugins/application/installedPluginsContext";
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
import { labelIn, listedPlugin, needsAttention, type ListedPlugin } from "./pluginPresentation";
import { PluginRow, type PluginTask } from "./PluginRow";
import { PluginSettingsDialog } from "./PluginSettingsDialog";
import { ProviderSelections } from "./ProviderSelections";
import { SharedEffectSettings } from "./SharedEffects";
import { UpdateDialog } from "./UpdateDialog";

type Task =
  | { kind: "install" }
  | { kind: PluginTask | "update"; plugin: ListedPlugin; closesPanels: boolean }
  /** Asked for with one press. The panels that are open would close. */
  | { kind: "takeUp"; plugins: readonly ListedPlugin[]; open: readonly ListedPlugin[] };

const GROUPS = [
  { id: "attention", title: "plugins.group.attention" },
  { id: "own", title: "plugins.group.own" },
  { id: "flame", title: "plugins.group.flame" },
  { id: "languages", title: "plugins.contents.languages" },
] as const;
type Group = (typeof GROUPS)[number]["id"];

const groupOf = ({ isLanguage, isOwn }: ListedPlugin): Group => {
  if (isOwn) return "own";
  return isLanguage ? "languages" : "flame";
};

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
  const onThisComputer = useOnThisComputer();
  const location = useRuntimeLocationLabel(useRuntimeProcess());
  const { messages } = useNotifications();
  const settlement = useInstalledPlugins().useSettlement();
  const reload = useInstalledPlugins().useReload();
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
  const [updating, setUpdating] = useState<ReadonlySet<string>>(() => new Set());
  const [places, setPlaces] = useState<ReadonlyMap<string, Group>>();
  const [isSettled, setIsSettled] = useState(false);
  const installButton = useRef<HTMLButtonElement>(null);
  const triggers = useRef(new Map<string, HTMLButtonElement>());
  const landing = useRef<string>(undefined);
  const { openedFrom, finalFocus } = useFocusReturn();

  // A refusal that has been seen is not worth coming back to.
  useEffect(
    () => () => {
      for (const subject of commands.snapshot().keys()) {
        commands.forget(subject);
      }
    },
    [commands],
  );

  const sought = use(SettingsFieldFocus)?.key === REQUIRE_ISOLATION_FIELD;
  if (sought && task?.kind !== "install") setTask({ kind: "install" });

  const visible = useContentVisible();
  const target = workspace.navigation.useViewTarget(WORKSPACE_SETTINGS_VIEW) ?? "";
  const linked = installationOf(target);
  const wantsSettings = !!linked && target === configurationId(linked);
  const [followed, setFollowed] = useState<string>();
  if (linked !== followed) {
    setFollowed(linked);
    if (linked) {
      setSearch("");
      setExpanded((ids) => new Set(ids).add(linked));
    }
  }

  const list = new Intl.ListFormat(locale);
  const { compare } = new Intl.Collator(locale, { numeric: true });
  const all = installed.data
    ?.map((installation) => listedPlugin(installation, locale))
    .sort((a, b) => compare(a.name, b.name));
  const backendOf = new Map(
    backends.data?.map(({ installationId, state }) => [installationId, state]),
  );
  // Settled once for each visit: a row must not move while it is dealt with.
  if (!visible && isSettled) setIsSettled(false);
  if (visible && !isSettled && all && !backends.isPending) {
    setPlaces(
      new Map(
        all.map((plugin) => {
          const { id } = plugin.installation;
          return [id, needsAttention(plugin, backendOf.get(id)) ? "attention" : groupOf(plugin)];
        }),
      ),
    );
    setIsSettled(true);
  }
  const plugins = places && all;
  const revealed = useRef<string>(undefined);
  const isLinkedListed = plugins?.some(({ installation }) => installation.id === linked);
  const placeOf = (plugin: ListedPlugin) => places!.get(plugin.installation.id) ?? groupOf(plugin);
  const isMixed = new Set(plugins?.map(placeOf)).size > 1;
  const query = search.trim().toLowerCase();
  const shown = plugins?.filter(({ searchText }) => searchText.includes(query)) ?? [];
  const groups = Map.groupBy(shown, placeOf);
  const errorsOf = Map.groupBy(errors, ({ plugin }) => installationOf(plugin));
  const otherErrors = errors.filter(({ plugin }) => {
    const owner = installationOf(plugin);
    return !installed.data?.some(({ id }) => id === owner);
  });

  const installing = states.get(INSTALLING);
  const concerned = task && "plugin" in task ? task : undefined;
  // A dialog acts on the version the person reviewed, even if the catalog has moved on.
  const command = concerned && states.get(concerned.plugin.installation.id);
  const dialogKey = concerned && `${concerned.kind}:${concerned.plugin.installation.id}`;

  const begin = (kind: PluginTask | "update", plugin: ListedPlugin, opener: HTMLElement) => {
    const { id } = plugin.installation;
    openedFrom(opener, triggers.current.get(id));
    commands.forget(id);
    setSaid(undefined);
    setTask({ kind, plugin, closesPanels: operations.holdsPanel(id) });
  };
  const openLinkedSettings = useEffectEvent((opener: HTMLElement) => {
    // The link has done its work, so that neither a reload nor the way back repeats it.
    workspace.navigation.replaceViewTarget(WORKSPACE_SETTINGS_VIEW, packageId(linked!));
    const plugin = plugins!.find(({ installation }) => installation.id === linked)!;
    if (plugin.isConfigurable && !isHeld(states.get(linked!))) begin("configure", plugin, opener);
  });
  useEffect(() => {
    if (!linked) revealed.current = undefined;
    if (!linked || !visible || !isLinkedListed) return;
    const trigger = triggers.current.get(linked);
    if (!trigger || isConcealed(trigger)) return;
    if (revealed.current !== linked) {
      revealed.current = linked;
      reveal(trigger);
      trigger.focus({ preventScroll: true });
    }
    if (wantsSettings) openLinkedSettings(trigger);
  }, [linked, wantsSettings, isLinkedListed, visible]);
  // A dialog that makes way for the next one is closed as well.
  const close = () => setTask((current) => (current === task ? undefined : current));
  // The person may have gone on to something else before the answer came.
  const finish = (mine: Task, outcome: string, next?: Task) => {
    setTask((current) => (current === mine ? next : current));
    setSaid(outcome);
  };

  const isUpdating = ({ installation }: ListedPlugin) => updating.has(installation.id);
  const outdated = (groups.get("attention") ?? []).filter(
    ({ update }) => update?.kind === "supplied",
  );
  const beginUpdate = (supplied: readonly ListedPlugin[], opener: HTMLElement) => {
    const trigger = triggers.current.get(supplied[0]!.installation.id);
    const open = supplied.filter(({ installation }) => operations.holdsPanel(installation.id));
    if (open.length) {
      openedFrom(opener, trigger);
      setTask({ kind: "takeUp", plugins: supplied, open });
      return;
    }
    handoffFocus(opener, trigger);
    void takeUp(supplied);
  };
  const takeUp = async (supplied: readonly ListedPlugin[]) => {
    setSaid(undefined);
    setUpdating((ids) => ids.union(new Set(supplied.map(({ installation }) => installation.id))));
    const updated: string[] = [];
    for (const plugin of supplied) {
      const { installation, name, update } = plugin;
      if (update?.kind !== "supplied") continue;
      const outcome = await takeRelease(operations, installation, update.choice);
      setUpdating((ids) => ids.difference(new Set([installation.id])));
      if (!outcome) continue;
      if (!outcome.staged) updated.push(name);
      else if (supplied.length === 1) {
        begin("update", listedPlugin(outcome, locale), triggers.current.get(installation.id)!);
      }
    }
    if (updated.length) setSaid(t("plugins.said.updated", { name: list.format(updated) }));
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
      if (state?.phase === "refused") {
        settle?.({
          level: "warn",
          message: t("plugins.install.failed"),
          detail: failureText(t, state.error, "") || undefined,
        });
      }
      if (state?.phase === "unanswered") {
        settle?.({ level: "warn", message: t("common.commandUnknown"), action: show() });
      }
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
      <SearchList
        label={t("settings.pane.plugins")}
        search={{
          label: t("plugins.search"),
          clearLabel: t("common.clearSearch"),
          value: search,
          onValueChange: setSearch,
        }}
        actions={
          <Button ref={installButton} variant="primary" onClick={beginInstallation}>
            <Icon glyph={iconGlyph("plus")} size="sm" /> {t("plugins.install")}
          </Button>
        }
        empty={
          !!plugins &&
          !groups.size && {
            icon: iconGlyph("plug"),
            title: t(plugins.length ? "plugins.search.none" : "plugins.empty"),
          }
        }
        feedback={
          <>
            {reload && !updating.size && (
              <Notice action={{ label: t("window.reload"), onClick: reload }}>
                {t("window.reload.panels")}
              </Notice>
            )}
            {task?.kind !== "install" &&
              (installing?.phase === "running" ? (
                <Notice>{t("plugins.installing")}</Notice>
              ) : (
                <CommandNotice
                  command={installing}
                  title={t("plugins.install.failed")}
                  dismiss={{
                    label: t("common.close"),
                    onClick: () => commands.forget(INSTALLING),
                  }}
                />
              ))}
          </>
        }
      >
        <Announcement>{said}</Announcement>
        {settlement?.failure && !installed.error && (
          <RealizationFailure failure={settlement.failure} />
        )}
        {settlement?.installations &&
          Array.from(settlement.failures, ([id, failure]) => (
            <RealizationFailure key={id} failure={failure} />
          ))}
        {linked && plugins && !isLinkedListed && (
          <Notice status="warning">{t("plugins.gone")}</Notice>
        )}
        <AsyncContent
          value={plugins}
          loading={<SkeletonList label={t("common.loading")} />}
          failure={
            installed.error
              ? {
                  title: t("plugins.unread"),
                  staleTitle: t("common.outOfDate"),
                  message: failureText(t, installed.error, t("common.failed")),
                  retry: {
                    label: t("common.retry"),
                    onClick: settlement?.failure?.retry ?? (() => void installed.refetch()),
                    isPending: installed.isFetching,
                    finalFocus: installButton,
                  },
                }
              : undefined
          }
        />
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
            {failureText(t, backends.error, t("common.failed"))}
          </Notice>
        )}

        {GROUPS.filter(({ id }) => groups.has(id)).map((group) => (
          <PanelSection
            key={group.id}
            title={(isMixed || group.id === "attention") && t(group.title)}
            actions={
              group.id === "attention"
                ? outdated.length > 1 && (
                    <Button
                      variant="tertiary"
                      size="sm"
                      isPending={outdated.every(isUpdating)}
                      disabled={outdated.some(isUpdating)}
                      onClick={(event) => beginUpdate(outdated, event.currentTarget)}
                    >
                      {t("plugins.updateAll")}
                    </Button>
                  )
                : undefined
            }
          >
            <RecordGroup variant="list">
              {groups.get(group.id)!.map((plugin) => {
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
                    isInDialog={concerned?.plugin.installation.id === id}
                    isNew={newest === id}
                    isUpdating={updating.has(id)}
                    triggerRef={(trigger) => {
                      if (trigger) {
                        triggers.current.set(id, trigger);
                      } else {
                        triggers.current.delete(id);
                      }
                    }}
                    onExpandedChange={(isExpanded) =>
                      setExpanded((ids) => {
                        const next = new Set(ids);
                        if (isExpanded) {
                          next.add(id);
                        } else {
                          next.delete(id);
                        }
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
                    onUpdate={(opener) => {
                      if (plugin.update?.kind === "supplied") {
                        beginUpdate([plugin], opener);
                      } else {
                        begin("update", plugin, opener);
                      }
                    }}
                  />
                );
              })}
            </RecordGroup>
          </PanelSection>
        ))}
      </SearchList>
      <Disclosure
        summary={
          <>
            {t("plugins.advanced")}
            {otherErrors.length > 0 && (
              <RecordMeta tone="danger">
                {t("plugins.errors", { count: otherErrors.length })}
              </RecordMeta>
            )}
          </>
        }
      >
        {plugins && <ProviderSelections plugins={plugins} operations={operations} />}
        <SharedEffectSettings />
        {otherErrors.length > 0 && <PluginErrors errors={otherErrors} areNamed />}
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
        {(concerned?.kind === "configure" || concerned?.kind === "enable") && (
          <PluginSettingsDialog
            key={dialogKey}
            installation={concerned.plugin.installation}
            name={concerned.plugin.name}
            runtime={onThisComputer ? undefined : location}
            enables={concerned.kind === "enable"}
            closesPanels={concerned.closesPanels}
            command={command}
            finalFocus={finalFocus}
            onEdit={() => commands.forget(concerned.plugin.installation.id)}
            onSave={async (request) => {
              const enable = concerned.kind === "enable";
              if (await configurePlugin(operations, request, { enable })) {
                finish(
                  concerned,
                  enable
                    ? t("plugins.said.enabled", { name: concerned.plugin.name })
                    : t("plugins.said.saved"),
                );
              }
            }}
            onClose={close}
          />
        )}
        {(concerned?.kind === "update" || concerned?.kind === "replace") && (
          <UpdateDialog
            key={dialogKey}
            plugin={concerned.plugin}
            isChosenHere={concerned.kind === "replace"}
            closesPanels={concerned.closesPanels}
            operations={operations}
            command={command}
            finalFocus={finalFocus}
            onDone={(enable) =>
              finish(
                concerned,
                t("plugins.said.updated", { name: concerned.plugin.name }),
                enable ? { kind: "enable", plugin: enable, closesPanels: false } : undefined,
              )
            }
            onClose={close}
          />
        )}
        {task?.kind === "takeUp" && (
          <ConfirmDialog
            open
            title={
              task.plugins.length > 1
                ? t("plugins.updateAll")
                : t("plugins.update.title", { name: task.plugins[0]!.name })
            }
            description={
              task.plugins.length > 1
                ? t("plugins.closesPanels.many", {
                    names: list.format(task.open.map(({ name }) => name)),
                  })
                : t("plugins.closesPanels")
            }
            confirmLabel={t("plugins.update")}
            cancelLabel={t("common.cancel")}
            finalFocus={finalFocus}
            onConfirm={() => {
              close();
              void takeUp(task.plugins);
            }}
            onCancel={close}
          />
        )}
        {concerned?.kind === "uninstall" && (
          <ConfirmDialog
            open
            title={t("plugins.uninstall.title", { name: concerned.plugin.name })}
            description={t("plugins.uninstall.body")}
            confirmLabel={t("plugins.uninstall")}
            cancelLabel={t("common.cancel")}
            destructive
            isPending={command?.phase === "running"}
            disabled={isHeld(command)}
            finalFocus={finalFocus}
            onConfirm={async () => {
              if (await uninstallPlugin(operations, concerned.plugin.installation)) {
                finish(concerned, t("plugins.said.uninstalled", { name: concerned.plugin.name }));
              }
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
