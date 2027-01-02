import { useRef, type Ref } from "react";
import { isErrorType } from "@flame/runtime-client";
import {
  Button,
  MoreMenu,
  Notice,
  RecordExcerpt,
  RecordMeta,
  RecordDisclosure,
  Switch,
  Tooltip,
} from "@flame/ui";
import type { BackendState } from "@flame/runtime-client/wire";
import type { PluginError } from "@/extensions/errors";
import type { PackageOperations } from "@/features/plugins/application/packages";
import {
  missingSettings,
  restartBackend,
  setPluginEnabled,
} from "@/features/plugins/application/pluginTasks";
import { isHeld, type CommandState } from "@/features/plugins/application/trackedCommands";
import { useT } from "@/lib/i18n/index";
import { Icon } from "@/ui/icons/index";
import { CommandNotice } from "./CommandNotice";
import { PluginDetails } from "./PluginDetails";
import type { ListedPlugin } from "./pluginPresentation";

export type PluginTask = "configure" | "enable" | "replace" | "uninstall";

function PluginProblem({
  plugin,
  backend,
  onReplace,
  onRestart,
}: {
  plugin: ListedPlugin;
  backend: BackendState | undefined;
  onReplace: ((opener: HTMLElement) => void) | undefined;
  onRestart: (() => void) | undefined;
}) {
  const t = useT();
  const { realization } = plugin.installation;
  if (realization === "unavailable") {
    return (
      <Notice
        status="danger"
        action={
          onReplace && {
            label: t("plugins.replace"),
            onClick: ({ currentTarget }) => onReplace(currentTarget),
          }
        }
      >
        {t("plugins.problem.files")}
      </Notice>
    );
  }
  if (realization === "unsupported") {
    return <Notice status="danger">{t("plugins.problem.unsupported")}</Notice>;
  }
  if (backend !== "failed") return null;
  return (
    <Notice
      status="danger"
      action={onRestart && { label: t("plugins.restart"), onClick: onRestart }}
    >
      {t("plugins.problem.stopped")}
    </Notice>
  );
}

export function PluginRow({
  plugin,
  backend,
  operations,
  command,
  errors,
  isExpanded,
  isInDialog,
  isNew,
  isUpdating,
  triggerRef,
  onExpandedChange,
  onOpenView,
  onOpenSettings,
  onTask,
  onUpdate,
}: {
  plugin: ListedPlugin;
  /** How its program is doing, if it has one and is enabled. */
  backend: BackendState | undefined;
  operations: PackageOperations;
  command: CommandState | undefined;
  /** What went wrong in its views. */
  errors: readonly PluginError[];
  isExpanded: boolean;
  /** Its dialog tells what became of its commands. */
  isInDialog: boolean;
  /** Installed a moment ago, and to be enabled next. */
  isNew: boolean;
  /** Takes up the release that waits, or is about to. */
  isUpdating: boolean;
  triggerRef: Ref<HTMLButtonElement>;
  onExpandedChange(isExpanded: boolean): void;
  onOpenView?(opener: HTMLElement): void;
  onOpenSettings?(opener: HTMLElement): void;
  onTask(task: PluginTask, opener: HTMLElement): void;
  onUpdate(opener: HTMLElement): void;
}) {
  const t = useT();
  const toggle = useRef<HTMLButtonElement>(null);
  const { description, installation, isConfigurable, isOwn, name, update } = plugin;
  const { enabled, selected } = installation;
  const held = isUpdating || isHeld(command) || operations.signal.aborted;
  const actions = t("plugins.actions", { name });
  const restart = () => void restartBackend(operations, installation);
  const settings = isConfigurable
    ? { hint: t("plugins.configure"), open: (opener: HTMLElement) => onTask("configure", opener) }
    : onOpenSettings && { hint: t("plugins.openSettings"), open: onOpenSettings };
  const setEnabled = (next: boolean) => {
    if (next && missingSettings(installation).length) return onTask("enable", toggle.current!);
    return setPluginEnabled(operations, installation, next);
  };
  return (
    <RecordDisclosure
      tabIndex={-1}
      open={isExpanded}
      onOpenChange={onExpandedChange}
      triggerRef={triggerRef}
      title={name}
      status={
        (isOwn || errors.length > 0) && (
          <>
            {isOwn && <RecordMeta>{selected.packageVersion}</RecordMeta>}
            {errors.length > 0 && (
              <RecordMeta tone="danger">{t("plugins.errors", { count: errors.length })}</RecordMeta>
            )}
          </>
        )
      }
      description={
        isExpanded
          ? description
          : description && <RecordExcerpt lines={1}>{description}</RecordExcerpt>
      }
      actions={
        <MoreMenu label={actions}>
          {onOpenView && <MoreMenu.Item label={t("plugins.open")} onAfterClose={onOpenView} />}
          {isConfigurable && onOpenSettings && (
            <MoreMenu.Item label={t("plugins.openSettings")} onAfterClose={onOpenSettings} />
          )}
          {(backend === "running" || backend === "failed") && (
            <MoreMenu.Item label={t("plugins.restart")} disabled={held} onAfterClose={restart} />
          )}
          <MoreMenu.Item
            label={t("plugins.replace")}
            disabled={held}
            onAfterClose={(opener) => onTask("replace", opener)}
          />
          <MoreMenu.Item
            label={t("plugins.uninstall")}
            variant="danger"
            disabled={held}
            onAfterClose={(opener) => onTask("uninstall", opener)}
          />
        </MoreMenu>
      }
      controls={
        <>
          {update && (
            <Button
              variant="tertiary"
              size="sm"
              isPending={isUpdating && command?.phase === "running"}
              disabled={held}
              onClick={(event) => onUpdate(event.currentTarget)}
            >
              {update.kind === "staged" && update.version !== selected.packageVersion
                ? t("plugins.updateTo", { version: update.version })
                : t("plugins.update")}
            </Button>
          )}
          {settings && (
            <Tooltip.Button
              aria-label={t("plugins.configure.title", { name })}
              hint={settings.hint}
              variant="ghost"
              size="sm"
              isIconOnly
              disabled={isConfigurable && held}
              onClick={(event) => settings.open(event.currentTarget)}
            >
              <Icon name="settings" />
            </Tooltip.Button>
          )}
          <Switch
            ref={toggle}
            aria-label={t("plugins.enable.title", { name })}
            checked={enabled}
            disabled={held}
            onCheckedChange={setEnabled}
          />
        </>
      }
      notice={
        <>
          {!isInDialog && (
            <CommandNotice
              command={command}
              remedy={
                command?.phase === "refused" && isErrorType(command.error, "config_invalid")
                  ? {
                      label: t("plugins.configure"),
                      onClick: ({ currentTarget }) => onTask("configure", currentTarget),
                    }
                  : undefined
              }
            />
          )}
          {isNew && !enabled && !command && (
            <Notice action={{ label: t("plugins.enable"), onClick: () => void setEnabled(true) }}>
              {t("plugins.installed.next")}
            </Notice>
          )}
          {!update && (
            <PluginProblem
              plugin={plugin}
              backend={backend}
              onReplace={held ? undefined : (opener) => onTask("replace", opener)}
              onRestart={held ? undefined : restart}
            />
          )}
        </>
      }
    >
      <PluginDetails plugin={plugin} operations={operations} errors={errors} isHeld={held} />
    </RecordDisclosure>
  );
}
