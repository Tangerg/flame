import type { TranscriptRow } from "@/features/agent/public/conversation";
import {
  changedFiles,
  settledApproval,
  type FileChange,
} from "@/features/agent/public/messagePresentation";

export interface TurnChange extends Omit<FileChange, "patch" | "excerpt"> {
  revised: boolean;
  /** Each patch applies to the previous revision, never to today's workspace. */
  patches: { patch: string; excerpt?: true; revised: boolean }[];
}

/** What each finished run changed, under the message that closes it. */
export function changesByMessage(
  rows: readonly TranscriptRow[],
  workspacePath?: string,
): ReadonlyMap<string, readonly TurnChange[]> {
  const runs = new Map<
    string,
    { messageId: string; seen: Set<string>; files: Map<string, TurnChange> }
  >();

  for (const { message, facts, runOwner } of rows) {
    if (
      runOwner.kind !== "owned" ||
      runOwner.status !== "finished" ||
      message.role !== "assistant" ||
      !message.blocks.some((block) => block.kind === "text" || block.kind === "tool")
    ) {
      continue;
    }

    const run = runs.get(runOwner.runId) ?? {
      messageId: message.id,
      seen: new Set<string>(),
      files: new Map<string, TurnChange>(),
    };
    run.messageId = message.id;
    runs.set(runOwner.runId, run);

    for (const tool of Object.values(facts.toolCalls)) {
      if (run.seen.has(tool.id)) continue;
      run.seen.add(tool.id);
      for (const change of changedFiles(tool, workspacePath)) {
        recordChange(run.files, change, settledApproval(tool) === "edited");
      }
    }
  }

  const changes = new Map<string, readonly TurnChange[]>();
  for (const { messageId, files } of runs.values()) {
    if (files.size) changes.set(messageId, [...files.values()]);
  }
  return changes;
}

function recordChange(
  files: Map<string, TurnChange>,
  { path, from, status, added, removed, patch, excerpt }: FileChange,
  revised: boolean,
): void {
  const name = from ?? path;
  const earlier = files.get(name);
  files.delete(name);
  // A file made and removed in one run leaves nothing to look at.
  if (earlier?.status === "added" && status === "deleted") return;
  const patches = earlier?.patches ?? [];
  if (earlier) {
    from = earlier.from ?? from;
    if (earlier.status === "added") {
      status = "added";
    } else if (earlier.status === "deleted") {
      status = "modified";
    } else if (status === "modified") {
      status = earlier.status;
    }
    added = sum(earlier.added, added);
    removed = sum(earlier.removed, removed);
  }
  // A missing patch in the middle would make the remaining steps misleading.
  if (added === undefined || removed === undefined) {
    patches.length = 0;
  } else if (patch) {
    patches.push({ patch, excerpt, revised });
  }
  files.set(path, {
    path,
    from,
    status,
    added,
    removed,
    patches,
    revised: revised || earlier?.revised === true,
  });
}

const sum = (a: number | undefined, b: number | undefined) =>
  a === undefined || b === undefined ? undefined : a + b;
