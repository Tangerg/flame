import type { CallPluginRequest, Project } from "@flame/runtime-client/wire";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../plugins/schedules/package/io.github.tangerg.flame/contracts/methods.generated";
import { METHODS } from "../../../../plugins/schedules/component/methods";
import { VISUAL_NOW, VISUAL_WORKSPACE, visualFolder } from "./agentFixtureFacts";
import { VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { VISUAL_SCHEDULES_BINDING } from "./componentSnapshots";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

type Schedule = MethodOutputs[typeof METHODS.list]["rows"][number];

const VISUAL_SCHEDULE_COMMANDS = ["conflict", "removed", "lost", "superseded"] as const;
export type VisualScheduleCommand = (typeof VISUAL_SCHEDULE_COMMANDS)[number];

export const isVisualScheduleCommand = (value: string | null): value is VisualScheduleCommand =>
  VISUAL_SCHEDULE_COMMANDS.includes(value as VisualScheduleCommand);

export const VISUAL_PROJECTS: readonly Project[] = [
  { id: "project-reports", name: "Usage reports" },
  { id: "project-agent", name: "Agent framework" },
].map((project) => ({
  ...project,
  archived: false,
  instructions: "",
  version: "1",
  createdAt: "2026-07-20T08:00:00Z",
  updatedAt: "2026-07-20T08:00:00Z",
}));

const NEXT_RUN = "2026-08-01T02:00:00Z";
const MOVED = { cron: "45 7 * * *", timeZone: "UTC" };
function selection(locator: MethodInputs[typeof METHODS.create]["locator"], operation: string) {
  if (locator.kind === "default") return { cwd: "", workspaceId: undefined };
  const folder = visualFolder(locator);
  if (!folder) return refuse("workspace", "schedules: workspace is unavailable", operation);
  return { cwd: folder.path, workspaceId: folder.id };
}

const NO_MODEL = { provider: "", model: "", reasoningEffort: "" };

const DRAFT = {
  revision: 3,
  title: "",
  timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
  cwd: VISUAL_WORKSPACE.path,
  workspaceId: VISUAL_WORKSPACE.id,
  modelSelection: NO_MODEL,
  createdAt: "2026-07-28T08:00:00Z",
};

const SCHEDULES: readonly Schedule[] = [
  {
    ...DRAFT,
    id: "sch_nightly",
    title: "Nightly dependency audit",
    instructions: [
      "Inspect workspace dependencies.",
      "Run accepted checks.",
      "",
      "Report:",
      "- State concrete risks.",
      "- Preserve exact output.",
      "",
      `/Users/visual/${"retained-evidence-".repeat(8)}request.json`,
    ].join("\n"),
    cron: "0 2 * * *",
    timeZone: "UTC",
    modelSelection: { provider: "openai", model: "gpt-5.6-sol", reasoningEffort: "medium" },
    latestRun: {
      sessionId: VISUAL_SESSION_ID,
      runId: "run_20260731",
      firedAt: "2026-07-31T02:00:00Z",
    },
    nextRunAt: NEXT_RUN,
  },
  {
    ...DRAFT,
    id: "sch_queue",
    title: "Watch the release queue",
    instructions: "Check the release queue and report anything that has been waiting for an hour.",
    cron: "*/15 * * * *",
    nextRunAt: "2026-07-31T14:45:00Z",
  },
  {
    ...DRAFT,
    id: "sch_standup",
    instructions:
      "Collect what changed since the last working day and draft three points for the standup.\nLink every pull request.",
    cron: "30 9 * * 1,3,5",
    timeZone: "America/New_York",
    projectId: "project-reports",
    latestRefusal: {
      code: "model_unavailable",
      firedAt: "2026-07-31T13:30:00Z",
    },
    nextRunAt: "2026-08-03T13:30:00Z",
  },
  {
    ...DRAFT,
    id: "sch_weekly",
    title: "Weekly maintenance notes",
    instructions: "Summarize maintenance work and open questions.",
    cron: "0 9 * * 1",
  },
  {
    ...DRAFT,
    id: "sch_license",
    title: "Renew the license list",
    instructions: "Compare the third-party licenses with the published list.",
    cron: "0 9 1 1,7 *",
    cwd: "",
    workspaceId: undefined,
    nextRunAt: "2027-01-01T01:00:00Z",
  },
];

const CRON_FIELD = /^(\*|\d+(-\d+)?)(\/\d+)?(,(\*|\d+(-\d+)?)(\/\d+)?)*$/;

function isTimeZone(timeZone: string) {
  try {
    return Boolean(new Intl.DateTimeFormat("en", { timeZone }));
  } catch {
    return false;
  }
}

function refuse(code: string, message: string, operation: string): never {
  throw new VisualRefusal("plugin_refused", message, true, {
    code,
    message,
    operation,
    source: VISUAL_SCHEDULES_BINDING,
  });
}

/** Apply schedule edits to the workspaces and projects in this lab session. */
export class VisualSchedules {
  readonly #rows = structuredClone([...SCHEDULES]);
  #command: VisualScheduleCommand | undefined;

  constructor(
    command: VisualScheduleCommand | undefined,
    private readonly changed: () => void,
  ) {
    this.#command = command;
  }

  call({ operation, input }: CallPluginRequest): MethodOutputs[keyof MethodOutputs] {
    if (operation === METHODS.list) return { rows: structuredClone(this.#rows), nextCursor: "" };
    const command = this.#command;
    this.#command = undefined;
    if (
      (command === "conflict" || command === "removed") &&
      (operation === METHODS.update || operation === METHODS.delete)
    ) {
      const { id, expectedRevision } = input as MethodInputs[typeof METHODS.delete];
      if (command === "removed") {
        this.#change(METHODS.delete, input);
      } else {
        this.#update({ id, expectedRevision, ...MOVED });
      }
      this.changed();
    }
    const result = this.#change(operation, input);
    if (command === "superseded" && "cron" in result) {
      this.#update({ id: result.id, expectedRevision: result.revision, ...MOVED });
    }
    this.changed();
    if (command === "lost" || command === "superseded") {
      throw new VisualLostReply({ output: result });
    }
    return result;
  }

  #change(operation: string, input: unknown): MethodOutputs[keyof MethodOutputs] {
    switch (operation) {
      case METHODS.create:
        return this.#create(input as MethodInputs[typeof METHODS.create]);
      case METHODS.update:
        return this.#update(input as MethodInputs[typeof METHODS.update]);
      case METHODS.delete: {
        const { id, expectedRevision } = input as MethodInputs[typeof METHODS.delete];
        const { revision } = this.#row(id, operation, expectedRevision);
        this.#rows.splice(
          this.#rows.findIndex((row) => row.id === id),
          1,
        );
        return { id, revision };
      }
      case METHODS.runNow: {
        const row = this.#row((input as MethodInputs[typeof METHODS.runNow]).id, operation);
        row.latestRun = {
          sessionId: VISUAL_SESSION_ID,
          runId: `run_${row.id}`,
          firedAt: new Date(VISUAL_NOW).toISOString(),
        };
        delete row.latestRefusal;
        return { sessionId: VISUAL_SESSION_ID, runId: row.latestRun.runId };
      }
      default:
        throw new Error(`Visual schedules has no response for "${operation}"`);
    }
  }

  #create(input: MethodInputs[typeof METHODS.create]): Schedule {
    this.#validate(input, METHODS.create);
    const { enabled, locator, ...draft } = input;
    const schedule: Schedule = {
      ...draft,
      ...selection(locator, METHODS.create),
      modelSelection: draft.modelSelection ?? NO_MODEL,
      id: `sch_${crypto.randomUUID()}`,
      revision: 1,
      createdAt: new Date(VISUAL_NOW).toISOString(),
      ...(enabled && { nextRunAt: NEXT_RUN }),
    };
    this.#rows.unshift(schedule);
    return structuredClone(schedule);
  }

  #update(input: MethodInputs[typeof METHODS.update]): Schedule {
    const { id, expectedRevision, enabled, modelSelection, locator, ...change } = input;
    const row = this.#row(id, METHODS.update, expectedRevision);
    const next = { ...row, ...change, ...(locator && selection(locator, METHODS.update)) };
    this.#validate(next, METHODS.update);
    Object.assign(row, next, {
      revision: Number(row.revision) + 1,
      modelSelection: { ...row.modelSelection, ...modelSelection },
    });
    if (enabled ?? row.nextRunAt !== undefined) {
      row.nextRunAt =
        next.cron === MOVED.cron && next.timeZone === MOVED.timeZone
          ? "2026-08-01T07:45:00Z"
          : NEXT_RUN;
    } else {
      delete row.nextRunAt;
    }
    return structuredClone(row);
  }

  #row(id: string, operation: string, expectedRevision?: Schedule["revision"]): Schedule {
    const row = this.#rows.find((candidate) => candidate.id === id);
    if (!row) return refuse("not_found", "schedule: not found", operation);
    if (expectedRevision !== undefined && Number(expectedRevision) !== Number(row.revision)) {
      return refuse("revision", "schedule: revision conflict", operation);
    }
    return row;
  }

  #validate(
    { cron, timeZone, projectId }: Pick<Schedule, "cron" | "timeZone" | "projectId">,
    operation: string,
  ) {
    const fields = cron.trim().split(/\s+/);
    if (fields.length !== 5 || !fields.every((field) => CRON_FIELD.test(field))) {
      refuse("invalid_cron", `schedule: invalid cron "${cron}"`, operation);
    }
    if (!isTimeZone(timeZone)) {
      refuse("invalid_time_zone", `schedule: invalid time zone "${timeZone}"`, operation);
    }
    if (projectId && !VISUAL_PROJECTS.some(({ id }) => id === projectId)) {
      refuse("invalid_project", "schedule: invalid project", operation);
    }
  }
}
