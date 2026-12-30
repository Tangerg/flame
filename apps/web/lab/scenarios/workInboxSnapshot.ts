import type { ListSessionsRequest, Outcome, Run, SessionCard } from "@flame/runtime-client/wire";
import { VISUAL_NOW, VISUAL_WORKSPACE_ID } from "./agentFixtureFacts";
import { run, type RuntimeAgentSessionSnapshot } from "./agentSessionSnapshots";
import { VisualRefusal } from "./visualRefusal";

export type VisualInboxState = "ready" | "interrupted" | "projects";

function session(root: Run, title: string, openRequests = 0, inherited = false): SessionCard {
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
    defaults: { version: "visual-defaults" },
    preferences: { version: "visual-preferences", favorite: false },
    openRequests,
    hasFailedChild: false,
    ...(root.outcome
      ? { lastRoot: { id: root.id, ordinal: root.ordinal, outcome: root.outcome, inherited } }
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

export function visualWorkInbox(
  snapshot: RuntimeAgentSessionSnapshot,
  state: VisualInboxState,
  publish: () => void,
) {
  const rejection: Outcome = {
    kind: "failed",
    problem: {
      code: "provider_rejected",
      recovery: "review",
      message: "model provider: provider_rejected",
    },
  };
  const failed = ended("run-export", 1, rejection);
  const copied = ended("run-export-copy", 1, rejection);
  const copy = session(copied, "Review the copied report", 0, true);
  const createdAt = new Date(VISUAL_NOW - 300_000).toISOString();
  copy.session = { ...copy.session, createdAt, updatedAt: createdAt, lastActivityAt: createdAt };
  const timedOut = ended("run-report", 3, { kind: "timedOut" });
  const lost = ended("run-migration", 25, {
    kind: "lost",
    lossReason: "restart",
    detail: "The runtime restarted during the migration.",
  });
  const root = snapshot.runs.find((value) => !value.parentRunId);
  const archive = session(lost, "Migrate archived invoices");
  const runs = [failed, copied, timedOut, lost, ...snapshot.runs];
  const sessions = [
    ...(root ? [session(root, "Choose checks for the release", snapshot.requests?.length)] : []),
    copy,
    session(failed, "Extract tables from the annual report"),
    session(timedOut, "Update the weekly usage report"),
    archive,
  ];
  if (state === "projects") {
    for (const card of sessions) {
      if (card === archive || card === copy) continue;
      card.session = {
        ...card.session,
        title: "Verify the release checklist",
        projectId: card.activeRootId ? "project-agent" : "project-reports",
      };
    }
  }
  let refresh = state === "interrupted" ? "ready" : "done";
  const unavailable = new Set<string>();
  return {
    sessions,
    page({ cursor }: ListSessionsRequest = {}) {
      if (!cursor) return { items: sessions.slice(0, 3), next: "older" };
      if (unavailable.delete("sessions")) {
        throw new VisualRefusal("internal", "The next page of sessions could not be read.");
      }
      return { items: sessions.slice(3) };
    },
    requests() {
      if (unavailable.delete("requests")) {
        throw new VisualRefusal("internal", "The requests could not be read.");
      }
      if (refresh === "reading") {
        refresh = "done";
        unavailable.add("sessions");
        unavailable.add("requests");
        publish();
      }
      return { items: snapshot.requests ?? [] };
    },
    run(id: string) {
      if (refresh === "ready" && id === lost.id) {
        refresh = "reading";
        archive.session = { ...archive.session, title: "Migrate archived invoices for July" };
        publish();
      }
      return { items: runs.filter((run) => run.id === id) };
    },
  };
}
