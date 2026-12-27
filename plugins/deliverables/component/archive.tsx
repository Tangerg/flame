import {
  FileChart,
  FilePdf,
  FileSpreadsheet,
  FileText,
} from "@flame/icons/react";
import {
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import {
  failureText,
  PageControls,
  type Translate,
} from "@flame/component-sdk";
import {
  DaySections,
  formatClock,
  formatMoment,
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
import { Source } from "./provenance";
import type { DeliverablesState } from "./useDeliverables";
import type { DocumentRead, Header, RevisionSummary } from "./types";

// The part of the deliverables state this view reads.
type ArchiveState = Pick<
  DeliverablesState,
  | "history"
  | "historyPrevious"
  | "list"
  | "listPrevious"
  | "page"
  | "shown"
  | "refresh"
  | "selection"
>;

type ArchiveProps = {
  state: ArchiveState;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
};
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
  first,
  t,
}: {
  state: ArchiveState;
  page: "list" | "history";
  first: RefObject<HTMLElement | null>;
  t: Translate;
}) {
  const read = state[page];
  return (
    <PageControls
      label={t(page === "list" ? "list.paging" : "history.paging")}
      previous={page === "list" ? state.listPrevious : state.historyPrevious}
      start={{ page: read?.cursors.length ?? 0, first }}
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
  draftLabel,
  locale,
  onOpen,
  actions,
  t,
}: Omit<ArchiveProps, "dateTime"> & {
  draftLabel(entry: Header): string | undefined;
  onOpen: OpenForReading;
  locale: string;
  actions: ReactNode;
}) {
  const date = useMemo(
    () => new Intl.DateTimeFormat(locale, { dateStyle: "medium" }),
    [locale],
  );
  const [search, setSearch] = useState("");
  const first = useRef<HTMLButtonElement>(null);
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
            ref={entry === entries[0] ? first : undefined}
            recordId={entry.id}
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
                draftLabel(entry),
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
      <ArchivePaging state={state} page="list" first={first} t={t} />
    </>
  );
}

function revisionName(revision: RevisionSummary, t: Translate) {
  const title = t(`operation.${revision.operation}`);
  return revision.code ? title + "\u00a0·\u00a0" + revision.code : title;
}

export function revisionLabel(
  revision: RevisionSummary,
  locale: string,
  t: Translate,
) {
  const when =
    formatMoment(locale, revision.createdAt, "second") || revision.createdAt;
  return when + " · " + revisionName(revision, t);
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
    <Disclosure summary={t("revision.details")}>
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
              values={Object.entries(inspection.facts).map(([key, value]) => [
                key,
                String(value),
              ])}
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
    </Disclosure>
  );
}

export function RevisionHistory({
  state,
  dateTime,
  t,
  inspection,
  onOpen,
}: ArchiveProps & { inspection?: Inspection; onOpen: OpenForReading }) {
  const first = useRef<HTMLButtonElement>(null);
  const document = state.shown;
  const selection = document
    ? { id: document.document.id, revision: document.revision.id }
    : state.selection;
  if (!selection) return null;
  const page = state.history?.value;
  const selectedDocument =
    document?.document ??
    state.list?.value?.entries.find((entry) => entry.id === selection.id);
  const selectedRevision =
    document?.revision ?? page?.known.get(selection.revision);
  const locale = dateTime.resolvedOptions().locale;
  const entries = page?.entries ?? [];
  return (
    <>
      <ArchiveReadStatus read={state.history} retry={state.refresh} t={t} />
      <DaySections
        records={entries}
        at={(revision) => revision.createdAt}
        locale={locale}
      >
        {(revision) => (
          <RecordButton
            key={revision.id}
            ref={revision === entries[0] ? first : undefined}
            aria-label={[
              revisionLabel(revision, locale, t),
              revision.id === selectedDocument?.head && t("history.current"),
            ]
              .filter(Boolean)
              .join(" · ")}
            aria-current={
              revision.id === selection.revision ? "true" : undefined
            }
            onClick={(event) =>
              onOpen(
                { id: selection.id, revision: revision.id },
                event.currentTarget,
              )
            }
          >
            <RecordSummary
              title={revisionName(revision, t)}
              status={
                revision.id === selectedDocument?.head
                  ? t("history.current")
                  : undefined
              }
              time={
                <time dateTime={revision.createdAt}>
                  {formatClock(locale, revision.createdAt, "second") ||
                    revision.createdAt}
                </time>
              }
            />
          </RecordButton>
        )}
      </DaySections>
      <ArchivePaging state={state} page="history" first={first} t={t} />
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
