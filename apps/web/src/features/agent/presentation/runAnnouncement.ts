import { type MessageKey } from "@/lib/i18n/index";
import { type AgentRunView } from "@/features/agent/public/sessionView";
import {
  terminalRunPresentationState,
  type TerminalRunPresentationState,
} from "@/features/agent/application/view/runOutcome";

type RunAnnouncement = TerminalRunPresentationState | "running" | "needsInput" | null;

export function runAnnouncement(
  status: AgentRunView["status"] | "idle",
  outcome: AgentRunView["outcome"],
): RunAnnouncement {
  switch (status) {
    case "running":
      return "running";
    case "waiting":
      return "needsInput";
    case "finished":
      return terminalRunPresentationState(outcome);
    default:
      return null;
  }
}

const KEY: Record<Exclude<RunAnnouncement, null>, MessageKey> = {
  running: "announce.running",
  needsInput: "announce.needsInput",
  finished: "announce.finished",
  error: "announce.error",
  canceled: "announce.canceled",
  unconfirmed: "announce.unconfirmed",
};

export function runAnnouncementKey(announcement: RunAnnouncement): MessageKey | null {
  return announcement === null ? null : KEY[announcement];
}
