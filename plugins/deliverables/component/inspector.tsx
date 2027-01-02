import type { ReactNode } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  TextIndex,
  ResourceLink,
  Callout,
  Disclosure,
  Facts,
  formatBytes,
  Metadata,
} from "@flame/ui";
import type { Inspection } from "../contracts/content";
import { RevisionEditor } from "./revisionEditor";
import { formatTimestamp } from "./archive";
import { Findings } from "./findings";
import type { DeliverablesState } from "./useDeliverables";
import type { DocumentRead } from "./types";

function ProvenanceDisclosure({
  provenance,
  t,
}: {
  provenance: DocumentRead["revision"]["provenance"];
  t: Translate;
}) {
  return (
    <Disclosure summary={t("provenance.title")}>
      <Metadata>{t("provenance.help")}</Metadata>
      {provenance.sources.map((source, index) => (
        <ResourceLink
          key={index}
          title={source.title}
          uri={source.uri}
          description={source.note}
        />
      ))}
      <Facts
        values={[
          [
            t("provenance.assumptions"),
            provenance.assumptions.join("\n") || t("notRecorded"),
          ],
          [t("provenance.units"), provenance.units || t("notRecorded")],
          [
            t("provenance.reproduction"),
            provenance.reproduction || t("notRecorded"),
          ],
        ]}
      />
    </Disclosure>
  );
}

export function Inspector({
  state,
  document,
  inspection,
  dateTime,
  preview,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  inspection: { value?: Inspection; error?: unknown };
  dateTime: Intl.DateTimeFormat;
  preview?: ReactNode;
  t: Translate;
}) {
  const { catalog, catalogError, locale } = state;
  const { provenance, id: revision } = document.revision;
  return (
    <Disclosure summary={t("revision.tools")} keepMounted>
      <Facts
        values={[
          [
            t("revision.created"),
            formatTimestamp(document.revision.createdAt, dateTime),
          ],
          [
            t("revision.operation"),
            t(`operation.${document.revision.operation}`),
          ],
          [t("file.size"), formatBytes(locale, Number(document.revision.size))],
        ]}
      />
      {catalogError !== undefined && (
        <Callout kind="warning">{failureText(catalogError, t)}</Callout>
      )}
      {inspection.error !== undefined && (
        <Callout kind="warning">{failureText(inspection.error, t)}</Callout>
      )}
      {inspection.value && (
        <>
          <Disclosure defaultOpen summary={t("checks.title")}>
            <Findings
              inspection={inspection.value}
              onOpenCell={
                state.selection?.revision === revision
                  ? (object) =>
                      state.open({ id: document.document.id, revision, object })
                  : undefined
              }
              t={t}
            />
          </Disclosure>
          <Disclosure summary={t("content.title")} keepMounted>
            {inspection.value.truncated && (
              <Callout kind="note">{t("content.truncated")}</Callout>
            )}
            <TextIndex
              items={inspection.value.items}
              locale={locale}
              labels={{
                search: t("content.search"),
                clear: t("common.clearSearch"),
                empty: t("content.empty"),
                pages: t("content.paging"),
                previous: t("previous"),
                next: t("next"),
              }}
            />
          </Disclosure>
          <Disclosure summary={t("edit.title")} keepMounted>
            <RevisionEditor
              key={revision}
              state={state}
              document={document}
              inspection={inspection.value}
              catalog={catalog}
              t={t}
            />
          </Disclosure>
        </>
      )}
      {preview}
      <ProvenanceDisclosure provenance={provenance} t={t} />
    </Disclosure>
  );
}
