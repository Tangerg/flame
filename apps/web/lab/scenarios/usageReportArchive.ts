import type { CallPluginRequest } from "@flame/runtime-client/wire";
import type {
  MethodInputs,
  MethodOutputs,
} from "../../../../plugins/usagereports/component/methods.generated";
import { LIMITS } from "../../../../plugins/usagereports/contracts/limits";
import { METHODS } from "../../../../plugins/usagereports/contracts/methods";
import { VISUAL_USAGE_REPORTS, VISUAL_USAGE_REPORTS_BINDING } from "./componentSnapshots";
import { VisualLostReply, visualPluginRefusal } from "./visualRefusal";

type Report = MethodOutputs[typeof METHODS.get];

const VISUAL_ARCHIVE_STATES = ["saved", "empty", "full", "lost"] as const;
export type VisualArchiveState = (typeof VISUAL_ARCHIVE_STATES)[number];

export const isVisualArchiveState = (value: string | null): value is VisualArchiveState =>
  VISUAL_ARCHIVE_STATES.includes(value as VisualArchiveState);

const header = ({ id, period, observedAt, since }: Report) => ({ id, period, observedAt, since });

const refuse = visualPluginRefusal(VISUAL_USAGE_REPORTS_BINDING);

const HOUR = 3_600_000;

/** A full archive refuses everything it is asked to change. */
function recorded(state: VisualArchiveState): Report[] {
  if (state === "empty") return [];
  if (state !== "full") return structuredClone([...VISUAL_USAGE_REPORTS]);
  const daily = VISUAL_USAGE_REPORTS[1]!;
  return Array.from({ length: LIMITS.maxReports }, (_, index) => {
    const end = Date.parse(daily.observedAt) - index * 24 * HOUR;
    return {
      ...daily,
      id: index.toString(16).padStart(64, "0"),
      observedAt: new Date(end).toISOString(),
      since: new Date(end - 24 * HOUR).toISOString(),
    };
  });
}

export class VisualUsageReports {
  #reports: Report[];
  #lost: boolean;

  constructor(
    private readonly state: VisualArchiveState,
    private readonly changed: () => void,
  ) {
    this.#reports = recorded(state);
    this.#lost = state === "lost";
  }

  call({ operation, input }: CallPluginRequest): unknown {
    switch (operation) {
      case METHODS.list:
        return { reports: this.#reports.map(header) };
      case METHODS.get: {
        const { id } = input as MethodInputs[typeof METHODS.get];
        const report = this.#reports.find((candidate) => candidate.id === id);
        return report ?? refuse("report_not_found", "usage report not found", operation);
      }
      case METHODS.capture: {
        if (this.state === "full") {
          refuse("archive_capacity", "usage report archive is full", operation);
        }
        const { period } = input as MethodInputs[typeof METHODS.capture];
        const now = Date.now();
        const saved: Report = {
          ...VISUAL_USAGE_REPORTS[period === "weekly" ? 0 : 1]!,
          id: crypto.randomUUID().replaceAll("-", "").repeat(2),
          period,
          observedAt: new Date(now).toISOString(),
          since: new Date(now - (period === "weekly" ? 7 : 1) * 24 * HOUR).toISOString(),
        };
        this.#reports.unshift(saved);
        return this.#settled(header(saved));
      }
      case METHODS.delete: {
        const { id } = input as MethodInputs[typeof METHODS.delete];
        if (this.state === "full") {
          refuse("archive_unavailable", "usage report archive is read-only", operation);
        }
        this.#reports = this.#reports.filter((report) => report.id !== id);
        return this.#settled({ id });
      }
      default:
        throw new Error(`Visual usage reports has no response for "${operation}"`);
    }
  }

  #settled<Output>(output: Output): Output {
    this.changed();
    if (!this.#lost) return output;
    this.#lost = false;
    throw new VisualLostReply({ output });
  }
}
