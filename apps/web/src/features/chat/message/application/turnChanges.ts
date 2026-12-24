import { type TranscriptRow } from "@/features/agent/public/conversation";
import { changedFiles, type FileChange } from "@/features/agent/public/messagePresentation";

/** What each finished run changed, under the message that closes it. */
export function changesByMessage(
  rows: readonly TranscriptRow[],
  workspacePath?: string,
): ReadonlyMap<string, readonly FileChange[]> {
  const runs = new Map<
    string,
    { messageId: string; seen: Set<string>; files: Map<string, FileChange> }
  >();

  for (const { message, facts, runOwner } of rows) {
    if (
      runOwner.kind !== "owned" ||
      runOwner.status !== "finished" ||
      message.role !== "assistant" ||
      !message.blocks.some((block) => block.kind === "text" || block.kind === "tool")
    )
      continue;

    const run = runs.get(runOwner.runId) ?? {
      messageId: message.id,
      seen: new Set<string>(),
      files: new Map<string, FileChange>(),
    };
    run.messageId = message.id;
    runs.set(runOwner.runId, run);

    for (const tool of Object.values(facts.toolCalls)) {
      if (run.seen.has(tool.id)) continue;
      run.seen.add(tool.id);
      for (const change of changedFiles(tool, workspacePath)) recordChange(run.files, change);
    }
  }

  const changes = new Map<string, readonly FileChange[]>();
  for (const { messageId, files } of runs.values())
    if (files.size) changes.set(messageId, [...files.values()]);
  return changes;
}

function recordChange(
  files: Map<string, FileChange>,
  { path, from, status, added, removed }: FileChange,
): void {
  const name = from ?? path;
  const earlier = files.get(name);
  files.delete(name);
  if (!earlier) files.set(path, { path, from, status, added, removed });
  // A file made and removed in one run leaves nothing to look at.
  else if (earlier.status !== "added" || status !== "deleted")
    files.set(path, {
      path,
      from: earlier.from ?? from,
      status:
        earlier.status === "added"
          ? "added"
          : earlier.status === "deleted"
            ? "modified"
            : status === "modified"
              ? earlier.status
              : status,
      added: sum(earlier.added, added),
      removed: sum(earlier.removed, removed),
    });
}

const sum = (a: number | undefined, b: number | undefined) =>
  a === undefined || b === undefined ? undefined : a + b;
