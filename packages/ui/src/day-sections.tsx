import type { ReactNode } from "react";
import { dayKey, formatDayHeading } from "./date-time";
import { PanelSection } from "./panel";
import { RecordGroup } from "./records";

/** The records of a history, listed under the days they happened on. */
export function DaySections<T>({
  records,
  at,
  locale,
  children,
}: {
  records: readonly T[];
  /** When a record happened. */
  at(record: T): string;
  locale: string;
  /** A record as a row. The day is said, so its time is the clock alone. */
  children(record: T): ReactNode;
}) {
  const days = Map.groupBy(records, (record) => dayKey(at(record)));
  return Array.from(days, ([day, entries]) => (
    <PanelSection key={day} title={formatDayHeading(locale, at(entries[0]!))}>
      <RecordGroup variant="list">
        {entries.map((entry) => children(entry))}
      </RecordGroup>
    </PanelSection>
  ));
}
