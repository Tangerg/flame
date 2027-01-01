import type { CatalogEntry } from "@flame/runtime-client/wire";
import { ImportField, FormField, Notice, Select } from "@flame/ui";
import { usePluginCatalog } from "@/features/plugins/application/packages";
import type { PackageChoice } from "@/features/plugins/application/packageSource";
import { DISTRIBUTION } from "@/features/plugins/application/pluginTasks";
import { useLocale, useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { tupleKey } from "@/lib/tupleKey";
import { labelIn } from "./pluginPresentation";

const entryKey = ({ catalogId, entryId, sha256 }: Exclude<PackageChoice, File>) =>
  tupleKey(catalogId, entryId, sha256);

/** One package, from a file or from what the trusted catalogs offer. */
export function PackageSourceField({
  value,
  error,
  offers,
  isVersion = false,
  disabled,
  onValueChange,
}: {
  value: PackageChoice | undefined;
  /** Why the chosen package cannot be used. */
  error?: string | false;
  offers(entry: CatalogEntry): boolean;
  /** All that is offered is one plugin, so its name tells nothing apart. */
  isVersion?: boolean;
  disabled: boolean;
  onValueChange(choice: PackageChoice | undefined): void;
}) {
  const t = useT();
  const locale = useLocale();
  const catalog = usePluginCatalog();
  const entries = catalog.data?.filter(offers) ?? [];
  const file = value instanceof File ? value : undefined;
  const entry = value instanceof File ? undefined : value;
  const chosen = entry && entries.find((row) => entryKey(row) === entryKey(entry));
  return (
    <>
      {catalog.error && (
        <Notice
          status="warning"
          title={t("plugins.catalog.unread")}
          action={{
            label: t("common.retry"),
            onClick: () => void catalog.refetch(),
            isPending: catalog.isFetching,
          }}
        >
          {failureText(t, catalog.error, t("common.failed"))}
        </Notice>
      )}
      <ImportField
        label={t("plugins.file")}
        error={file && error}
        labels={{
          choose: t("plugins.file.choose"),
          remove: t("common.removeFile"),
          drop: t("common.file.drop"),
          unavailable: t("common.file.unavailable"),
          single: t("common.file.single"),
          unsupported: t("common.file.unsupported"),
        }}
        accept=".zip,application/zip"
        locale={locale}
        disabled={disabled}
        value={file}
        onValueChange={onValueChange}
      />
      {entries.length > 0 && (
        <FormField
          label={t("plugins.catalog")}
          hint={!isVersion && chosen && labelIn(locale, chosen).description}
          error={entry && error}
        >
          <Select
            placeholder={t(isVersion ? "plugins.catalog.chooseVersion" : "plugins.catalog.choose")}
            search={{ label: t("plugins.search"), empty: t("plugins.search.none") }}
            disabled={disabled}
            value={entry ? entryKey(entry) : null}
            onValueChange={(key) => onValueChange(entries.find((row) => entryKey(row) === key))}
            options={entries.map((row) => ({
              value: entryKey(row),
              label: [
                !isVersion && labelIn(locale, row).name,
                row.version,
                row.catalogId === DISTRIBUTION ? isVersion && "Flame" : row.catalogId,
              ]
                .filter(Boolean)
                .join(" · "),
            }))}
          />
        </FormField>
      )}
    </>
  );
}
