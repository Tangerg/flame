import type { CallPluginRequest, Run, SessionCard } from "@flame/runtime-client/wire";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../plugins/filewatch/package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "../../../../plugins/filewatch/component/methods";
import { VISUAL_NOW, VISUAL_WORKSPACE_ID, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { run, VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { VISUAL_FILE_WATCH_BINDING } from "./componentSnapshots";
import { VisualLostReply, visualPluginRefusal } from "./visualRefusal";

type Settings = MethodOutputs[typeof METHODS.get];
type Trigger = NonNullable<Settings["trigger"]>;
type Status = MethodOutputs[typeof METHODS.status];
type Observation = MethodOutputs[typeof METHODS.event];

const VISUAL_FILE_WATCH_STATES = [
  "watching",
  "off",
  "failed",
  "inactive",
  "stalled",
  "elsewhere",
  "deleted",
  "separate",
  "conflict",
  "lost",
] as const;
export type VisualFileWatchState = (typeof VISUAL_FILE_WATCH_STATES)[number];

export const isVisualFileWatchState = (value: string | null): value is VisualFileWatchState =>
  VISUAL_FILE_WATCH_STATES.includes(value as VisualFileWatchState);

const TRIGGER: Trigger = {
  title: "Keep the export docs current",
  instructions:
    "Compare docs/exports.md with the export formats the report provider now registers. Update the table and its examples when they differ, and list what changed.",
  paths: [
    "docs/exports.md",
    "plugins/usagereports/component",
    "plugins/usagereports/contracts/reports.schema.json",
  ],
  workspaceId: VISUAL_WORKSPACE_ID,
  workspace: VISUAL_WORKSPACE_PATH,
  targetSessionId: VISUAL_SESSION_ID,
};

/** The rule can go on with another conversation, one that is gone, or none in particular. */
export const VISUAL_FOLLOWED_SESSION: SessionCard = {
  session: {
    id: "session-export-docs",
    historyId: "history-export-docs",
    version: "visual_1",
    title: "Export documentation",
    workspaceId: VISUAL_WORKSPACE_ID,
    createdAt: new Date(VISUAL_NOW - 86400000).toISOString(),
    lastActivityAt: new Date(VISUAL_NOW).toISOString(),
    updatedAt: new Date(VISUAL_NOW).toISOString(),
    isolated: false,
  },
  activity: "idle",
  defaults: { version: "visual-defaults" },
  preferences: { version: "visual-preferences", favorite: false },
  openRequests: 0,
  hasFailedChild: false,
};

function recordedTrigger(state: VisualFileWatchState): Trigger {
  if (state === "elsewhere") {
    return { ...TRIGGER, targetSessionId: VISUAL_FOLLOWED_SESSION.session.id };
  }
  if (state === "deleted") return { ...TRIGGER, targetSessionId: "session-deleted" };
  if (state !== "separate") return TRIGGER;
  const { targetSessionId: _, ...rule } = TRIGGER;
  return { ...rule, provider: "openai", model: "gpt-5.6-sol" };
}

interface RecordedObservation {
  id: string;
  // Minutes before the recorded moment.
  observed: number;
  kind?: "resync";
  paths: string[];
  revision?: number;
  title?: string;
  run?: Pick<Run, "status" | "outcome">;
  refusal?: Observation["refusal"];
}

const completed: RecordedObservation["run"] = {
  status: "finished",
  outcome: { kind: "completed" },
};

const RECORDED: readonly RecordedObservation[] = [
  { id: "obs-09", observed: 1, paths: ["docs/exports.md", "plugins/usagereports/component"] },
  {
    id: "obs-08",
    observed: 7,
    paths: ["plugins/usagereports/component"],
    run: { status: "running" },
  },
  { id: "obs-07", observed: 54, paths: ["docs/exports.md"], run: completed },
  {
    id: "obs-06",
    observed: 190,
    paths: TRIGGER.paths,
    run: {
      status: "finished",
      outcome: {
        kind: "failed",
        problem: {
          code: "model_unavailable",
          message: "The model provider refused the request.",
          recovery: "review",
        },
      },
    },
  },
  {
    id: "obs-10",
    observed: 460,
    paths: ["docs/exports.md"],
    refusal: { code: "not_found" },
  },
  { id: "obs-05", observed: 1210, kind: "resync", paths: TRIGGER.paths, run: completed },
  {
    id: "obs-04",
    observed: 1390,
    paths: ["plugins/usagereports/contracts/reports.schema.json"],
    run: { status: "finished", outcome: { kind: "canceled" } },
  },
  {
    id: "obs-03",
    observed: 4320,
    revision: 4,
    title: "Check the export schema",
    paths: ["plugins/usagereports/contracts/reports.schema.json"],
    run: completed,
  },
];

const REVISION = 6;

const minutesAgo = (minutes: number) => new Date(VISUAL_NOW - minutes * 60_000).toISOString();

// A rule that has been at work for days.
const ACCUMULATED = Array.from({ length: 6 }, (_, round) =>
  RECORDED.map((record) => ({
    ...record,
    id: `${record.id}-${round}`,
    observed: record.observed + round * 4_400,
    ...(round && !record.refusal && { run: completed }),
  })),
).flat();

function visualObservation(record: RecordedObservation, rule: Trigger): Observation {
  return {
    capture: {
      invocation: {
        id: record.id,
        origin: "service",
        target: { scope: "installation", reference: VISUAL_FILE_WATCH_BINDING.installationId },
      },
      kind: record.kind ?? "changed",
      observedAt: minutesAgo(record.observed),
      paths: [...record.paths],
      revision: record.revision ?? REVISION,
      trigger: { ...rule, ...(record.title && { title: record.title }) },
    },
    ...(record.run && {
      destination: {
        runId: `run-${record.id}`,
        sessionId: rule.targetSessionId ?? `session-${record.id}`,
      },
    }),
    refusal: record.refusal,
  };
}

const refuse = visualPluginRefusal(VISUAL_FILE_WATCH_BINDING);

const cleanPath = (path: string) =>
  path === "." ||
  (path.trim() !== "" &&
    !path.startsWith("/") &&
    path.split("/").every((part) => part !== "" && part !== "." && part !== ".."));

/** The recorded backend's one rule, with the refusals its own validation gives. */
export class VisualFileWatch {
  #settings: Settings;
  #status: Status;
  // What happens to the first change: someone else is quicker, or its answer never arrives.
  #mishap?: "conflict" | "lost";
  readonly #rule: Trigger;
  readonly #recorded: readonly RecordedObservation[];

  constructor(
    state: VisualFileWatchState,
    private readonly changed: () => void,
  ) {
    const off = state === "off";
    if (state === "conflict" || state === "lost") this.#mishap = state;
    this.#rule = recordedTrigger(state);
    this.#settings = off
      ? { revision: 1 }
      : { revision: REVISION, trigger: structuredClone(this.#rule) };
    this.#status = {
      phase: off ? "disabled" : state === "failed" || state === "inactive" ? state : "watching",
      revision: state === "inactive" ? 0 : this.#settings.revision,
      ...(state === "failed" && { error: "too many open files in system" }),
      ...(state === "stalled" && {
        dispatchError: "project background work is paused or its admission limit was reached",
      }),
    };
    this.#recorded = off
      ? []
      : state === "elsewhere"
        ? ACCUMULATED
        : state === "stalled"
          ? RECORDED
          : RECORDED.slice(1);
  }

  call({ operation, input }: CallPluginRequest): unknown {
    switch (operation) {
      case METHODS.get:
        return structuredClone(this.#settings);
      case METHODS.status:
        return { ...this.#status };
      case METHODS.events:
        return this.#recorded.map((record) => {
          const { capture, destination, refusal } = visualObservation(record, this.#rule);
          const { kind, observedAt, paths, revision } = capture;
          return {
            id: record.id,
            kind,
            observedAt,
            firstPath: paths[0]!,
            pathCount: paths.length,
            revision,
            destination,
            refusal,
          };
        });
      case METHODS.event: {
        const { id } = input as MethodInputs[typeof METHODS.event];
        const record = this.#recorded.find((candidate) => candidate.id === id);
        return record
          ? visualObservation(record, this.#rule)
          : refuse("observation_not_found", "filewatch: observation not found", operation);
      }
      case METHODS.configure:
        return this.#configure(input as MethodInputs[typeof METHODS.configure]);
      default:
        throw new Error(`Visual file watch has no response for "${operation}"`);
    }
  }

  runs(sessionId: string | undefined): Run[] {
    return this.#recorded.flatMap((record) => {
      const { destination } = visualObservation(record, this.#rule);
      const { observed, run: work } = record;
      return work && destination && (!sessionId || sessionId === destination.sessionId)
        ? [
            run(work.status, {
              id: destination.runId,
              sessionId: destination.sessionId,
              createdAt: minutesAgo(observed),
              outcome: work.outcome,
              ...(work.status === "finished" && { finishedAt: minutesAgo(observed - 1) }),
            }),
          ]
        : [];
    });
  }

  #configure({ expectedRevision, trigger }: MethodInputs[typeof METHODS.configure]): Settings {
    const mishap = this.#mishap;
    this.#mishap = undefined;
    if (mishap === "conflict") {
      this.#settings = {
        revision: Number(this.#settings.revision) + 1,
        trigger: { ...this.#rule, title: "Check the export schema" },
      };
      this.#status = { phase: "watching", revision: this.#settings.revision };
      this.changed();
    }
    if (Number(expectedRevision) !== Number(this.#settings.revision)) {
      refuse("revision_conflict", "filewatch: configuration revision differs", METHODS.configure);
    }
    if (trigger && !trigger.paths.every(cleanPath)) {
      refuse("invalid_trigger", "filewatch: invalid trigger", METHODS.configure);
    }
    const applied = this.#settings.revision;
    const revision = Number(applied) + 1;
    this.#settings = trigger ? { revision, trigger: structuredClone(trigger) } : { revision };
    this.#status = { phase: this.#status.phase, revision: applied };
    // The watcher restarts after it has answered.
    setTimeout(() => {
      this.#status = { phase: trigger ? "watching" : "disabled", revision };
      this.changed();
    }, 900);
    this.changed();
    if (mishap === "lost") throw new VisualLostReply({ output: structuredClone(this.#settings) });
    return structuredClone(this.#settings);
  }
}
