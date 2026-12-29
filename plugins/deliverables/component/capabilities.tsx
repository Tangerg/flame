import type { Translate } from "@flame/component-sdk";
import { Callout, Disclosure, Facts, Metadata } from "@flame/ui";
import {
  formatCatalogSchema,
  inspectionSchema,
  type Inspection,
} from "../contracts/content";
import {
  ENGINE_SETTINGS,
  OFFICE_PREVIEW_TOOLS,
  PDF_PREVIEW_TOOLS,
  engineCatalogSchema,
  type EngineCatalog,
} from "../contracts/evidence";
import type { METHODS } from "../contracts/methods";
import type { MethodOutputs } from "./methods.generated";
import { Source } from "./provenance";
import type { DocumentRead } from "./types";

export function readCatalog(value?: MethodOutputs[typeof METHODS.catalog]) {
  if (!value) return {};
  try {
    return {
      catalog: {
        ...formatCatalogSchema.parse(JSON.parse(value.formatsJSON)),
        engines: engineCatalogSchema.parse(JSON.parse(value.enginesJSON)),
      },
    };
  } catch (error) {
    return { error };
  }
}

export function previewSetup(
  engines: EngineCatalog | undefined,
  pdf: boolean,
  locale: string,
  t: Translate,
) {
  const required = pdf ? PDF_PREVIEW_TOOLS : OFFICE_PREVIEW_TOOLS;
  const missing = required.filter(
    (name) => !engines?.configuration[ENGINE_SETTINGS[name]],
  );
  if (!missing.length) return t("preview.checkPaths");
  const tools = new Intl.ListFormat(locale).format(
    missing.map((name) => (name === "office" ? "LibreOffice" : name)),
  );
  return t(pdf ? "preview.setupPdf" : "capabilities.setup", { tools });
}

export function inspectRevision(document: DocumentRead | undefined): {
  value?: Inspection;
  error?: unknown;
} {
  if (!document) return {};
  try {
    const value = inspectionSchema.parse(JSON.parse(document.inspectionJSON));
    if (value.format !== document.revision.format) {
      throw new Error(
        "deliverables: inspection format differs from its native revision",
      );
    }
    return { value };
  } catch (error) {
    return { error };
  }
}

export function Capabilities({
  catalog,
  limits,
  locale,
  t,
}: {
  catalog: ReturnType<typeof readCatalog>["catalog"];
  limits?: string;
  locale: string;
  t: Translate;
}) {
  return (
    <Disclosure summary={t("capabilities.title")}>
      {catalog?.engines && (
        <>
          <Facts
            values={[
              [t("preview.platform"), catalog.engines.platform],
              [
                t("capabilities.configured"),
                t(catalog.engines.configured ? "yes" : "no"),
              ],
            ]}
          />
          {!catalog.engines.configured && (
            <Callout kind="note">
              {previewSetup(catalog.engines, false, locale, t)}
            </Callout>
          )}
          <Source
            label={t("capabilities.engines")}
            value={JSON.stringify(catalog.engines.configuration, null, 2)}
          />
          {catalog.engines.limitations.map((limitation) => (
            <Metadata key={limitation}>{limitation}</Metadata>
          ))}
        </>
      )}
      {catalog?.formats.map((entry) => (
        <Disclosure key={entry.format} summary={t(`format.${entry.format}`)}>
          {entry.limitations.map((limitation) => (
            <Metadata key={limitation}>{limitation}</Metadata>
          ))}
          {entry.createSchemaJSON && (
            <Source label={t("author.schema")} value={entry.createSchemaJSON} />
          )}
          <Source label={t("edit.schema")} value={entry.editSchemaJSON} />
        </Disclosure>
      ))}
      {limits !== undefined && (
        <Source label={t("capabilities.limits")} value={limits} />
      )}
    </Disclosure>
  );
}
