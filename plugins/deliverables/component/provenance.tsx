import { type Translate } from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  FormActions,
  FormField,
  FormRow,
  Metadata,
  RecordBody,
  RecordGroup,
  TextArea,
  Input,
} from "@flame/ui";
import { LIMITS } from "../contracts/limits";
import { type Provenance } from "./types";

export function Source({ label, value }: { label: string; value: string }) {
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {label}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <RecordBody>{value}</RecordBody>
        </Disclosure.Body>
      </Disclosure.Content>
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
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("provenance.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content keepMounted>
        <Disclosure.Body>
          <Metadata>{t("provenance.help")}</Metadata>
          {value.sources.map((source, index) => (
            <RecordGroup key={index}>
              <FormRow>
                <FormField label={t("source.title")}>
                  <Input
                    value={source.title}
                    disabled={disabled}
                    onChange={(event) =>
                      change({
                        ...value,
                        sources: value.sources.map((item, at) =>
                          at === index
                            ? { ...item, title: event.target.value }
                            : item,
                        ),
                      })
                    }
                  />
                </FormField>
                <FormField label={t("source.uri")}>
                  <Input
                    value={source.uri}
                    disabled={disabled}
                    onChange={(event) =>
                      change({
                        ...value,
                        sources: value.sources.map((item, at) =>
                          at === index
                            ? { ...item, uri: event.target.value }
                            : item,
                        ),
                      })
                    }
                  />
                </FormField>
              </FormRow>
              <FormField label={t("source.note")}>
                <TextArea
                  value={source.note}
                  disabled={disabled}
                  onChange={(event) =>
                    change({
                      ...value,
                      sources: value.sources.map((item, at) =>
                        at === index
                          ? { ...item, note: event.target.value }
                          : item,
                      ),
                    })
                  }
                />
              </FormField>
              <Button
                disabled={disabled}
                onClick={() =>
                  change({
                    ...value,
                    sources: value.sources.filter((_, at) => at !== index),
                  })
                }
                variant="ghost"
              >
                {t("source.remove")}
              </Button>
            </RecordGroup>
          ))}
          <FormActions label={t("source.add")}>
            <Button
              disabled={
                disabled || value.sources.length >= LIMITS.provenanceSources
              }
              onClick={() =>
                change({
                  ...value,
                  sources: [...value.sources, { title: "", uri: "", note: "" }],
                })
              }
              variant="ghost"
            >
              {t("source.add")}
            </Button>
          </FormActions>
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
              onChange={(event) =>
                change({ ...value, units: event.target.value })
              }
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
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function cleanProvenance(value: Provenance): Provenance {
  return {
    ...value,
    assumptions: value.assumptions.filter((item) => item.trim().length),
  };
}
