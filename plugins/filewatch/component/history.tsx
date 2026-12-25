import * as stylex from "@stylexjs/stylex";
import { useEffect, useLayoutEffect, useRef, useState, type Ref } from "react";
import {
  failureText,
  problemText,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { ArrowUpRight } from "@flame/icons/react";
import {
  Button,
  dayKey,
  Disclosure,
  Facts,
  formatClock,
  formatDay,
  Icon,
  Metadata,
  Notice,
  PanelSection,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  Tooltip,
  vocab,
  type Tone,
  SkeletonText,
} from "@flame/ui";
import type { MethodOutputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";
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
  const [shown, setShown] = useState(PAGE);
  const rows = observations.slice(0, shown);
  const runs = useRuns(context, rows);
  const days = Map.groupBy(rows, ({ observedAt }) => dayKey(observedAt));
  const elsewhere = ({ destination }: Observation) =>
    destination &&
    destination.sessionId !== context.sessionId &&
    runs.value?.get(destination.runId) !== null
      ? destination.sessionId
      : undefined;
  const leadsElsewhere = rows.some(elsewhere);
  const continued = observations[shown - PAGE]?.id;
  const firstRevealed = useRef<HTMLButtonElement>(null);
  // The button that revealed these rows may be gone, and reading goes on here.
  useLayoutEffect(() => {
    if (shown > PAGE) firstRevealed.current?.focus({ preventScroll: true });
  }, [shown]);
  return (
    <>
      {runs.error !== undefined && (
        <Notice
          status="warning"
          title={t("history.unread")}
          action={{
            label: t("common.retry"),
            onClick: runs.reload,
            isPending: runs.loading,
          }}
        >
          {failureText(runs.error, t)}
        </Notice>
      )}
      {Array.from(days, ([day, entries]) => (
        <PanelSection
          key={day}
          title={formatDay(locale, entries[0]!.observedAt)}
        >
          <RecordGroup variant="list">
            {entries.map((observation) => (
              <ObservationRow
                key={observation.id}
                {...props}
                observation={observation}
                elsewhere={elsewhere(observation)}
                leadsElsewhere={leadsElsewhere}
                run={
                  observation.destination &&
                  runs.value?.get(observation.destination.runId)
                }
                triggerRef={
                  observation.id === continued ? firstRevealed : undefined
                }
              />
            ))}
          </RecordGroup>
        </PanelSection>
      ))}
      {observations.length > shown && (
        <div>
          <Button
            variant="tertiary"
            onClick={() => setShown((current) => current + PAGE)}
          >
            {t("history.earlier")}
          </Button>
        </div>
      )}
    </>
  );
}

function ObservationRow({
  t,
  locale,
  context,
  operations,
  title,
  observation: { id, kind, firstPath, pathCount, observedAt, destination },
  elsewhere,
  leadsElsewhere,
  run,
  triggerRef,
}: HistoryProps & {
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
  const state = !destination
    ? "pending"
    : run === null
      ? "deleted"
      : (run?.outcome?.kind ?? run?.status);
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger ref={triggerRef}>
          <RecordSummary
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
            time={
              <time dateTime={observedAt}>
                {formatClock(locale, observedAt)}
              </time>
            }
          />
          <Disclosure.Indicator />
        </Disclosure.Trigger>
        {open && leadsElsewhere && (
          <Tooltip.Button
            aria-label={t("common.openSession")}
            variant="ghost"
            isIconOnly
            onClick={() => elsewhere && open(elsewhere)}
            style={elsewhere ? undefined : { visibility: "hidden" }}
          >
            <Icon glyph={ArrowUpRight} />
          </Tooltip.Button>
        )}
      </Disclosure.Heading>
      {failure && <Notice status="warning">{failure.text}</Notice>}
      <Disclosure.Content>
        <Disclosure.Body>
          <Capture
            t={t}
            operations={operations}
            id={id}
            title={title}
            problem={
              run?.outcome?.kind === "failed"
                ? problemText(run.outcome.problem, t)
                : undefined
            }
          />
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

/** What the watch saw and handed over. */
function Capture({
  t,
  operations,
  id,
  title,
  problem,
}: Pick<HistoryProps, "t" | "operations" | "title"> & {
  id: string;
  problem: string | undefined;
}) {
  const [read, setRead] = useState<{
    capture?: MethodOutputs[typeof METHODS.event]["capture"];
    error?: unknown;
  }>();
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const reader = new AbortController();
    operations.query(METHODS.event, { id }, reader.signal).then(
      ({ capture }) => {
        if (!reader.signal.aborted) setRead({ capture });
      },
      (error) => {
        if (!reader.signal.aborted) setRead({ error });
      },
    );
    return () => reader.abort();
  }, [operations, id, attempt]);
  const { capture, error } = read ?? {};
  return (
    <RecordGroup>
      {problem && <RecordBody>{problem}</RecordBody>}
      {!read && <SkeletonText label={t("common.loading")} />}
      {error !== undefined && (
        <Notice
          status="danger"
          action={{
            label: t("common.retry"),
            onClick: () => setAttempt((current) => current + 1),
          }}
        >
          {failureText(error, t)}
        </Notice>
      )}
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
