import { mkdtemp, readdir } from "node:fs/promises";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import { describe, expect, it, onTestFinished } from "vitest";
import { asSessionId, RpcError } from "@flame/runtime-client";
import { useRuntimeFixture } from "./fixture";
import { within } from "./observation";

const deletionJournal = "session-deletions";

describe("Go CLI ↔ HTTP Runtime: session deletion settlement", () => {
  const fixture = useRuntimeFixture("cli-deletion", { packages: ["providers"] });

  async function deleteSession(home: string, sessionId: string) {
    const command = fixture.startCLI(["sessions", "delete", sessionId, "--yes"], home);
    try {
      return await within(command.done, "CLI session deletion");
    } finally {
      if (command.child.exitCode === null) command.child.kill("SIGKILL");
      await command.done;
    }
  }

  async function openAuthoring() {
    const home = await mkdtemp(join(fixture.suiteRoot, "deletion-authoring-"));
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    expect(await deleteSession(home, session.card.session.id)).toMatchObject({ code: 0 });
    const records = await readdir(join(home, "cli"), { recursive: true, withFileTypes: true });
    const databases = records.filter((entry) => entry.isFile() && entry.name === "authoring.db");
    expect(databases).toHaveLength(1);
    const file = databases[0]!;
    const database = new DatabaseSync(join(file.parentPath, file.name));
    onTestFinished(() => database.close());
    return { database, home };
  }

  it("reports an expired deletion when the session still exists", async () => {
    const { database, home } = await openAuthoring();
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    const limits = fixture.discovery;
    const earlier = {
      commandId: "cli_0123456789abcdef0123456789abcdef",
      sessionId: session.card.session.id,
      historyId: session.card.session.historyId,
      version: session.card.session.version,
      replay: {
        type: "protected",
        namespace: limits.scope,
        until: "2000-01-01T00:00:00Z",
      },
    };
    database
      .prepare("UPDATE authoring_records SET body = ? WHERE key = ?")
      .run(Buffer.from(JSON.stringify([earlier])), deletionJournal);

    const refusal = await deleteSession(home, session.card.session.id);
    await expect(
      fixture.client.sessions.get(asSessionId(session.card.session.id)),
    ).resolves.toMatchObject({
      card: {
        session: {
          id: session.card.session.id,
        },
      },
    });
    expect(refusal.code).toBe(1);
    expect(refusal.stdout).toBe("");
    expect(refusal.stderr).toContain("the session still exists");
    await expect(fixture.client.commands.get({ key: earlier.commandId })).resolves.toMatchObject({
      state: "retired",
      retirement: { key: earlier.commandId, prior: "absent" },
    });
    const late = await fixture.postRPC(
      "sessions.delete",
      {
        sessionId: session.card.session.id,
        historyId: earlier.historyId,
        version: earlier.version,
        expectedLatestRootId: null,
      },
      { commandKey: earlier.commandId },
    );
    expect(late.status).toBe(200);
    await expect(late.json()).resolves.toMatchObject({
      error: { data: { code: "command_retired" } },
    });

    const retry = await deleteSession(home, session.card.session.id);
    expect(retry).toMatchObject({ code: 0, stdout: `${session.card.session.id}\n` });
  }, 30_000);

  it("prints a confirmed deletion when the authoring journal cannot be cleared", async () => {
    const { database, home } = await openAuthoring();
    const session = await fixture.client.sessions.create({ workspaceId: fixture.workspaceId });
    database.exec(`CREATE TRIGGER refuse_deletion_cleanup
      BEFORE UPDATE ON authoring_records
      WHEN new.key = '${deletionJournal}' AND CAST(new.body AS TEXT) = '[]'
      BEGIN SELECT RAISE(ABORT, 'local deletion cleanup refused'); END`);

    const deletion = await deleteSession(home, session.card.session.id);
    await expect(
      fixture.client.sessions.get(asSessionId(session.card.session.id)),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "not_found",
    );
    expect(deletion).toMatchObject({ code: 0, stdout: `${session.card.session.id}\n` });
    expect(deletion.stderr).toContain("local deletion cleanup refused");

    database.exec("DROP TRIGGER refuse_deletion_cleanup");
    const retry = await deleteSession(home, session.card.session.id);
    expect(retry).toMatchObject({ code: 0, stdout: `${session.card.session.id}\n` });
    expect(retry.stderr).not.toContain("local deletion cleanup refused");
  }, 30_000);
});
