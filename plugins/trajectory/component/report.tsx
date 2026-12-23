import { useEffect, useMemo, useState } from "react";
import type { Ref } from "react";
import type { SessionComponentContext, Translate } from "@flame/component-sdk";
import { Activity } from "@flame/icons/react";
import type { Page } from "@flame/runtime-client/wire";
import {
  Button,
  dayKey,
  EmptyState,
  Metadata,
  PanelSection,
  RecordGroup,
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
  alone,
  category,
  groupAttempts,
  matches,
  needsAttention,
  recordKey,
  runId,
} from "./recordFacts";

// "all" lifts a filter. Kinds are record categories plus "attention".
export const UNFILTERED = "all";
export const KIND_FILTERS = [
  UNFILTERED,
  "run",
  "message",
  "toolCall",
  "model",
  "endpoint",
  "attention",
] as const;
export type KindFilter = (typeof KIND_FILTERS)[number];

/** The records a kind stands for. Provider requests are read with their call unless asked for. */
export function recordsOf(rows: readonly ObservationRow[], kind: KindFilter) {
  const entries = kind === "endpoint" ? rows.map(alone) : groupAttempts(rows);
  if (kind === UNFILTERED) return entries;
  return entries.filter(({ row }) =>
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
  return useMemo(
    () => ({
      get: (key) => expanded.get(key),
      setOpen: (key, open) =>
        setExpanded((current) => {
          if (current.has(key) === open) return current;
          const next = new Map(current);
          if (open)
            next.set(key, {
              evidenceOpen: false,
              sourcePosition: { current: null },
            });
          else next.delete(key);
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
    }),
    [expanded],
  );
}

export function TrajectoryReport({
  page,
  context,
  pageNumber,
  kind,
  run,
  search,
  stale,
  onClearFilters,
  ref,
  t,
  locale,
}: {
  page: Page<ObservationRow>;
  context: SessionComponentContext;
  pageNumber: number;
  kind: KindFilter;
  run: string;
  search: string;
  stale?: boolean;
  onClearFilters: () => void;
  ref?: Ref<HTMLParagraphElement>;
  t: Translate;
  locale: string;
}) {
  const expanded = useExpandedRecords(page.items);
  const fmt = useMemo(() => makeFormatters(locale), [locale]);
  const query = search.toLocaleLowerCase();
  const entries = recordsOf(page.items, kind).filter(
    ({ row, attempts }) =>
      (run === UNFILTERED || runId(row) === run) &&
      [row, ...attempts].some((record) => matches(record, query, t)),
  );
  const attention = entries.filter(({ row }) => needsAttention(row)).length;
  const days = Map.groupBy(entries, ({ row }) => dayKey(row.trace.occurredAt));
  return (
    <>
      <Metadata ref={ref} tabIndex={-1} role="status">
        <RecordMeta>
          {(pageNumber > 1 || Boolean(page.next)) && (
            <span>{t("records.page", { page: pageNumber })}</span>
          )}
          <span>{t("records.count", { count: entries.length })}</span>
          {attention > 0 && kind !== "attention" && (
            <span>{t("attention", { count: attention })}</span>
          )}
          {stale && <span>{t("summary.stale")}</span>}
        </RecordMeta>
      </Metadata>
      {Array.from(days, ([day, records]) => (
        <PanelSection
          key={day}
          title={fmt.day(records[0]!.row.trace.occurredAt)}
        >
          <RecordGroup variant="list">
            {records.map((entry) => (
              <Observation
                key={recordKey(entry.row)}
                entry={entry}
                records={expanded}
                context={context}
                t={t}
                fmt={fmt}
              />
            ))}
          </RecordGroup>
        </PanelSection>
      ))}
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
            (kind !== UNFILTERED || run !== UNFILTERED || search !== "") && (
              <Button onClick={onClearFilters} variant="tertiary">
                {t("filters.clear")}
              </Button>
            )
          }
        />
      )}
    </>
  );
}
