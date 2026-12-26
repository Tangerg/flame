import type { Outcome, Run, SessionCard } from "@flame/runtime-client/wire";
import { VISUAL_NOW, VISUAL_WORKSPACE_ID } from "./agentFixtureFacts";
import { run, type RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";

function session(root: Run, title: string, openRequests = 0): SessionCard {
  const at = root.finishedAt ?? root.createdAt;
  return {
    session: {
      id: root.sessionId,
      historyId: root.historyId,
      version: "visual_1",
      title,
      workspaceId: VISUAL_WORKSPACE_ID,
      createdAt: root.createdAt,
      lastActivityAt: at,
      updatedAt: at,
      isolated: false,
    },
    activity: root.status === "finished" ? "idle" : root.status,
    favorite: false,
    openRequests,
    hasFailedChild: false,
    ...(root.outcome
      ? { lastRootId: root.id, lastRootOutcome: root.outcome }
      : { activeRootId: root.id }),
  };
}

function ended(id: string, hoursAgo: number, outcome: Outcome) {
  const at = VISUAL_NOW - hoursAgo * 3_600_000;
  return run("finished", {
    id,
    sessionId: "session-" + id,
    historyId: "history-" + id,
    createdAt: new Date(at - 45_000).toISOString(),
    finishedAt: new Date(at).toISOString(),
    activeMs: "45000",
    outcome,
  });
}

export function visualWorkInbox(snapshot: RuntimeAgentSessionSnapshot) {
  const failed = ended("run-export", 1, {
    kind: "failed",
    problem: {
      code: "provider_rejected",
      recovery: "review",
      message: "The selected model does not support PDF files.",
    },
  });
  const timedOut = ended("run-report", 3, { kind: "timedOut" });
  const lost = ended("run-migration", 25, {
    kind: "lost",
    lossReason: "restart",
    detail: "The runtime restarted during the migration.",
  });
  const root = snapshot.runs.find((value) => !value.parentRunId);
  return {
    runs: [failed, timedOut, lost, ...snapshot.runs],
    sessions: [
      ...(root ? [session(root, "Choose checks for the release", snapshot.requests?.length)] : []),
      session(failed, "Extract tables from the annual report"),
      session(timedOut, "Update the weekly usage report"),
      session(lost, "Migrate archived invoices"),
    ],
  };
}
