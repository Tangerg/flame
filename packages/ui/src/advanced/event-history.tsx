import * as stylex from "@stylexjs/stylex";
import type { ReactElement, ReactNode } from "react";
import type { ClockPrecision } from "../date-time";
import { ListRow } from "../basic/list-row";
import { RecordDisclosure } from "./record-disclosure";
import { RecordEntry } from "./record-entry";
import { RecordTime } from "../basic/record-time";
import {
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordSummary,
} from "../basic/records";
import { layout, rowInset } from "../tokens.stylex";

const styles = stylex.create({
  body: { paddingInline: rowInset.inline, paddingBlockEnd: layout.rowPadding },
});

export type HistoryEvent = {
  id: string;
  at: string;
  title: ReactNode;
  status?: string;
  description?: ReactNode;
} & (
  | { body?: string; onOpen?(row: HTMLButtonElement): void; details?: never }
  | { details: ReactElement; onOpen?: never; body?: never }
);

export interface EventHistoryProps {
  label: string;
  locale: string;
  precision?: ClockPrecision;
  events: readonly HistoryEvent[];
}

export function EventHistory({
  label,
  locale,
  precision,
  events,
}: EventHistoryProps) {
  if (!events.length) return null;
  return (
    <RecordGroup variant="list" role="list" aria-label={label}>
      {events.map(
        ({ id, at, title, status, description, onOpen, details, body }) => {
          const summary = {
            title,
            status: status && <RecordMeta>{status}</RecordMeta>,
            description,
            time: <RecordTime at={at} locale={locale} precision={precision} />,
          };
          return (
            <div key={id} role="listitem">
              {onOpen ? (
                <RecordEntry {...summary} onOpen={onOpen} />
              ) : (
                <ListRow>
                  {details ? (
                    <RecordDisclosure {...summary}>{details}</RecordDisclosure>
                  ) : (
                    <RecordSummary {...summary} />
                  )}
                </ListRow>
              )}
              {body && (
                <div {...stylex.props(styles.body)}>
                  <RecordBody>{body}</RecordBody>
                </div>
              )}
            </div>
          );
        },
      )}
    </RecordGroup>
  );
}
