import type {
  Background,
  BackgroundPolicy,
  BackgroundRun,
  GetBackgroundRequest,
  SetBackgroundPolicyRequest,
} from "@flame/runtime-client/wire";
import { VISUAL_NOW } from "./agentFixtureFacts";
import { VISUAL_SESSION_ID } from "./agentSessionSnapshots";
import { VISUAL_FILE_WATCH_BINDING, VISUAL_SCHEDULES_BINDING } from "./componentSnapshots";
import { VISUAL_PROJECTS } from "./scheduleSnapshot";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

// `full` has reached its limits. The first command of `conflict` meets a change
// made elsewhere, and the answer to that of `lost` never arrives.
const VISUAL_BACKGROUND_STATES = [
  "empty",
  "full",
  "conflict",
  "lost",
  "unread",
  "partial",
] as const;
export type VisualBackgroundState = (typeof VISUAL_BACKGROUND_STATES)[number];

export const isVisualBackgroundState = (value: string | null): value is VisualBackgroundState =>
  VISUAL_BACKGROUND_STATES.includes(value as VisualBackgroundState);

const HOUR = 3_600_000;
const PAGE = 8;
const SOURCES = { schedule: VISUAL_SCHEDULES_BINDING, filewatch: VISUAL_FILE_WATCH_BINDING };

type Result = Pick<BackgroundRun, "status" | "outcome">;
const done: Result = { status: "finished", outcome: { kind: "completed" } };
const failed: Result = {
  status: "finished",
  outcome: {
    kind: "failed",
    problem: {
      code: "model_unavailable",
      message: "the model provider did not answer",
      recovery: "review",
    },
  },
};

const RECENT: readonly [
  hoursAgo: number,
  event: keyof typeof SOURCES,
  title: string,
  result: Result,
  session?: string,
][] = [
  [0.4, "filewatch", "Keep the export docs current", { status: "running" }],
  [2, "schedule", "Nightly dependency audit", { status: "waiting" }],
  [6, "schedule", "Morning report", done],
  [9, "filewatch", "Keep the export docs current", failed],
  [26, "schedule", "Morning report", done, "session-deleted"],
  [
    29,
    "schedule",
    "Compare the invoices of the last month with what the finance service has booked for each customer",
    { status: "finished", outcome: { kind: "canceled" } },
  ],
  [33, "schedule", "Nightly dependency audit", done],
  [50, "schedule", "Morning report", done],
  [
    57,
    "schedule",
    "Nightly dependency audit",
    { ...done, outcome: { kind: "lost", lossReason: "restart" } },
  ],
  [74, "schedule", "Morning report", done],
];

const runs = (projectId: string): BackgroundRun[] =>
  RECENT.map(([hoursAgo, event, title, result, sessionId = VISUAL_SESSION_ID], index) => ({
    ...result,
    runId: `background-${String(index)}`,
    sessionId,
    title,
    admittedAt: new Date(VISUAL_NOW - hoursAgo * HOUR).toISOString(),
    trigger: {
      source: SOURCES[event],
      projectId,
      event,
      occurrenceId: `${event}-${String(index)}`,
      occurrenceVersion: "1",
    },
  }));

export class VisualBackground {
  #state: VisualBackgroundState | undefined;
  #policy = { maxActive: 2, maxDailyRuns: 20, paused: false };
  #version = 1;

  constructor(
    state: VisualBackgroundState | undefined,
    private readonly changed: () => void,
  ) {
    this.#state = state;
    this.#policy.paused = state === "partial";
  }

  read({ projectId, cursor }: GetBackgroundRequest): Background {
    if (
      this.#state === "unread" ||
      (this.#state === "partial" && projectId === VISUAL_PROJECTS[0]!.id)
    ) {
      if (this.#state === "partial") this.#state = undefined;
      throw new VisualRefusal("unavailable", "The background work could not be read.");
    }
    const recent =
      this.#state === "empty" || projectId !== VISUAL_PROJECTS[0]!.id ? [] : runs(projectId);
    const start = Number(cursor ?? 0);
    const full = this.#state === "full";
    return {
      policy: { ...this.#policy, version: String(this.#version) },
      active: full ? this.#policy.maxActive : recent.length ? 1 : 0,
      admittedToday: full ? this.#policy.maxDailyRuns : recent.length ? 4 : 0,
      dailyResetAt: "2026-08-01T00:00:00Z",
      recent: {
        items: recent.slice(start, start + PAGE),
        ...(start + PAGE < recent.length && { next: String(start + PAGE) }),
      },
    };
  }

  async save({ policy }: SetBackgroundPolicyRequest): Promise<BackgroundPolicy> {
    await new Promise((resolve) => setTimeout(resolve, 400));
    const mishap = this.#state;
    if (mishap === "conflict" || mishap === "lost") this.#state = undefined;
    if (mishap === "conflict") {
      this.#policy = { ...this.#policy, maxActive: 4 };
      this.#version += 1;
    }
    try {
      const { version, ...next } = policy;
      if (version !== String(this.#version)) {
        throw new VisualRefusal("version_conflict", "version_conflict", true);
      }
      this.#policy = next;
      this.#version += 1;
      const saved = { ...next, version: String(this.#version) };
      if (mishap === "lost") throw new VisualLostReply(saved);
      return saved;
    } finally {
      this.changed();
    }
  }
}
