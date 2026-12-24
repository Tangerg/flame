import { useEffect, useRef, useState, type Ref } from "react";
import type { CatalogEntry } from "@flame/runtime-client/wire";
import { Button, FormField, Metadata, Select } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { tupleKey } from "@/lib/tupleKey";
import { DataError, HiddenFileInput } from "@/ui/index";
import type { PackageOperations } from "../adapters/packages";
import type { PackageChoice } from "../adapters/packageSource";

const entryKey = ({ catalogId, entryId, sha256 }: CatalogEntry) =>
  tupleKey(catalogId, entryId, sha256);

export function PackageSourceField({
  operations,
  value,
  disabled,
  onChange,
  fileTrigger,
}: {
  operations: PackageOperations;
  value?: PackageChoice;
  disabled: boolean;
  onChange: (value: PackageChoice) => void;
  fileTrigger?: Ref<HTMLButtonElement>;
}) {
  const t = useT();
  const file = useRef<HTMLInputElement>(null);
  const [read, setRead] = useState<{
    operations: PackageOperations;
    entries?: CatalogEntry[];
    error?: unknown;
  }>();
  useEffect(() => {
    const controller = new AbortController();
    const signal = AbortSignal.any([operations.signal, controller.signal]);
    void operations.track(async () => {
      try {
        const entries = await operations.plugins.catalog({}, signal).autoPagingToArray();
        if (!signal.aborted) setRead({ operations, entries: entries.filter((row) => row.trusted) });
      } catch (error) {
        if (!signal.aborted) setRead({ operations, error });
      }
    });
    return () => controller.abort();
  }, [operations]);
  const current = read?.operations === operations ? read : undefined;
  const entries = current?.entries ?? [];
  const catalog = value && !(value instanceof File) ? value : undefined;
  return (
    <>
      <FormField label={t("packages.source")}>
        <Select
          placeholder={t(current ? "packages.source" : "packages.loading")}
          disabled={disabled || !entries.length}
          value={catalog ? entryKey(catalog) : null}
          onValueChange={(id) => {
            const entry = entries.find((row) => entryKey(row) === id);
            if (entry) onChange(entry);
          }}
          options={entries.map((entry) => ({
            value: entryKey(entry),
            label: `${entry.name} · ${entry.version} · ${entry.catalogId}`,
          }))}
        />
      </FormField>
      {current?.error != null && <DataError failure={current.error} size="compact" />}
      <HiddenFileInput
        ref={file}
        accept=".zip,application/zip"
        onChange={(event) => {
          const archive = event.currentTarget.files?.[0];
          event.currentTarget.value = "";
          if (archive) onChange(archive);
        }}
      />
      <Button
        type="button"
        variant="tertiary"
        disabled={disabled}
        ref={fileTrigger}
        onClick={() => file.current?.click()}
      >
        {t("packages.zip")}
      </Button>
      {value && <Metadata>{value instanceof File ? value.name : value.sha256}</Metadata>}
    </>
  );
}
