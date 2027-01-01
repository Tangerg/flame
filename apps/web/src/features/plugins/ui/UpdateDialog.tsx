import { useState } from "react";
import { Facts, FormDialog, Metadata, Notice, SkeletonText, type FormDialogProps } from "@flame/ui";
import { usePluginRelease, type PackageOperations } from "@/features/plugins/adapters/packages";
import type { PackageChoice } from "@/features/plugins/adapters/packageSource";
import {
  acceptRelease,
  discardRelease,
  DISTRIBUTION,
  settingsAfter,
  stageRelease,
} from "@/features/plugins/adapters/pluginTasks";
import type { CommandState } from "@/features/plugins/adapters/trackedCommands";
import { useLocale, useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { CommandNotice } from "./CommandNotice";
import { PackageSourceField } from "./PackageSourceField";
import { labelIn, releaseChanges, type ListedPlugin } from "./pluginPresentation";

/** Compares the release that waits with the one in use, and puts it in its place. */
export function UpdateDialog({
  plugin,
  offered,
  isChosenHere,
  closesPanels,
  operations,
  command,
  finalFocus,
  onDone,
  onClose,
}: {
  plugin: ListedPlugin;
  /** The digest of the release that waited before the dialog was opened. */
  offered: string | undefined;
  /** The dialog asks which release it should be. */
  isChosenHere: boolean;
  /** Panels of the plugin are open. */
  closesPanels: boolean;
  operations: PackageOperations;
  command: CommandState | undefined;
  finalFocus: FormDialogProps["finalFocus"];
  /** With settings to enter, the plugin is off until they are there. */
  onDone(outcome: { needsSettings: boolean }): void;
  onClose(): void;
}) {
  const t = useT();
  const locale = useLocale();
  const list = new Intl.ListFormat(locale);
  const [choice, setChoice] = useState<PackageChoice>();
  const [isStaged, setStaged] = useState(!isChosenHere);
  // What was agreed to stays in view until its answer is there.
  const [agreed, setAgreed] = useState<ListedPlugin>();
  const { installation, name } = agreed ?? plugin;
  const { enabled, id, management, release, selected } = installation;
  const waiting = isStaged ? installation.staged : undefined;
  const next = usePluginRelease(waiting && { installationId: id, release: waiting.digest });
  const isRunning = command?.phase === "running";
  const isHeld = isRunning || command?.phase === "unanswered";
  const changes = next.data && releaseChanges(release, next.data, locale);
  const { needed, forgotten } = next.data
    ? settingsAfter(installation, next.data)
    : { needed: [], forgotten: [] };
  const needsSettings = enabled && needed.length > 0;
  const isFlames = choice && !(choice instanceof File) && choice.catalogId === DISTRIBUTION;
  const refusal =
    choice &&
    !isStaged &&
    command?.phase === "refused" &&
    failureText(t, command.error, t("common.failed"));

  async function choose(next: PackageChoice | undefined) {
    setChoice(next);
    setStaged(false);
    operations.commands.forget(id);
    if (next) setStaged(await stageRelease(operations, installation, next));
  }

  async function accept() {
    setAgreed(plugin);
    if (await acceptRelease(operations, installation, waiting!.digest, { pause: needsSettings })) {
      onDone({ needsSettings });
    } else {
      setAgreed(undefined);
    }
  }

  function close() {
    const { distributionDigest, staged } = plugin.installation;
    // Flame's own release is there to be staged again. A catalog's waits for the next time.
    if (staged && (staged.digest !== offered || staged.digest === distributionDigest)) {
      void discardRelease(operations, plugin.installation);
    }
    onClose();
  }

  return (
    <FormDialog
      open
      title={t(isChosenHere ? "plugins.replace.title" : "plugins.update.title", { name })}
      feedback={!refusal && <CommandNotice command={command} />}
      submitLabel={t(isChosenHere ? "plugins.replace.submit" : "plugins.update")}
      cancelLabel={t("common.cancel")}
      isPending={isRunning}
      disabled={isHeld || !next.data}
      finalFocus={finalFocus}
      onSubmit={() => void accept()}
      onClose={close}
    >
      {isChosenHere && (
        <PackageSourceField
          value={choice}
          error={refusal}
          disabled={isHeld}
          isVersion
          offers={(entry) => entry.name === selected.name && entry.sha256 !== selected.digest}
          onValueChange={(next) => void choose(next)}
        />
      )}
      {(waiting ? next.isPending : isRunning) && <SkeletonText label={t("common.loading")} />}
      {next.error && (
        <Notice
          status="danger"
          action={{
            label: t("common.retry"),
            onClick: () => void next.refetch(),
            isPending: next.isFetching,
          }}
        >
          {failureText(t, next.error, t("common.failed"))}
        </Notice>
      )}
      {waiting && changes && (
        <>
          <Facts
            layout="rows"
            values={[
              [
                t("plugins.version"),
                selected.packageVersion === waiting.packageVersion
                  ? waiting.packageVersion
                  : `${selected.packageVersion} → ${waiting.packageVersion}`,
              ],
              ...changes.map(
                ({ kind, added, removed }) =>
                  [
                    t(`plugins.contents.${kind}`),
                    [
                      added.length && t("plugins.update.added", { names: list.format(added) }),
                      removed.length &&
                        t("plugins.update.removed", { names: list.format(removed) }),
                    ]
                      .filter(Boolean)
                      .join(" "),
                  ] as const,
              ),
            ]}
          />
          {!changes.length && <Metadata>{t("plugins.update.same")}</Metadata>}
          {isChosenHere && management === "distribution" && !isFlames && (
            <Metadata>{t("plugins.replace.leavesFlame")}</Metadata>
          )}
          {closesPanels && <Notice status="warning">{t("plugins.closesPanels")}</Notice>}
          {(needsSettings || forgotten.length > 0) && (
            <Notice status="warning">
              {t(needsSettings ? "plugins.update.asksFirst" : "plugins.update.forgets", {
                names: list.format(
                  [...new Set([...(needsSettings ? needed : []), ...forgotten])].map(
                    (input) => labelIn(locale, input).name,
                  ),
                ),
              })}
            </Notice>
          )}
        </>
      )}
    </FormDialog>
  );
}
