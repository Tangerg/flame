import { useState, type ReactNode } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  Disclosure,
  Facts,
  formatBytes,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordSummary,
  SearchField,
  Select,
  Toolbar,
  ListRow,
} from "@flame/ui";
import { type FormatCatalog, type Inspection } from "../contracts/content";
import { METHODS } from "../contracts/methods";
import { RevisionEditor } from "./revisionEditor";
import { formatTimestamp } from "./archive";
import { Findings } from "./renderedPages";
import { type DeliverablesState } from "./useDeliverables";
import type { DocumentRead } from "./types";

function StructuredContent({
  inspection,
  t,
}: {
  inspection: Inspection;
  t: Translate;
}) {
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const query = inlineContent(search).toLocaleLowerCase();
  const rows = inspection.items.filter(
    (item) =>
      !query ||
      inlineContent(`${item.id} ${item.text}`)
        .toLocaleLowerCase()
        .includes(query),
  );
  const pageSize = 25;
  const shown = rows.slice(page * pageSize, (page + 1) * pageSize);
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("content.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content keepMounted>
        <Disclosure.Body>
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
            {shown.map((item) => {
              const preview = contentPreview(item.text);
              const identity = `${item.kind} · ${item.id}`;
              return (
                <ListRow key={item.id}>
                  <Disclosure>
                    <Disclosure.Heading>
                      <Disclosure.Trigger>
                        <RecordSummary
                          title={preview || identity}
                          description={preview ? identity : undefined}
                        />
                        <Disclosure.Indicator />
                      </Disclosure.Trigger>
                    </Disclosure.Heading>
                    <Disclosure.Content>
                      <Disclosure.Body>
                        <RecordBody>{item.text}</RecordBody>
                      </Disclosure.Body>
                    </Disclosure.Content>
                  </Disclosure>
                </ListRow>
              );
            })}
          </RecordGroup>
          {!shown.length && <Metadata>{t("content.empty")}</Metadata>}
          {(page > 0 || rows.length > (page + 1) * pageSize) && (
            <Toolbar label={t("content.paging")}>
              <Button
                disabled={page === 0}
                focusableWhenDisabled
                onClick={() => setPage(page - 1)}
                variant="ghost"
              >
                {t("previous")}
              </Button>
              <Button
                disabled={rows.length <= (page + 1) * pageSize}
                focusableWhenDisabled
                onClick={() => setPage(page + 1)}
                variant="ghost"
              >
                {t("next")}
              </Button>
            </Toolbar>
          )}
        </Disclosure.Body>
      </Disclosure.Content>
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

function safeSource(uri: string): string | undefined {
  try {
    const url = new URL(uri);
    return ["https:", "http:"].includes(url.protocol) &&
      !url.username &&
      !url.password
      ? url.href
      : undefined;
  } catch {
    return;
  }
}

function ProvenanceDisclosure({
  provenance,
  t,
}: {
  provenance: DocumentRead["revision"]["provenance"];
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
      <Disclosure.Content>
        <Disclosure.Body>
          <Metadata>{t("provenance.help")}</Metadata>
          {provenance.sources.map((source, index) => (
            <RecordGroup key={index}>
              <RecordBody>{source.title}</RecordBody>
              {safeSource(source.uri) ? (
                <a
                  href={safeSource(source.uri)}
                  target="_blank"
                  rel="noreferrer"
                >
                  {source.uri}
                </a>
              ) : (
                <RecordBody>{source.uri}</RecordBody>
              )}
              {source.note && <Metadata>{source.note}</Metadata>}
            </RecordGroup>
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
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function Inspector({
  state,
  document,
  inspection,
  catalog,
  catalogError,
  dateTime,
  locale,
  preview,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  inspection: { value?: Inspection; error?: unknown };
  catalog?: FormatCatalog;
  catalogError?: unknown;
  dateTime: Intl.DateTimeFormat;
  locale: string;
  preview?: ReactNode;
  t: Translate;
}) {
  const [csvSheet, setCSVSheet] = useState<string>();
  const provenance = document.revision.provenance;
  const sheets =
    inspection.value?.items.filter((item) => item.kind === "sheet") ?? [];
  const sheetPart = csvSheet ?? sheets[0]?.id;
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("revision.tools")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content keepMounted>
        <Disclosure.Body>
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
              [
                t("file.size"),
                formatBytes(locale, Number(document.revision.size)),
              ],
            ]}
          />
          <Toolbar label={t("export.actions")}>
            {(["native", "pdf", "bundle"] as const).map((kind) => (
              <Button
                key={kind}
                disabled={
                  state.blocked ||
                  !!state.transfer ||
                  (kind === "pdf" &&
                    !document.assessments.some(
                      (entry) => entry.kind === "render",
                    ))
                }
                onClick={() => {
                  const captured = {
                    id: document.document.id,
                    revision: document.revision.id,
                    kind,
                  };
                  void state.run(METHODS.export, captured).then((asset) => {
                    if (asset) void state.save(asset);
                  });
                }}
                variant="ghost"
              >
                {t(`export.${kind}`)}
              </Button>
            ))}
            {document.revision.format === "xlsx" && (
              <>
                <Select
                  aria-label={t("author.sheet")}
                  placeholder={t("author.sheet")}
                  value={sheetPart ?? null}
                  onValueChange={setCSVSheet}
                  options={sheets.map((sheet) => ({
                    value: sheet.id,
                    label: sheet.text,
                  }))}
                />
                <Button
                  disabled={state.blocked || !!state.transfer || !sheetPart}
                  onClick={() => {
                    const captured = {
                      id: document.document.id,
                      revision: document.revision.id,
                      kind: "csv" as const,
                      sheetPart,
                    };
                    void state.run(METHODS.export, captured).then((asset) => {
                      if (asset) void state.save(asset);
                    });
                  }}
                  variant="ghost"
                >
                  CSV
                </Button>
              </>
            )}
          </Toolbar>
          <Metadata>{t("export.help")}</Metadata>
          {catalogError !== undefined && (
            <Callout kind="warning">{failureText(catalogError, t)}</Callout>
          )}
          {inspection.error !== undefined && (
            <Callout kind="warning">{failureText(inspection.error, t)}</Callout>
          )}
          {inspection.value && (
            <>
              <Disclosure defaultOpen>
                <Disclosure.Heading>
                  <Disclosure.Trigger>
                    {t("checks.title")}
                    <Disclosure.Indicator />
                  </Disclosure.Trigger>
                </Disclosure.Heading>
                <Disclosure.Content>
                  <Disclosure.Body>
                    <Findings checks={inspection.value.checks} t={t} />
                  </Disclosure.Body>
                </Disclosure.Content>
              </Disclosure>
              <StructuredContent inspection={inspection.value} t={t} />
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
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
