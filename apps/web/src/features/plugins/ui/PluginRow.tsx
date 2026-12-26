import { useRef, type Ref } from "react";
import * as stylex from "@stylexjs/stylex";
import { isErrorType } from "@flame/runtime-client";
import {
  Button,
  Disclosure,
  Dropdown,
  Icon,
  ListRow,
  Notice,
  RecordExcerpt,
  RecordMeta,
  RecordSummary,
  Switch,
} from "@flame/ui";
import { layout } from "@flame/ui/tokens.stylex";
import type { BackendState } from "@flame/runtime-client/wire";
import type { PluginError } from "@/extensions/errors";
import type { PackageOperations } from "@/features/plugins/adapters/packages";
import {
  DISTRIBUTION,
  restartBackend,
  setPluginEnabled,
  stageRelease,
} from "@/features/plugins/adapters/pluginTasks";
import { isHeld, type CommandState } from "@/features/plugins/adapters/trackedCommands";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";
import { CommandNotice } from "./CommandNotice";
import { PluginDetails } from "./PluginDetails";
import { missingSettings, type ListedPlugin } from "./pluginPresentation";

const styles = stylex.create({
  // They take the next line together.
  actions: {
    display: "flex",
    alignItems: "center",
    gap: layout.controlGap,
    marginInlineStart: "auto",
  },
});

export type PluginTask = "configure" | "enable" | "update" | "replace" | "uninstall";

// The refusals that filled-in settings answer.
const NEEDS_SETTINGS = ["grant_required", "config_invalid"] as const;

/** The release that waits to be accepted. One of Flame's own is still to be fetched. */
function waitingUpdate({ installation }: ListedPlugin) {
  const { distributionDigest, management, selected, source, staged } = installation;
  if (staged) return { version: staged.packageVersion };
  if (
    management !== "distribution" ||
    source.kind !== "catalog" ||
    !distributionDigest ||
    distributionDigest === selected.digest
  )
    return undefined;
  const { entryId } = source;
  return { choice: { catalogId: DISTRIBUTION, entryId, sha256: distributionDigest } };
}

function PluginProblem({
  plugin,
  backend,
  onRestart,
}: {
  plugin: ListedPlugin;
  backend: BackendState | undefined;
  onRestart: (() => void) | undefined;
}) {
  const t = useT();
  const { realization } = plugin.installation;
  if (realization === "unavailable")
    return <Notice status="danger">{t("plugins.problem.files")}</Notice>;
  if (realization === "unsupported")
    return <Notice status="danger">{t("plugins.problem.unsupported")}</Notice>;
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
  triggerRef,
  onExpandedChange,
  onOpenView,
  onOpenSettings,
  onTask,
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
  triggerRef: Ref<HTMLButtonElement>;
  onExpandedChange(isExpanded: boolean): void;
  onOpenView?(opener: HTMLElement): void;
  onOpenSettings?(opener: HTMLElement): void;
  onTask(task: PluginTask, opener: HTMLElement): void;
}) {
  const t = useT();
  const menu = useRef<HTMLButtonElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const { description, installation, isOwn, name } = plugin;
  const { enabled, release, selected } = installation;
  const held = isHeld(command) || operations.signal.aborted;
  const update = waitingUpdate(plugin);
  const actions = t("plugins.actions", { name });
  const configurable = release.inputs.length + release.skills.length > 0;
  const restart = () => void restartBackend(operations, installation);
  const setEnabled = (next: boolean) => {
    if (next && missingSettings(installation).length) return onTask("enable", toggle.current!);
    return setPluginEnabled(operations, installation, next);
  };
  return (
    <ListRow tabIndex={-1}>
      <Disclosure open={isExpanded} onOpenChange={onExpandedChange}>
        <Disclosure.Heading>
          <Disclosure.Trigger ref={triggerRef}>
            <RecordSummary
              title={name}
              status={
                (isOwn || errors.length > 0) && (
                  <>
                    {isOwn && <RecordMeta>{selected.packageVersion}</RecordMeta>}
                    {errors.length > 0 && (
                      <RecordMeta tone="danger">
                        {t("plugins.errors", { count: errors.length })}
                      </RecordMeta>
                    )}
                  </>
                )
              }
              description={
                isExpanded
                  ? description
                  : description && <RecordExcerpt lines={1}>{description}</RecordExcerpt>
              }
            />
            <Disclosure.Indicator />
          </Disclosure.Trigger>
          <div {...stylex.props(styles.actions)}>
            {update && (
              <Button
                variant="tertiary"
                size="sm"
                disabled={held}
                onClick={(event) => {
                  if (update.choice) void stageRelease(operations, installation, update.choice);
                  onTask("update", event.currentTarget);
                }}
              >
                {update.version && update.version !== selected.packageVersion
                  ? t("plugins.updateTo", { version: update.version })
                  : t("plugins.update")}
              </Button>
            )}
            <Switch
              ref={toggle}
              aria-label={t("plugins.enable.title", { name })}
              checked={enabled}
              disabled={held}
              onCheckedChange={setEnabled}
            />
            <Dropdown>
              <Button ref={menu} aria-label={actions} variant="ghost" isIconOnly>
                <Icon glyph={iconGlyph("more")} />
              </Button>
              <Dropdown.Popover placement="bottom end" aria-label={actions}>
                <Dropdown.Menu>
                  {onOpenView && (
                    <Dropdown.Item onAfterClose={() => onOpenView(menu.current!)}>
                      {t("plugins.open")}
                    </Dropdown.Item>
                  )}
                  {onOpenSettings && (
                    <Dropdown.Item onAfterClose={() => onOpenSettings(menu.current!)}>
                      {t("plugins.openSettings")}
                    </Dropdown.Item>
                  )}
                  {configurable && (
                    <Dropdown.Item
                      disabled={held}
                      onAfterClose={() => onTask("configure", menu.current!)}
                    >
                      {t("plugins.configure")}
                    </Dropdown.Item>
                  )}
                  {(backend === "running" || backend === "failed") && (
                    <Dropdown.Item disabled={held} onAfterClose={restart}>
                      {t("plugins.restart")}
                    </Dropdown.Item>
                  )}
                  <Dropdown.Item
                    disabled={held}
                    onAfterClose={() => onTask("replace", menu.current!)}
                  >
                    {t("plugins.replace")}
                  </Dropdown.Item>
                  <Dropdown.Item
                    variant="danger"
                    disabled={held}
                    onAfterClose={() => onTask("uninstall", menu.current!)}
                  >
                    {t("plugins.uninstall")}
                  </Dropdown.Item>
                </Dropdown.Menu>
              </Dropdown.Popover>
            </Dropdown>
          </div>
        </Disclosure.Heading>
        {!isInDialog && (
          <CommandNotice
            command={command}
            remedy={
              command?.phase === "refused" &&
              NEEDS_SETTINGS.some((code) => isErrorType(command.error, code))
                ? {
                    label: t("plugins.configure"),
                    onClick: () => onTask("configure", menu.current!),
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
        <PluginProblem plugin={plugin} backend={backend} onRestart={held ? undefined : restart} />
        <Disclosure.Content>
          <Disclosure.Body>
            <PluginDetails plugin={plugin} operations={operations} errors={errors} isHeld={held} />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </ListRow>
  );
}
