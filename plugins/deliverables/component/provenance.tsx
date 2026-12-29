import type { Translate } from "@flame/component-sdk";
import {
  Disclosure,
  FieldList,
  FormField,
  FormRow,
  Metadata,
  RecordBody,
  TextArea,
  Input,
} from "@flame/ui";
import { LIMITS } from "../contracts/limits";
import type { Provenance } from "./types";

export function Source({ label, value }: { label: string; value: string }) {
  return (
    <Disclosure summary={label}>
      <RecordBody>{value}</RecordBody>
    </Disclosure>
  );
}

export function ProvenanceEditor({
  value,
  change,
  disabled,
  t,
}: {
  value: Provenance;
  change(value: Provenance): void;
  disabled: boolean;
  t: Translate;
}) {
  return (
    <Disclosure summary={t("provenance.title")} keepMounted>
      <Metadata>{t("provenance.help")}</Metadata>
      <FieldList
        rows={value.sources}
        maxRows={LIMITS.provenanceSources}
        disabled={disabled}
        addLabel={t("source.add")}
        removeLabel={(position) => t("source.remove", { position })}
        createRow={() => ({ title: "", uri: "", note: "" })}
        onRowsChange={(sources) => change({ ...value, sources })}
      >
        {(source, update) => (
          <>
            <FormRow>
              <FormField label={t("source.title")}>
                <Input
                  value={source.title}
                  disabled={disabled}
                  onChange={(event) =>
                    update({ ...source, title: event.target.value })
                  }
                />
              </FormField>
              <FormField label={t("source.uri")}>
                <Input
                  value={source.uri}
                  disabled={disabled}
                  onChange={(event) =>
                    update({ ...source, uri: event.target.value })
                  }
                />
              </FormField>
            </FormRow>
            <FormField label={t("source.note")}>
              <TextArea
                value={source.note}
                disabled={disabled}
                onChange={(event) =>
                  update({ ...source, note: event.target.value })
                }
              />
            </FormField>
          </>
        )}
      </FieldList>
      <FormField label={t("provenance.assumptions")}>
        <TextArea
          value={value.assumptions.join("\n")}
          disabled={disabled}
          onChange={(event) =>
            change({
              ...value,
              assumptions: event.target.value.split("\n"),
            })
          }
        />
      </FormField>
      <FormField label={t("provenance.units")}>
        <Input
          value={value.units}
          disabled={disabled}
          onChange={(event) => change({ ...value, units: event.target.value })}
        />
      </FormField>
      <FormField label={t("provenance.reproduction")}>
        <TextArea
          value={value.reproduction}
          disabled={disabled}
          onChange={(event) =>
            change({ ...value, reproduction: event.target.value })
          }
        />
      </FormField>
    </Disclosure>
  );
}

export function cleanProvenance(value: Provenance): Provenance {
  return {
    ...value,
    assumptions: value.assumptions.filter((item) => item.trim().length),
  };
}
