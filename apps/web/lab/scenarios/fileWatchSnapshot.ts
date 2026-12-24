import type { CallPluginRequest, Run } from "@flame/runtime-client/wire";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../plugins/filewatch/package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "../../../../plugins/filewatch/component/methods";
import { VISUAL_NOW, VISUAL_WORKSPACE_ID, VISUAL_WORKSPACE_PATH } from "./agentFixtureFacts";
import { run, VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { VISUAL_FILE_WATCH_BINDING } from "./componentSnapshots";
import { VisualRefusal } from "./visualRefusal";

type Settings = MethodOutputs[typeof METHODS.get];
type Trigger = NonNullable<Settings["trigger"]>;
type Status = MethodOutputs[typeof METHODS.status];
type Observation = MethodOutputs[typeof METHODS.event];

const VISUAL_FILE_WATCH_STATES = ["watching", "off", "failed", "inactive", "stalled"] as const;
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

interface RecordedObservation {
  id: string;
  // Minutes before the recorded moment.
  observed: number;
  kind?: "resync";
  paths: string[];
  revision?: number;
  title?: string;
  run?: Pick<Run, "status" | "outcome">;
}

const completed: RecordedObservation["run"] = {
  status: "finished",
  outcome: { kind: "completed", unresolved: [] },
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
        unresolved: [],
        problem: {
          code: "model_unavailable",
          message: "The model provider refused the request.",
          recovery: "review",
        },
      },
    },
  },
  { id: "obs-05", observed: 1210, kind: "resync", paths: TRIGGER.paths, run: completed },
  {
    id: "obs-04",
    observed: 1390,
    paths: ["plugins/usagereports/contracts/reports.schema.json"],
    run: { status: "finished", outcome: { kind: "canceled", unresolved: [] } },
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

function visualObservation(record: RecordedObservation): Observation {
  return {
    capture: {
      generation: "visual-generation",
      invocation: {
        id: record.id,
        origin: "service",
        target: { scope: "installation", reference: VISUAL_FILE_WATCH_BINDING.installationId },
      },
      kind: record.kind ?? "changed",
      observedAt: minutesAgo(record.observed),
      paths: [...record.paths],
      revision: record.revision ?? REVISION,
      sequence: Number(record.id.slice(-2)),
      trigger: { ...TRIGGER, ...(record.title && { title: record.title }) },
    },
    ...(record.run && {
      destination: { runId: `run-${record.id}`, sessionId: VISUAL_SESSION_ID },
    }),
  };
}

function refuse(code: string, message: string, operation: string): never {
  throw new VisualRefusal("plugin_refused", message, true, {
    code,
    message,
    operation,
    source: VISUAL_FILE_WATCH_BINDING,
  });
}

const cleanPath = (path: string) =>
  path === "." ||
  (path.trim() !== "" &&
    !path.startsWith("/") &&
    path.split("/").every((part) => part !== "" && part !== "." && part !== ".."));

// The recorded backend's one rule, with the refusals its own validation gives.
export class VisualFileWatch {
  #settings: Settings;
  #status: Status;
  readonly #recorded: readonly RecordedObservation[];

  constructor(
    state: VisualFileWatchState,
    private readonly changed: () => void,
  ) {
    const off = state === "off";
    this.#settings = off
      ? { revision: 1 }
      : { revision: REVISION, trigger: structuredClone(TRIGGER) };
    this.#status = {
      phase: off ? "disabled" : state === "failed" || state === "inactive" ? state : "watching",
      revision: state === "inactive" ? 0 : this.#settings.revision,
      ...(state === "failed" && { error: "too many open files in system" }),
      ...(state === "stalled" && {
        dispatchError: "the model gpt-5.6-sol is not available from openai",
      }),
    };
    this.#recorded = off ? [] : state === "stalled" ? RECORDED : RECORDED.slice(1);
  }

  call({ operation, input }: CallPluginRequest): unknown {
    switch (operation) {
      case METHODS.get:
        return structuredClone(this.#settings);
      case METHODS.status:
        return { ...this.#status };
      case METHODS.events:
        return this.#recorded.map((record) => {
          const { capture, destination } = visualObservation(record);
          const { kind, observedAt, paths, revision } = capture;
          return {
            id: record.id,
            kind,
            observedAt,
            pathCount: paths.length,
            revision,
            destination,
          };
        });
      case METHODS.event: {
        const { id } = input as MethodInputs[typeof METHODS.event];
        const record = this.#recorded.find((candidate) => candidate.id === id);
        return record
          ? visualObservation(record)
          : refuse("observation_not_found", "filewatch: observation not found", operation);
      }
      case METHODS.configure:
        return this.#configure(input as MethodInputs[typeof METHODS.configure]);
      default:
        throw new Error(`Visual file watch has no response for "${operation}"`);
    }
  }

  runs(sessionId: string | undefined): Run[] {
    return this.#recorded.flatMap(({ id, observed, run: work }) =>
      work && (!sessionId || sessionId === VISUAL_SESSION_ID)
        ? [
            run(work.status, {
              id: `run-${id}`,
              createdAt: minutesAgo(observed),
              outcome: work.outcome,
              ...(work.status === "finished" && { finishedAt: minutesAgo(observed - 1) }),
            }),
          ]
        : [],
    );
  }

  #configure({ expectedRevision, trigger }: MethodInputs[typeof METHODS.configure]): Settings {
    if (Number(expectedRevision) !== Number(this.#settings.revision))
      refuse("revision_conflict", "filewatch: configuration revision differs", METHODS.configure);
    if (trigger && !trigger.paths.every(cleanPath))
      refuse("invalid_trigger", "filewatch: invalid trigger", METHODS.configure);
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
    return structuredClone(this.#settings);
  }
}
