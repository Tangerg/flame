import { useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Facts, FormField, Notice, Select, type SelectOption } from "@flame/ui";
import type { PluginError } from "@/extensions/errors";
import { usePluginCatalog, type PackageOperations } from "@/features/plugins/application/packages";
import {
  DISTRIBUTION,
  followedCatalog,
  followUpdates,
} from "@/features/plugins/application/pluginTasks";
import { useLocale, useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { PluginErrors } from "./PluginErrors";
import { PluginInternals } from "./PluginInternals";
import { releaseContents, type ListedPlugin } from "./pluginPresentation";

const styles = stylex.create({
  policy: { maxWidth: "24rem" },
});

const NEVER = "";
// Only a finished version can follow a catalog.
const FINISHED = /^\d+\.\d+\.\d+$/;

/** Where updates come from, as far as there is a choice. */
function UpdatePolicy({
  plugin: { installation },
  operations,
  isHeld,
}: {
  plugin: ListedPlugin;
  operations: PackageOperations;
  isHeld: boolean;
}) {
  const t = useT();
  const catalog = usePluginCatalog();
  const [picked, setPicked] = useState<string>();
  const { distributionDigest, selected } = installation;
  const followed = followedCatalog(installation);
  const catalogs = new Set(
    catalog.data?.flatMap(({ name, catalogId }) => (name === selected.name ? [catalogId] : [])),
  );
  if (followed) catalogs.add(followed);
  catalogs.delete(DISTRIBUTION);
  const options: SelectOption<string>[] = [
    ...(followed === DISTRIBUTION || distributionDigest
      ? [{ value: DISTRIBUTION, label: t("plugins.updates.flame") }]
      : []),
    ...Array.from(catalogs, (id) => ({
      value: id,
      label: t("plugins.updates.catalog", { catalog: id }),
      disabled: !FINISHED.test(selected.packageVersion),
    })),
    { value: NEVER, label: t("plugins.updates.never") },
  ];
  return (
    <>
      {catalog.error && (
        <Notice
          status="warning"
          action={{
            label: t("common.retry"),
            onClick: () => void catalog.refetch(),
            isPending: catalog.isFetching,
          }}
        >
          {failureText(t, catalog.error, t("common.failed"))}
        </Notice>
      )}
      {options.length > 1 && (
        <div {...stylex.props(styles.policy)}>
          <FormField
            label={t("plugins.updates")}
            hint={followed === DISTRIBUTION && !distributionDigest && t("plugins.updates.ended")}
          >
            <Select
              disabled={isHeld}
              value={(isHeld ? picked : undefined) ?? followed ?? NEVER}
              onValueChange={(id) => {
                setPicked(id);
                void followUpdates(operations, installation, id || null).finally(() =>
                  setPicked(undefined),
                );
              }}
              options={options}
            />
          </FormField>
        </div>
      )}
    </>
  );
}

export function PluginDetails({
  plugin,
  operations,
  errors,
  isHeld,
}: {
  plugin: ListedPlugin;
  operations: PackageOperations;
  errors: readonly PluginError[];
  isHeld: boolean;
}) {
  const t = useT();
  const locale = useLocale();
  const { installation, isOwn } = plugin;
  const { release, selected, source } = installation;
  const { omissions } = release;
  const list = new Intl.ListFormat(locale);
  return (
    <>
      {omissions.skills.map(({ name, reason }) => (
        <Notice key={name} status="warning">
          {t("plugins.omittedSkill", { name, reason })}
        </Notice>
      ))}
      <Facts
        layout="rows"
        values={[
          [t("plugins.version"), isOwn ? null : selected.packageVersion],
          ...releaseContents(release, locale).map(
            ({ kind, names }) => [t(`plugins.contents.${kind}`), list.format(names)] as const,
          ),
          [
            t("plugins.source"),
            isOwn
              ? source.kind === "catalog"
                ? source.catalogId
                : t("plugins.source.file")
              : null,
          ],
          [t("plugins.isolation"), selected.isolated ? t("plugins.isolated") : null],
          [
            t("plugins.ignoredFields"),
            omissions.fields.length > 0 ? list.format(omissions.fields) : null,
          ],
        ]}
      />
      <UpdatePolicy plugin={plugin} operations={operations} isHeld={isHeld} />
      {errors.length > 0 && <PluginErrors errors={errors} />}
      <PluginInternals installation={installation} operations={operations} />
    </>
  );
}
