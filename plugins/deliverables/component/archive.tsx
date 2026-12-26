import {
  FileChart,
  FilePdf,
  FileSpreadsheet,
  FileText,
} from "@flame/icons/react";
import { useMemo, useState, type ReactNode } from "react";
import {
  failureText,
  PageControls,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  Notice,
  Disclosure,
  EmptyState,
  Facts,
  Metadata,
  FilterBar,
  RecordButton,
  RecordGroup,
  RecordSummary,
  SearchField,
  Select,
  SkeletonText,
} from "@flame/ui";
import {
  formatSchema,
  type Format,
  type Inspection,
} from "../contracts/content";
import { METHODS } from "../contracts/methods";
import { Source } from "./provenance";
import type { DeliverablesState } from "./useDeliverables";
import type { DocumentRead, Header } from "./types";

// The part of the deliverables state this view reads.
type ArchiveState = Pick<
  DeliverablesState,
  | "blocked"
  | "history"
  | "historyPrevious"
  | "list"
  | "listPrevious"
  | "open"
  | "page"
  | "read"
  | "refresh"
  | "run"
  | "selection"
  | "selectRevision"
>;

type ArchiveProps = {
  state: ArchiveState;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
};
type Revision = DocumentRead["revision"];
type Selection = NonNullable<DeliverablesState["selection"]>;
export type OpenForReading = (value: Selection, origin: HTMLElement) => void;

export function formatTimestamp(
  value: string,
  format: Intl.DateTimeFormat,
): string {
  const date = new Date(value);
  // The wire also allows opaque text; interpret only the producer's canonical ISO form.
  return Number.isFinite(date.getTime()) && date.toISOString() === value
    ? format.format(date)
    : value;
}

// A read that already shows a value reads again without a status line, so
// background refreshes do not shift the page.
export function ArchiveReadStatus({
  read,
  retry,
  t,
}: {
  retry(): void;
  read?: { loading: boolean; value?: unknown; error?: unknown };
  t: Translate;
}) {
  return (
    <>
      {read?.loading && !read.value && (
        <SkeletonText label={t("common.loading")} />
      )}
      {read?.error !== undefined && (
        <Notice
          status="warning"
          action={{
            label: t("common.retry"),
            onClick: retry,
            isPending: read.loading,
          }}
        >
          {failureText(read.error, t)}
        </Notice>
      )}
    </>
  );
}

function ArchivePaging({
  state,
  page,
  t,
}: {
  state: ArchiveState;
  page: "list" | "history";
  t: Translate;
}) {
  const read = state[page];
  return (
    <PageControls
      label={t(page === "list" ? "list.paging" : "history.paging")}
      previous={page === "list" ? state.listPrevious : state.historyPrevious}
      next={read?.value?.next !== undefined}
      loading={read?.loading}
      onMove={(to) => void state.page(page, to)}
      t={t}
    />
  );
}

export function outstanding(entry: Header, t: Translate) {
  return [
    Number(entry.openThreads)
      ? t("comments.titleOpen", { count: Number(entry.openThreads) })
      : undefined,
    Number(entry.pendingSuggestions)
      ? t("suggestions.title", { count: Number(entry.pendingSuggestions) })
      : undefined,
  ]
    .filter(Boolean)
    .join(" · ");
}

const ALL_FORMATS = "all";
const FORMAT_ICONS = {
  docx: FileText,
  pptx: FileChart,
  xlsx: FileSpreadsheet,
  pdf: FilePdf,
};
export function ArchiveList({
  state,
  locale,
  onOpen,
  actions,
  t,
}: Omit<ArchiveProps, "dateTime"> & {
  onOpen: OpenForReading;
  locale: string;
  actions: ReactNode;
}) {
  const date = useMemo(
    () => new Intl.DateTimeFormat(locale, { dateStyle: "medium" }),
    [locale],
  );
  const [search, setSearch] = useState("");
  const [format, setFormat] = useState<Format | typeof ALL_FORMATS>(
    ALL_FORMATS,
  );
  const query = search.trim().toLocaleLowerCase(locale);
  const entries =
    state.list?.value?.entries.filter(
      (entry) =>
        (format === ALL_FORMATS || entry.format === format) &&
        entry.title.toLocaleLowerCase(locale).includes(query),
    ) ?? [];
  return (
    <>
      <FilterBar
        label={t("list.filters")}
        actions={actions}
        search={
          <SearchField
            aria-label={t("list.search")}
            clearLabel={t("common.clearSearch")}
            value={search}
            onValueChange={setSearch}
          />
        }
      >
        <Select
          aria-label={t("list.format")}
          value={format}
          onValueChange={setFormat}
          options={[
            { value: ALL_FORMATS, label: t("list.all") },
            ...formatSchema.options.map((value) => ({
              value,
              label: t(`format.${value}`),
            })),
          ]}
        />
      </FilterBar>
      <ArchiveReadStatus read={state.list} retry={state.refresh} t={t} />
      <RecordGroup variant="list" hidden={!entries.length}>
        {entries.map((entry) => (
          <RecordButton
            key={entry.id}
            aria-current={state.selection?.id === entry.id ? "true" : undefined}
            onClick={(event) =>
              onOpen(
                { id: entry.id, revision: entry.head },
                event.currentTarget,
              )
            }
          >
            <RecordSummary
              icon={FORMAT_ICONS[entry.format]}
              title={entry.title}
              time={formatTimestamp(entry.createdAt, date)}
              description={[
                entry.title.toLowerCase().endsWith("." + entry.format)
                  ? undefined
                  : entry.format.toUpperCase(),
                outstanding(entry, t),
              ]
                .filter(Boolean)
                .join(" · ")}
            />
          </RecordButton>
        ))}
      </RecordGroup>
      {state.list?.value && !entries.length && (
        <EmptyState
          title={t(
            query || format !== ALL_FORMATS ? "list.noMatch" : "list.empty",
          )}
        />
      )}
      <ArchivePaging state={state} page="list" t={t} />
    </>
  );
}

export const revisionLabel = (
  revision: Revision,
  dateTime: Intl.DateTimeFormat,
  t: Translate,
) =>
  `${formatTimestamp(revision.createdAt, dateTime)} · ${t(`operation.${revision.operation}`)} · ${revision.id.slice(0, 12)}`;

function revisionChoices(
  revisions: readonly Revision[],
  selected: string,
  dateTime: Intl.DateTimeFormat,
  t: Translate,
) {
  const revisionOptions = revisions.map((revision) => ({
    value: revision.id,
    label: revisionLabel(revision, dateTime, t),
  }));
  if (!revisionOptions.some((option) => option.value === selected))
    revisionOptions.unshift({
      value: selected,
      label: selected.slice(0, 12),
    });
  return revisionOptions;
}

function RevisionDetails({
  selection,
  created,
  revisionCreated,
  document,
  inspection,
  t,
}: {
  selection: Selection;
  created?: string;
  revisionCreated?: string;
  document?: DocumentRead;
  inspection?: Inspection;
  t: Translate;
}) {
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("revision.details")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <Facts
            values={[
              [t("document.id"), selection.id],
              [t("document.created"), created],
              [t("revision.id"), selection.revision],
              [t("revision.created"), revisionCreated],
            ]}
          />
          {document && (
            <>
              <Facts
                values={[
                  [
                    t("revision.parent"),
                    document.revision.parent ?? t("revision.first"),
                  ],
                  [
                    t("revision.restored"),
                    document.revision.operation === "restore"
                      ? document.revision.restored
                      : undefined,
                  ],
                  [t("file.hash"), document.revision.sha256],
                ]}
              />
              {inspection && (
                <Facts
                  values={Object.entries(inspection.facts).map(
                    ([key, value]) => [key, String(value)],
                  )}
                />
              )}
              <Source
                label={t("content.original")}
                value={document.inspectionJSON}
              />
              {document.processingJSON && (
                <Source
                  label={t("revision.processing")}
                  value={document.processingJSON}
                />
              )}
            </>
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function RevisionHistory({
  state,
  dateTime,
  t,
  inspection,
}: ArchiveProps & { inspection?: Inspection }) {
  const selection = state.selection;
  if (!selection) return null;
  const document = state.read?.value;
  const history = state.history?.value?.entries ?? [];
  const revisions =
    document &&
    !history.some((revision) => revision.id === document.revision.id)
      ? [document.revision, ...history]
      : history;
  const selectedDocument =
    document?.document ??
    state.list?.value?.entries.find((entry) => entry.id === selection.id);
  const selectedRevision = revisions.find(
    (revision) => revision.id === selection.revision,
  );
  return (
    <>
      <ArchiveReadStatus read={state.history} retry={state.refresh} t={t} />
      <Select
        aria-label={t("history.choose")}
        value={selection.revision}
        onValueChange={(revision) => state.open({ id: selection.id, revision })}
        options={revisionChoices(revisions, selection.revision, dateTime, t)}
      />
      {document && document.revision.id !== document.document.head && (
        <Button
          disabled={state.blocked}
          onClick={() => {
            const captured = { ...selection };
            void state.run(
              METHODS.restore,
              {
                id: captured.id,
                expectedRevision: document.document.head,
                revision: captured.revision,
              },
              (value) => state.selectRevision(value, captured),
            );
          }}
          variant="ghost"
        >
          {t("history.restore")}
        </Button>
      )}
      <ArchivePaging state={state} page="history" t={t} />
      <RevisionDetails
        selection={selection}
        created={selectedDocument?.createdAt}
        revisionCreated={selectedRevision?.createdAt}
        document={document}
        inspection={inspection}
        t={t}
      />
    </>
  );
}
