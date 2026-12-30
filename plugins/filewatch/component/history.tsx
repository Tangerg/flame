import * as stylex from "@stylexjs/stylex";
import type { Ref, ReactElement } from "react";
import {
  SnapshotStatus,
  useRuntimeSnapshot,
  problemText,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { ArrowUpRight } from "@flame/icons/react";
import {
  DaySections,
  useMoreRows,
  Facts,
  Icon,
  Metadata,
  Notice,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordDisclosure,
  Tooltip,
  vocab,
  type Tone,
  SkeletonText,
} from "@flame/ui";
import { METHODS } from "./methods";
import { Paths } from "./rule";
import {
  useRuns,
  type FileWatchState,
  type Observation,
  type WatchedRun,
} from "./useFileWatch";

const PAGE = 20;

const NEEDS_A_LOOK: Partial<Record<string, Tone>> = {
  refused: "warning",
  waiting: "warning",
  lost: "warning",
  failed: "danger",
  timedOut: "danger",
};

interface HistoryProps {
  t: Translate;
  locale: string;
  context: WorkbenchContext;
  operations: FileWatchState["operations"];
  /** The current rule's title, which goes without saying. */
  title: string | undefined;
}

export function History({
  observations,
  ...props
}: HistoryProps & { observations: readonly Observation[] }) {
  const { t, locale, context } = props;
  const { rows, refFor, more } = useMoreRows(observations, {
    initial: PAGE,
    step: PAGE,
    label: () => t("history.earlier"),
  });
  const runs = useRuns(context, rows);
  const elsewhere = ({ destination }: Observation) =>
    destination &&
    destination.sessionId !== context.sessionId &&
    runs.value?.get(destination.runId) !== null
      ? destination.sessionId
      : undefined;
  const leadsElsewhere = rows.some(elsewhere);
  return (
    <>
      <SnapshotStatus
        snapshot={runs}
        failed={t("history.unread")}
        status="warning"
        placeholder={null}
        t={t}
      />
      <DaySections
        records={rows}
        at={({ observedAt }) => observedAt}
        locale={locale}
      >
        {(observation, time) => (
          <ObservationRow
            key={observation.id}
            {...props}
            time={time}
            observation={observation}
            elsewhere={elsewhere(observation)}
            leadsElsewhere={leadsElsewhere}
            run={
              observation.destination &&
              runs.value?.get(observation.destination.runId)
            }
            triggerRef={refFor(observation)}
          />
        )}
      </DaySections>
      {more}
    </>
  );
}

function ObservationRow({
  t,
  time,
  context,
  operations,
  title,
  observation: { id, kind, firstPath, pathCount, destination, refusal },
  elsewhere,
  leadsElsewhere,
  run,
  triggerRef,
}: HistoryProps & {
  time: ReactElement;
  observation: Observation;
  /** The other Session the work went to. */
  elsewhere: string | undefined;
  /** Some row has one, so every row keeps room for the button that opens it. */
  leadsElsewhere: boolean;
  run: WatchedRun | null | undefined;
  triggerRef?: Ref<HTMLButtonElement>;
}) {
  const { open, failure } = useSessionOpener(context, t);
  const others = Number(pathCount) - 1;
  const state = refusal
    ? "refused"
    : !destination
      ? "pending"
      : run === null
        ? "deleted"
        : (run?.outcome?.kind ?? run?.status);
  const problem =
    refusal ??
    (run?.outcome?.kind === "failed" ? run.outcome.problem : undefined);
  return (
    <RecordDisclosure
      triggerRef={triggerRef}
      title={
        kind === "resync"
          ? t("history.resync")
          : others
            ? t("history.paths", { path: firstPath, count: others })
            : firstPath
      }
      status={
        state &&
        state !== "completed" && (
          <RecordMeta tone={NEEDS_A_LOOK[state]}>
            {t(`run.${state}`)}
          </RecordMeta>
        )
      }
      time={time}
      actions={
        open &&
        leadsElsewhere && (
          <Tooltip.Button
            aria-label={t("common.openSession")}
            variant="ghost"
            isIconOnly
            onClick={() => elsewhere && open(elsewhere)}
            style={elsewhere ? undefined : { visibility: "hidden" }}
          >
            <Icon glyph={ArrowUpRight} />
          </Tooltip.Button>
        )
      }
      notice={failure && <Notice status="warning">{failure.text}</Notice>}
    >
      <Capture
        t={t}
        context={context}
        operations={operations}
        id={id}
        title={title}
        problem={problem && problemText(problem, t)}
      />
    </RecordDisclosure>
  );
}

/** What the watch saw and handed over. */
function Capture({
  t,
  context,
  operations,
  id,
  title,
  problem,
}: Pick<HistoryProps, "t" | "context" | "operations" | "title"> & {
  id: string;
  problem: string | undefined;
}) {
  const read = useRuntimeSnapshot(
    context,
    [],
    (signal) => operations.query(METHODS.event, { id }, signal),
    { subject: id },
  );
  const capture = read.value?.capture;
  return (
    <RecordGroup>
      {problem && <RecordBody>{problem}</RecordBody>}
      <SnapshotStatus
        snapshot={read}
        placeholder={<SkeletonText label={t("common.loading")} />}
        t={t}
      />
      {capture?.kind === "resync" && (
        <Metadata>{t("history.resync.sub")}</Metadata>
      )}
      {capture && (
        <Facts
          layout="rows"
          values={[
            [
              t("rule"),
              capture.trigger.title === title ? null : capture.trigger.title,
            ],
            [t("paths"), <Paths paths={capture.paths} />],
            [
              t("instructions"),
              <span {...stylex.props(vocab.wrapText)}>
                {capture.trigger.instructions}
              </span>,
            ],
          ]}
        />
      )}
    </RecordGroup>
  );
}
