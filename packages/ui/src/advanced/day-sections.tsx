import type { ReactElement, ReactNode } from "react";
import { type ClockPrecision, dayKey, formatDayHeading } from "../date-time";
import { PanelSection } from "../basic/panel";
import { RecordTime } from "../basic/record-time";
import { RecordGroup } from "../basic/records";

export function DaySections<T>({
  records,
  at,
  locale,
  precision,
  children,
}: {
  records: readonly T[];
  at(record: T): string;
  locale: string;
  precision?: ClockPrecision;
  children(record: T, time: ReactElement): ReactNode;
}) {
  const days = Map.groupBy(
    records.map((record) => ({ record, instant: at(record) })),
    ({ instant }) => dayKey(instant),
  );
  return Array.from(days, ([day, entries]) => (
    <PanelSection
      key={day}
      title={formatDayHeading(locale, entries[0]!.instant)}
    >
      <RecordGroup variant="list">
        {entries.map(({ record, instant }) =>
          children(
            record,
            <RecordTime
              at={instant}
              locale={locale}
              variant="clock"
              precision={precision}
            />,
          ),
        )}
      </RecordGroup>
    </PanelSection>
  ));
}
