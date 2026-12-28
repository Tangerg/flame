import type { ReactElement } from "react";
import {
  problemText,
  useSessionOpener,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { BackgroundRun } from "@flame/runtime-client/wire";
import {
  DaySections,
  Notice,
  RecordEntry,
  RecordMeta,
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
      {(run, time) => (
        <RunRow key={run.runId} {...props} run={run} time={time} />
      )}
    </DaySections>
  );
}

function RunRow({
  context,
  run: { title, trigger, sessionId, status, outcome },
  time,
  t,
}: RunsProps & { run: BackgroundRun; time: ReactElement }) {
  const { open, failure } = useSessionOpener(context, t);
  const event = EVENTS[trigger.event];
  const state = outcome?.kind ?? status;
  const problem = outcome && "problem" in outcome && outcome.problem;
  return (
    <>
      <RecordEntry
        disabled={!open}
        onOpen={() => open?.(sessionId)}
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
        time={time}
        description={problem && problemText(problem, t)}
      />
      {failure && <Notice status="warning">{failure.text}</Notice>}
    </>
  );
}
