import { useCallback } from "react";
import type { RefObject } from "react";
import type { SessionComponentContext, Translate } from "@flame/component-sdk";
import { prettyJSON } from "@frame/sdk/json";
import {
  Disclosure,
  Facts,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordMeta,
} from "@flame/ui";
import { Reader, RecordedContent } from "./content";
import type { ObservationRow } from "./evidence";
import { problems, recordedFacts, unobserved } from "./findings";
import type { Formatters } from "./format";
import { recordKey, type RecordEntry } from "./recordFacts";
import { ObservationSummary } from "./summary";

interface EvidenceScrollPosition {
  row: ObservationRow;
  left: number;
  top: number;
}

export interface ExpandedRecord {
  evidenceOpen: boolean;
  sourcePosition: RefObject<EvidenceScrollPosition | null>;
}

export interface ExpandedRecords {
  get(key: string): ExpandedRecord | undefined;
  setOpen(key: string, open: boolean): void;
  setEvidenceOpen(key: string, open: boolean): void;
}

// A scroll position belongs to the record it was taken from, so returning to
// the same record restores it and opening another record starts at the top.
function useEvidenceScrollRestoration(
  recorded: ObservationRow,
  sourcePosition: RefObject<EvidenceScrollPosition | null> | undefined,
) {
  return useCallback(
    (node: HTMLDivElement | null) => {
      if (!node || !sourcePosition) return;
      const saved = sourcePosition.current;
      if (saved?.row === recorded)
        node.scrollTo({
          left: saved.left,
          top: saved.top,
          behavior: "instant",
        });
      return () => {
        if (node.isConnected && node.clientWidth && node.clientHeight)
          sourcePosition.current = {
            row: recorded,
            left: node.scrollLeft,
            top: node.scrollTop,
          };
      };
    },
    [recorded, sourcePosition],
  );
}

// A tool attempt relates to the call itself, which the record already holds.
const rawRecord = ({ row, attempts }: RecordEntry) =>
  attempts.length
    ? {
        ...row,
        attempts: attempts.map((attempt) =>
          attempt.kind === "toolAttempt" ? { trace: attempt.trace } : attempt,
        ),
      }
    : row;

interface ObservationProps {
  entry: RecordEntry;
  records: ExpandedRecords;
  context: SessionComponentContext;
  t: Translate;
  fmt: Formatters;
}

function RecordedEvidence({
  entry,
  records,
  t,
}: Pick<ObservationProps, "entry" | "records" | "t">) {
  const key = recordKey(entry.row);
  const expansion = records.get(key);
  const open = expansion?.evidenceOpen ?? false;
  const bodyRef = useEvidenceScrollRestoration(
    entry.row,
    expansion?.sourcePosition,
  );
  const label = t("evidence.recorded");
  return (
    <Disclosure
      open={open}
      onOpenChange={(next) => records.setEvidenceOpen(key, next)}
    >
      <Disclosure.Heading>
        <Disclosure.Trigger>
          <RecordMeta>{label}</RecordMeta>
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <Reader label={label} json bodyRef={open ? bodyRef : undefined} t={t}>
            {prettyJSON(rawRecord(entry))}
          </Reader>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

function OpenedObservation({
  entry,
  records,
  context,
  t,
  fmt,
}: ObservationProps) {
  const facts = recordedFacts(entry, t, fmt);
  return (
    <RecordGroup underTitle>
      {problems(entry.row, t).map((message, index) => (
        <RecordBody key={index}>{message}</RecordBody>
      ))}
      {unobserved(entry.row) && <Metadata>{t("note.unobserved")}</Metadata>}
      <RecordedContent row={entry.row} context={context} t={t} fmt={fmt} />
      {facts.length > 0 && <Facts layout="rows" values={facts} />}
      <RecordedEvidence entry={entry} records={records} t={t} />
    </RecordGroup>
  );
}

export function Observation(props: ObservationProps) {
  const { entry, records, t, fmt } = props;
  const key = recordKey(entry.row);
  return (
    <Disclosure
      open={records.get(key) !== undefined}
      onOpenChange={(open) => records.setOpen(key, open)}
    >
      <Disclosure.Heading>
        <Disclosure.Trigger>
          <ObservationSummary row={entry.row} t={t} fmt={fmt} />
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <OpenedObservation {...props} />
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
