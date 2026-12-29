import { useRef, useState, type ReactNode } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  ResultPager,
  resultPage,
  ResourceLink,
  Callout,
  Disclosure,
  Facts,
  formatBytes,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordDisclosure,
  SearchField,
  ListRow,
} from "@flame/ui";
import type { Inspection } from "../contracts/content";
import { RevisionEditor } from "./revisionEditor";
import { formatTimestamp } from "./archive";
import { Findings } from "./findings";
import type { DeliverablesState } from "./useDeliverables";
import type { DocumentRead } from "./types";

function StructuredContent({
  inspection,
  locale,
  t,
}: {
  inspection: Inspection;
  locale: string;
  t: Translate;
}) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const first = useRef<HTMLButtonElement>(null);
  const query = inlineContent(search).toLocaleLowerCase();
  const rows = inspection.items.filter(
    (item) =>
      !query ||
      inlineContent(`${item.id} ${item.text}`)
        .toLocaleLowerCase()
        .includes(query),
  );
  const { items: shown, controls } = resultPage({
    items: rows,
    page,
    size: 25,
    locale,
    first,
    onPageChange: setPage,
  });
  return (
    <Disclosure summary={t("content.title")} keepMounted>
      <Metadata>{t("content.help")}</Metadata>
      {inspection.truncated && (
        <Callout kind="note">{t("content.truncated")}</Callout>
      )}
      <SearchField
        aria-label={t("content.search")}
        clearLabel={t("common.clearSearch")}
        value={search}
        onValueChange={(value) => {
          setSearch(value);
          setPage(0);
        }}
      />
      <RecordGroup variant="list" hidden={!shown.length}>
        {shown.map((item, index) => {
          const preview = contentPreview(item.text);
          const identity = `${item.kind} · ${item.id}`;
          return (
            <ListRow key={item.id}>
              <RecordDisclosure
                triggerRef={index === 0 ? first : undefined}
                title={preview || identity}
                description={preview ? identity : undefined}
              >
                <RecordBody>{item.text}</RecordBody>
              </RecordDisclosure>
            </ListRow>
          );
        })}
      </RecordGroup>
      {!shown.length && <Metadata>{t("content.empty")}</Metadata>}
      <ResultPager
        label={t("content.paging")}
        labels={{ previous: t("previous"), next: t("next") }}
        {...controls}
      />
    </Disclosure>
  );
}

function contentPreview(value: string): string {
  const text = inlineContent(value);
  const segments = Array.from(
    new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(text),
  );
  const boundary = segments[160]?.index;
  return boundary === undefined ? text : `${text.slice(0, boundary)}…`;
}

function inlineContent(value: string): string {
  return value.replace(/\s+/gu, " ").trim();
}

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
          <StructuredContent
            inspection={inspection.value}
            t={t}
            locale={locale}
          />
          <RevisionEditor
            state={state}
            document={document}
            inspection={inspection.value}
            catalog={catalog}
            t={t}
          />
        </>
      )}
      {preview}
      <ProvenanceDisclosure provenance={provenance} t={t} />
    </Disclosure>
  );
}
