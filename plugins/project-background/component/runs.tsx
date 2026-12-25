import {
  problemText,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { BackgroundRun } from "@flame/runtime-client/wire";
import {
  DaySections,
  formatClock,
  Notice,
  RecordButton,
  RecordMeta,
  RecordSummary,
  type Tone,
} from "@flame/ui";

/** What the events of the plugins that Flame brings along are called. */
const EVENTS: Readonly<Record<string, string>> = {
  schedule: "event.schedule",
  filewatch: "event.filewatch",
};

const NEEDS_A_LOOK: Partial<Record<string, Tone>> = {
  waiting: "warning",
  lost: "warning",
  failed: "danger",
  timedOut: "danger",
};

interface RunsProps {
  context: WorkbenchContext;
  locale: string;
  t: Translate;
}

export function Runs({
  runs,
  ...props
}: RunsProps & { runs: readonly BackgroundRun[] }) {
  return (
    <DaySections
      records={runs}
      at={({ admittedAt }) => admittedAt}
      locale={props.locale}
    >
      {(run) => <RunRow key={run.runId} {...props} run={run} />}
    </DaySections>
  );
}

function RunRow({
  context,
  run: { title, trigger, sessionId, status, outcome, admittedAt },
  locale,
  t,
}: RunsProps & { run: BackgroundRun }) {
  const { open, failure } = useSessionOpener(context, t);
  const event = EVENTS[trigger.event];
  const state = outcome?.kind ?? status;
  const problem = outcome && "problem" in outcome && outcome.problem;
  return (
    <>
      <RecordButton disabled={!open} onClick={() => open?.(sessionId)}>
        <RecordSummary
          title={title}
          status={
            <RecordMeta>
              {event && t(event)}
              {state !== "completed" && (
                <RecordMeta tone={NEEDS_A_LOOK[state]}>
                  {t(`run.${state}`)}
                </RecordMeta>
              )}
            </RecordMeta>
          }
          time={
            <time dateTime={admittedAt}>{formatClock(locale, admittedAt)}</time>
          }
          description={problem && problemText(problem, t)}
        />
      </RecordButton>
      {failure && <Notice status="warning">{failure.text}</Notice>}
    </>
  );
}
