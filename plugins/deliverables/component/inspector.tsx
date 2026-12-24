import { useState, type ReactNode } from "react";
import { type Translate } from "@flame/component-sdk";
import {
  Button,
  Callout,
  Disclosure,
  Facts,
  FormActions,
  FormField,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordSummary,
  SearchField,
  Select,
  Toolbar,
  ListBox,
  Input,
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
            value={search}
            onClear={() => {
              setSearch("");
              setPage(0);
            }}
          >
            <SearchField.Group>
              <SearchField.SearchIcon />
              <SearchField.Input
                aria-label={t("content.search")}
                onChange={(event) => {
                  setSearch(event.target.value);
                  setPage(0);
                }}
              />
              <SearchField.ClearButton aria-label={t("common.clearSearch")} />
            </SearchField.Group>
          </SearchField>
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

// A copy starts a new document from this exact revision, keeping its masters,
// theme and styles; the source document is unaffected.
function CopyDisclosure({
  state,
  document,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  t: Translate;
}) {
  const [title, setTitle] = useState(
    t("copy.defaultTitle", { title: document.document.title }),
  );
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("copy.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <FormField label={t("copy.name")}>
            <Input
              value={title}
              onChange={(event) => setTitle(event.target.value)}
            />
          </FormField>
          <Button
            disabled={state.blocked || !title.trim()}
            onClick={() =>
              void state.run(
                METHODS.copy,
                {
                  id: document.document.id,
                  revision: document.revision.id,
                  title: title.trim(),
                },
                (value) =>
                  state.open({ id: value.documentId, revision: value.id }),
              )
            }
            variant="ghost"
          >
            {t("copy.action")}
          </Button>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

type Removal = { id: string; revision: string };

// Removal confirms against the head it was offered for; a newer head cancels it.
function RemovalDisclosure({
  state,
  document,
  current,
  removal,
  setRemoval,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  current: boolean;
  removal: Removal | undefined;
  setRemoval: (removal: Removal | undefined) => void;
  t: Translate;
}) {
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("remove.title")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <Metadata>{t("remove.help")}</Metadata>
          {removal ? (
            <RecordGroup>
              <Callout kind="warning">
                {t("remove.confirmation", { title: document.document.title })}
              </Callout>
              <FormActions label={t("remove.actions")}>
                <Button
                  disabled={state.blocked}
                  onClick={() => setRemoval(undefined)}
                  variant="ghost"
                >
                  {t("common.cancel")}
                </Button>
                <Button
                  disabled={
                    state.blocked || document.document.head !== removal.revision
                  }
                  onClick={() => {
                    const captured = removal;
                    void state.run(
                      METHODS.remove,
                      { id: captured.id, expectedRevision: captured.revision },
                      () => state.clearSelection(captured),
                    );
                  }}
                  variant="ghost"
                >
                  {t("remove.confirm")}
                </Button>
              </FormActions>
            </RecordGroup>
          ) : (
            <Button
              disabled={state.blocked || !current}
              onClick={() =>
                setRemoval({
                  id: document.document.id,
                  revision: document.revision.id,
                })
              }
              variant="ghost"
            >
              {t("remove.action")}
            </Button>
          )}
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
  preview,
  t,
}: {
  state: DeliverablesState;
  document: DocumentRead;
  inspection: { value?: Inspection; error?: string };
  catalog?: FormatCatalog;
  catalogError?: string;
  dateTime: Intl.DateTimeFormat;
  preview?: ReactNode;
  t: Translate;
}) {
  const [removal, setRemoval] = useState<Removal>();
  const [csvSheet, setCSVSheet] = useState<string>();
  const current = document.document.head === document.revision.id;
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
              [t("file.size"), String(document.revision.size)],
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
                  placeholder={t("author.sheet")}
                  value={sheetPart ?? null}
                  onValueChange={(value) =>
                    value !== null && setCSVSheet(value)
                  }
                  items={sheets.map((sheet) => ({
                    value: sheet.id,
                    label: sheet.text,
                  }))}
                >
                  <Select.Trigger aria-label={t("author.sheet")}>
                    <Select.Value />
                    <Select.Indicator />
                  </Select.Trigger>
                  <Select.Popover>
                    <ListBox>
                      {(option) => (
                        <ListBox.Item
                          id={option.value}
                          textValue={option.label}
                          disabled={option.disabled}
                        >
                          {option.label}
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      )}
                    </ListBox>
                  </Select.Popover>
                </Select>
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
          {catalogError && <Callout kind="warning">{catalogError}</Callout>}
          {inspection.error && (
            <Callout kind="warning">{inspection.error}</Callout>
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
          <CopyDisclosure state={state} document={document} t={t} />
          <RemovalDisclosure
            state={state}
            document={document}
            current={current}
            removal={removal}
            setRemoval={setRemoval}
            t={t}
          />
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
