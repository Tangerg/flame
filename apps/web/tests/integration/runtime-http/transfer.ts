import type { Session } from "@flame/runtime-client/wire";

import { asSessionId, type Archive, type FlameClient } from "@flame/runtime-client";
import { parseJSON, stringifyJSON } from "@frame/sdk/json";

export const pixel = {
  mime: "image/png",
  data: "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+M8AAAMBAQDJ/pLvAAAAAElFTkSuQmCC",
};

async function exportFile(client: FlameClient, sessionId: string, format: "archive" | "markdown") {
  const { card } = await client.sessions.get(asSessionId(sessionId));
  const value = await client.history.export({
    sessionId,
    historyId: card.session.historyId,
    format,
  });
  if (
    value.sessionId !== sessionId ||
    value.historyId !== card.session.historyId ||
    value.format !== format
  )
    throw new Error("exported a different session, history or format");
  return new TextDecoder("utf-8", { fatal: true }).decode(await client.content.read(value.file));
}
export async function readArchive(client: FlameClient, sessionId: string) {
  return parseJSON(await exportFile(client, sessionId, "archive")) as unknown as Archive;
}
export async function readMarkdown(client: FlameClient, sessionId: string) {
  return exportFile(client, sessionId, "markdown");
}

export async function reviewRestore(
  client: FlameClient,
  workspaceId: string,
  archive: Archive,
  mode: "create" | "replace" = "replace",
) {
  const { value } = await client.content.stage({
    key: crypto.randomUUID(),
    purpose: "restore",
    mediaType: "application/json",
    data: new TextEncoder().encode(stringifyJSON(archive)),
  });
  const sessionId = archive.session.id;
  const existing =
    mode === "replace"
      ? {
          sessionId,
          historyId: (await client.sessions.get(asSessionId(sessionId))).card.session.historyId,
        }
      : undefined;
  return client.history.previewRestore({
    ref: value.ref,
    sha256: value.sha256,
    workspaceId,
    mode,
    existing,
  });
}

export async function restoreArchive(
  client: FlameClient,
  workspaceId: string,
  archive: Archive,
  mode: "create" | "replace" = "replace",
) {
  const preview = await reviewRestore(client, workspaceId, archive, mode);
  if (preview.blockedBy.length)
    throw new Error("restore blocked by " + preview.blockedBy.join(", "));
  return client.history.restore(preview);
}

export async function reviewNewTree(client: FlameClient, parent: Session) {
  const review = await client.history.preview({
    sessionId: parent.id,
    historyId: parent.historyId,
    kind: "fork",
    newTask: true,
    destination: { workspaceId: parent.workspaceId },
    boundary: { position: "latest" },
  });
  const checkout = review.worktree;
  const destination = checkout?.plannedRoot?.hostPath;
  if (!destination || !checkout) throw new Error("missing reviewed tree");
  return { review, checkout, destination };
}
