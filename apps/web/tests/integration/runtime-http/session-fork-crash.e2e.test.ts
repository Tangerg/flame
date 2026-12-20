import { mkdir, readFile, rename, stat, writeFile } from "node:fs/promises";
import { delimiter, join } from "node:path";
import { asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS, type Session } from "@flame/runtime-client/wire";
import { beforeAll, describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { crashAfterGit, gitIn } from "./gitCrash";
import { collectRunEvents, originalOpeningEvents } from "./observation";

describe("independent Session fork commit", () => {
  const fixture = useRuntimeFixture("fork-crash", { packages: ["providers"] });

  const file = "tracked.txt";
  const approved = "approved for fork\n";
  const prompt = "E2E_FORK preserve this visible turn.";
  let source: string;
  let parent: Session;
  let originalRunId: string;

  beforeAll(async () => {
    source = join(fixture.root, "source");
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await writeFile(join(source, file), "baseline\n");
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "baseline");

    parent = (
      await fixture.client.sessions.create({
        workspaceId: await fixture.resolveWorkspaceId(source),
        title: "Parent",
      })
    ).card.session;
    const originalTurn = await fixture.client.runs.start({
      sessionId: asSessionId(parent.id),
      input: [{ type: "text", text: prompt }],
    });
    expect(
      (await collectRunEvents(originalOpeningEvents(originalTurn))).at(-1)?.event,
    ).toMatchObject({
      type: "segment.finished",
      run: { outcome: { kind: "completed" } },
    });

    originalRunId = originalTurn.result.runId;
    await writeFile(join(source, file), approved);
  });

  it("publishes the admitted history and checkout after Runtime exits during the fork", async () => {
    const git = gitIn(source);
    const preview = await fixture.client.sessions.previewFork({ sessionId: parent.id });
    expect(preview.runs).toBe(1);
    expect(preview.patch).toContain(approved.trim());
    const namespace = fixture.negotiated.scope;
    const method = "history.fork";
    const call = async () => {
      const response = await fixture.postRPC(
        method,
        { sessionId: parent.id, worktree: preview.worktree },
        {
          commandKey: "original-worktree-fork",
          [HTTP_HEADERS.scope]: namespace,
        },
      );
      return response.json() as Promise<{ result: { value: Session } }>;
    };
    const checkout = gitIn(preview.destination.path);
    await crashAfterGit(
      fixture,
      "read-tree",
      call,
      async () => {
        expect((await git("worktree", "list", "--porcelain")).stdout).toContain(
          preview.destination.path,
        );
        expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(preview.head);
        expect((await checkout("show", `:${file}`)).stdout).toBe(approved);
        await expect(readFile(join(preview.destination.path, file), "utf8")).resolves.toBe(
          approved,
        );
        expect(
          (await fixture.client.sessions.list()).items.map(({ session: { id } }) => id),
        ).toEqual([parent.id]);
      },
      async () => {
        await writeFile(join(source, file), "new source state\n");
        await git("add", "--", file);
        await git("commit", "--quiet", "-m", "new source");
      },
    );

    await fixture.startRuntimeProcess({ executableSearchPath: "" });

    expect(fixture.negotiated.features.git?.enabled).toBe(false);
    await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(parent.id)));
    const receipt = await call();
    expect(receipt).toMatchObject({
      result: {
        receipt: { key: "original-worktree-fork" },
        value: { id: expect.any(String), title: "Parent", workspaceId: expect.any(String) },
      },
    });
    const child = asSessionId(receipt.result.value.id);
    await expect(fixture.workspacePath(receipt.result.value.workspaceId)).resolves.toBe(
      preview.destination.path,
    );
    const copied = await fixture.client.sessions.snapshot({ sessionId: child });
    expect(copied.runs).toHaveLength(1);
    expect(copied.runs[0]).not.toMatchObject({ id: originalRunId });
    expect(copied.items).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ type: "userMessage", input: [{ type: "text", text: prompt }] }),
      ]),
    );
    await fixture.client.sessions.update({
      sessionId: child,
      version: receipt.result.value.version,
      title: "Renamed after publication",
    });
    await expect(call()).resolves.toEqual(receipt);
    const registrations = (await git("worktree", "list", "--porcelain")).stdout;
    expect(
      registrations.split("\n").filter((line) => line === `worktree ${preview.destination.path}`),
    ).toHaveLength(1);
    await expect(readFile(join(preview.destination.path, file), "utf8")).resolves.toBe(approved);
  });
});

describe("independent Session fork admission", () => {
  const fixture = useRuntimeFixture("fork-launch", { packages: ["providers"] });

  it("finishes the original fork on restart when the admitted writer could not start", async () => {
    const source = join(fixture.root, "source");
    await mkdir(source);
    const git = gitIn(source);
    const file = "tracked.txt";
    const approved = "approved for the original fork\n";
    await git("init", "--quiet", "--template=");
    await writeFile(join(source, file), "baseline\n");
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "baseline");

    const parent = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(source),
      title: "Parent",
    });
    await writeFile(join(source, file), approved);
    const preview = await fixture.client.sessions.previewFork({
      sessionId: parent.card.session.id,
    });
    const namespace = fixture.negotiated.scope;
    const call = async () =>
      (
        await fixture.postRPC(
          "history.fork",
          { sessionId: parent.card.session.id, worktree: preview.worktree },
          {
            commandKey: "fork-before-native-write",
            [HTTP_HEADERS.scope]: namespace,
          },
        )
      ).json();

    const writer = fixture.worktreeWriterExecutable;
    const unavailable = writer + ".unavailable";
    await rename(writer, unavailable);
    try {
      expect(await call()).toMatchObject({
        error: { data: { problem: { type: "command_processing" } } },
      });
      await expect(stat(preview.destination.path)).rejects.toMatchObject({ code: "ENOENT" });
      await fixture.client.close();
      await fixture.killRuntimeProcess();
    } finally {
      await rename(unavailable, writer);
    }

    await writeFile(join(source, file), "later source content\n");
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "advance the source after admission");
    const replacement = join(fixture.root, "different-git-provider");
    await mkdir(replacement);
    await writeFile(join(replacement, "git"), "#!/bin/sh\nexit 99\n", { mode: 0o700 });
    await fixture.startRuntimeProcess({
      executableSearchPath: replacement + delimiter + (process.env.PATH ?? ""),
    });

    await expect(call()).resolves.toMatchObject({
      error: { data: { problem: { type: "command_processing" } } },
    });
    await expect(stat(preview.destination.path)).rejects.toMatchObject({ code: "ENOENT" });
    expect((await fixture.client.sessions.list()).items.map(({ session: { id } }) => id)).toEqual([
      parent.card.session.id,
    ]);
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess();

    const child = (await fixture.client.sessions.list()).items.find(
      ({ session: { id } }) => id !== parent.card.session.id,
    );
    expect(child?.session).toMatchObject({ title: "Parent", workspaceId: expect.any(String) });
    await expect(fixture.workspacePath(child?.session.workspaceId)).resolves.toBe(
      preview.destination.path,
    );
    await expect(call()).resolves.toMatchObject({
      result: {
        receipt: { key: "fork-before-native-write" },
        value: { id: child?.session.id, workspaceId: child?.session.workspaceId },
      },
    });
    const checkout = gitIn(preview.destination.path);
    expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(preview.head);
    expect((await checkout("show", ":" + file)).stdout).toBe(approved);
  });
});
