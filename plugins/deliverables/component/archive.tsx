import {
  FileChart,
  FilePdf,
  FileSpreadsheet,
  FileText,
} from "@flame/icons/react";
import { useRef, useState, type ReactNode, type RefObject } from "react";
import {
  pageLabels,
  SnapshotStatus,
  type Translate,
} from "@flame/component-sdk";
import {
  Button,
  ChoiceMenu,
  ResultPager,
  DaySections,
  formatMoment,
  Disclosure,
  EmptyState,
  Facts,
  FilterBar,
  FilterMenu,
  RecordEntry,
  RecordGroup,
  RecordTime,
  SkeletonText,
  useNow,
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

export function DocumentReadStatus({
  read,
  retry,
  t,
}: {
  retry(): void;
  read?: { loading: boolean; value?: unknown; error?: unknown };
  t: Translate;
}) {
  if (!read) return null;
  return (
    <SnapshotStatus
      snapshot={{ ...read, reload: retry }}
      status="warning"
      placeholder={<SkeletonText label={t("common.loading")} />}
      t={t}
    />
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
    <ResultPager
      label={t(page === "list" ? "list.paging" : "history.paging")}
      previous={page === "list" ? state.listPrevious : state.historyPrevious}
      start={{ page: read?.cursors.length ?? 0, first }}
      next={read?.value?.next !== undefined}
      loading={read?.loading}
      onMove={(to) => void state.page(page, to)}
      labels={pageLabels(t)}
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

export function useArchiveFilters(locale: string) {
  const [search, setSearch] = useState("");
  const [format, setFormat] = useState<Format | typeof ALL_FORMATS>(
    ALL_FORMATS,
  );
  const field = useRef<HTMLInputElement>(null);
  const query = search.trim().toLocaleLowerCase(locale);
  return {
    search,
    setSearch,
    format,
    setFormat,
    field,
    /** Names what they keep. */
    view: `${format} ${query}`,
    isActive: format !== ALL_FORMATS,
    keeps: (entry: Header) =>
      (format === ALL_FORMATS || entry.format === format) &&
      entry.title.toLocaleLowerCase(locale).includes(query),
    clear() {
      setSearch("");
      setFormat(ALL_FORMATS);
      field.current?.focus();
    },
  };
}

type ArchiveFilters = ReturnType<typeof useArchiveFilters>;

export function ArchiveControls({
  filters,
  actions,
  t,
}: {
  filters: ArchiveFilters;
  actions: ReactNode;
  t: Translate;
}) {
  return (
    <FilterBar
      label={t("list.filters")}
      search={{
        ref: filters.field,
        label: t("list.search"),
        clearLabel: t("common.clearSearch"),
        value: filters.search,
        onValueChange: filters.setSearch,
      }}
      actions={
        <>
          <FilterMenu
            label={
              filters.isActive
                ? t("common.filtersActive", { n: 1 })
                : t("common.filters")
            }
            isActive={filters.isActive}
          >
            <ChoiceMenu.Group
              label={t("list.format")}
              value={filters.format}
              onValueChange={filters.setFormat}
              options={[
                { value: ALL_FORMATS, label: t("list.all") },
                ...formatSchema.options.map((value) => ({
                  value,
                  label: t(`format.${value}`),
                })),
              ]}
            />
          </FilterMenu>
          {actions}
        </>
      }
    />
  );
}

export function ArchiveList({
  state,
  filters,
  draftLabel,
  locale,
  onOpen,
  t,
}: Omit<ArchiveProps, "dateTime"> & {
  filters: ArchiveFilters;
  draftLabel(entry: Header): string | undefined;
  onOpen: OpenForReading;
  locale: string;
}) {
  const first = useRef<HTMLButtonElement>(null);
  const listed = state.list?.value?.entries;
  const entries = listed?.filter(filters.keeps) ?? [];
  return (
    <>
      <DocumentReadStatus read={state.list} retry={state.refresh} t={t} />
      <RecordGroup variant="list" hidden={!entries.length}>
        {entries.map((entry) => (
          <RecordEntry
            key={entry.id}
            ref={entry === entries[0] ? first : undefined}
            recordId={entry.id}
            aria-current={state.selection?.id === entry.id ? "true" : undefined}
            onOpen={(row) =>
              onOpen({ id: entry.id, revision: entry.head }, row)
            }
            icon={FORMAT_ICONS[entry.format]}
            title={entry.title}
            time={<RecordTime at={entry.createdAt} locale={locale} />}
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
        ))}
      </RecordGroup>
      {listed && !entries.length && (
        <EmptyState
          icon={FileText}
          size={listed.length ? "compact" : "comfortable"}
          title={t(listed.length ? "list.noMatch" : "list.empty")}
          action={
            listed.length > 0 && (
              <Button variant="tertiary" size="sm" onClick={filters.clear}>
                {t("common.clearFilters")}
              </Button>
            )
          }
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
  today: number,
  t: Translate,
) {
  const when =
    formatMoment(locale, revision.createdAt, today, "second") ||
    revision.createdAt;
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
  const today = useNow("day");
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
      <DocumentReadStatus read={state.history} retry={state.refresh} t={t} />
      <DaySections
        precision="second"
        records={entries}
        at={(revision) => revision.createdAt}
        locale={locale}
      >
        {(revision, time) => (
          <RecordEntry
            key={revision.id}
            ref={revision === entries[0] ? first : undefined}
            aria-label={[
              revisionLabel(revision, locale, today, t),
              revision.id === selectedDocument?.head && t("history.current"),
            ]
              .filter(Boolean)
              .join(" · ")}
            aria-current={
              revision.id === selection.revision ? "true" : undefined
            }
            onOpen={(row) =>
              onOpen({ id: selection.id, revision: revision.id }, row)
            }
            title={revisionName(revision, t)}
            status={
              revision.id === selectedDocument?.head
                ? t("history.current")
                : undefined
            }
            time={time}
          />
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
