import { useEffect, useState, type Ref } from "react";
import type { SessionComponentContext, Translate } from "@flame/component-sdk";
import { Activity } from "@flame/icons/react";
import type { Page } from "@flame/runtime-client/wire";
import {
  Button,
  DaySections,
  EmptyState,
  Metadata,
  RecordMeta,
} from "@flame/ui";
import type { ObservationRow } from "./evidence";
import { makeFormatters } from "./format";
import {
  Observation,
  type ExpandedRecord,
  type ExpandedRecords,
} from "./observation";
import {
  category,
  groupAttempts,
  matches,
  needsAttention,
  recordKey,
  runId,
  type RecordEntry,
} from "./recordFacts";

/** "all" lifts a filter. Kinds are record categories plus "attention". */
export const UNFILTERED = "all";
export const KIND_FILTERS = [
  UNFILTERED,
  "run",
  "message",
  "toolCall",
  "model",
  "attention",
] as const;
export type KindFilter = (typeof KIND_FILTERS)[number];

/** The records of a run with the words sought, whatever their kind. */
export function findRecords(
  rows: readonly ObservationRow[],
  run: string,
  search: string,
  t: Translate,
) {
  const query = search.toLocaleLowerCase();
  return groupAttempts(rows).filter(
    ({ row, attempts }) =>
      (run === UNFILTERED || runId(row) === run) &&
      [row, ...attempts].some((record) => matches(record, query, t)),
  );
}

export function recordsOf(found: readonly RecordEntry[], kind: KindFilter) {
  if (kind === UNFILTERED) return found;
  return found.filter(({ row }) =>
    kind === "attention" ? needsAttention(row) : category(row) === kind,
  );
}

function useExpandedRecords(rows: readonly ObservationRow[]): ExpandedRecords {
  const [expanded, setExpanded] = useState<ReadonlyMap<string, ExpandedRecord>>(
    () => new Map(),
  );
  useEffect(() => {
    setExpanded((current) => {
      if (!current.size) return current;
      const keys = new Set(rows.map(recordKey));
      const retained = new Map([...current].filter(([key]) => keys.has(key)));
      return retained.size === current.size ? current : retained;
    });
  }, [rows]);
  return {
    get: (key) => expanded.get(key),
    setOpen: (key, open) =>
      setExpanded((current) => {
        if (current.has(key) === open) return current;
        const next = new Map(current);
        if (open) {
          next.set(key, {
            evidenceOpen: false,
            sourcePosition: { current: null },
          });
        } else {
          next.delete(key);
        }
        return next;
      }),
    setEvidenceOpen: (key, open) =>
      setExpanded((current) => {
        const expansion = current.get(key);
        if (!expansion || expansion.evidenceOpen === open) return current;
        // A closing panel can detach after the next evidence reader has opened.
        return new Map(current).set(key, {
          evidenceOpen: open,
          sourcePosition: { current: null },
        });
      }),
  };
}

export function TrajectoryReport({
  page,
  context,
  pageNumber,
  entries,
  kind,
  onClearFilters,
  ref,
  t,
  locale,
}: {
  page: Page<ObservationRow>;
  context: SessionComponentContext;
  pageNumber: number;
  entries: readonly RecordEntry[];
  kind: KindFilter;
  /** Only while something is filtered. */
  onClearFilters?: () => void;
  ref?: Ref<HTMLParagraphElement>;
  t: Translate;
  locale: string;
}) {
  const expanded = useExpandedRecords(page.items);
  const fmt = makeFormatters(locale);
  const attention = entries.filter(({ row }) => needsAttention(row)).length;
  return (
    <>
      <Metadata ref={ref} tabIndex={-1} role="status">
        <RecordMeta>
          {(pageNumber > 1 || Boolean(page.next)) && (
            <span>{t("common.page", { page: pageNumber })}</span>
          )}
          <span>{t("records.count", { count: entries.length })}</span>
          {attention > 0 && kind !== "attention" && (
            <span>{t("attention", { count: attention })}</span>
          )}
        </RecordMeta>
      </Metadata>
      <DaySections
        precision="second"
        records={entries}
        at={({ row }) => row.trace.occurredAt}
        locale={locale}
      >
        {(entry, time) => (
          <Observation
            time={time}
            key={recordKey(entry.row)}
            entry={entry}
            records={expanded}
            context={context}
            t={t}
            fmt={fmt}
          />
        )}
      </DaySections>
      {!entries.length && (
        <EmptyState
          icon={Activity}
          size="compact"
          title={
            page.items.length
              ? t("empty.filtered.title")
              : t("empty.none.title")
          }
          action={
            onClearFilters && (
              <Button onClick={onClearFilters} variant="tertiary">
                {t("common.clearFilters")}
              </Button>
            )
          }
        />
      )}
    </>
  );
}
