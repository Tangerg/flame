import { reviewNewTree } from "./transfer";
import { mkdir, readFile, rename, stat, writeFile } from "node:fs/promises";
import { delimiter, join } from "node:path";
import { asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS, type Session } from "@flame/runtime-client/wire";
import { beforeAll, describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { crashAfterGit, gitIn } from "./gitCrash";
import { awaitRun } from "./observation";

describe("independent Session fork commit", () => {
  const fixture = useRuntimeFixture("fork-crash", { packages: ["providers"] });

  const file = "tracked.txt";
  const approved = "approved for fork\n";
  const prompt = "E2E_FORK preserve this visible turn.";
  const source = join(fixture.root, "source");
  const git = gitIn(source);
  let parent: Session;
  let originalRunId: string;
  let prepared: Awaited<ReturnType<typeof reviewNewTree>>;

  beforeAll(async () => {
    await mkdir(source);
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
      target: await fixture.startTarget(asSessionId(parent.id)),
      input: [{ kind: "text", text: prompt }],
    });
    await expect(awaitRun(fixture.client, originalTurn)).resolves.toMatchObject({
      outcome: { kind: "completed" },
    });

    originalRunId = originalTurn.runId;
    await writeFile(join(source, file), approved);
    prepared = await reviewNewTree(fixture.client, parent);
  });

  it("publishes the admitted history and checkout after Runtime exits during the fork", async () => {
    const { review, checkout: tree, destination } = prepared;
    expect(review.retained).toBe(1);
    expect(new TextDecoder().decode(await fixture.client.content.read(tree.patch))).toContain(
      approved.trim(),
    );
    const namespace = fixture.discovery.scope;
    const method = "history.fork";
    const call = async () => {
      const response = await fixture.postRPC(
        method,
        { preview: review.preview },
        {
          commandKey: "original-worktree-fork",
          [HTTP_HEADERS.scope]: namespace,
        },
      );
      return response.json() as Promise<{ result: { value: { session: Session } } }>;
    };
    const checkout = gitIn(destination);
    await crashAfterGit(
      fixture,
      "read-tree",
      call,
      async () => {
        const key = "original-worktree-fork";
        const evidence = await fixture.client.commands.get({ key });
        expect(evidence).toMatchObject({
          state: "accepted",
          outcome: "pending",
          receipt: { key, method, scope: namespace },
        });
        const duplicate = await fixture.postRPC(
          method,
          { preview: review.preview, _command: { key, waitMs: 0 } },
          { [HTTP_HEADERS.scope]: namespace },
        );
        expect(await duplicate.json()).toMatchObject({
          result: { state: "pending", receipt: evidence.receipt },
        });
        const [registrations, head, staged, contents, sessions] = await Promise.all([
          git("worktree", "list", "--porcelain"),
          checkout("rev-parse", "HEAD"),
          checkout("show", `:${file}`),
          readFile(join(destination, file), "utf8"),
          fixture.client.sessions.list(),
        ]);
        expect(registrations.stdout).toContain(destination);
        expect(head.stdout.trim()).toBe(tree.target.head);
        expect(staged.stdout).toBe(approved);
        expect(contents).toBe(approved);
        expect(sessions.items.map(({ session: { id } }) => id)).toEqual([parent.id]);
      },
      async () => {
        await writeFile(join(source, file), "new source state\n");
        await git("add", "--", file);
        await git("commit", "--quiet", "-m", "new source");
      },
    );

    await fixture.startRuntimeProcess({ executableSearchPath: "" });

    expect(fixture.discovery.features.includes("git")).toBe(false);
    await fixture.client.sessions.delete(await fixture.deletionTarget(asSessionId(parent.id)));
    const receipt = await call();
    expect(receipt).toMatchObject({
      result: {
        receipt: { key: "original-worktree-fork" },
        value: {
          session: { id: expect.any(String), title: "Parent", workspaceId: expect.any(String) },
        },
      },
    });
    const child = asSessionId(receipt.result.value.session.id);
    const [path, copied, runs] = await Promise.all([
      fixture.workspacePath(receipt.result.value.session.workspaceId),
      fixture.client.sessions.snapshot({ sessionId: child }),
      fixture.client.runs.list({ sessionId: child }),
    ]);
    expect(path).toBe(destination);
    expect(runs.items).toHaveLength(1);
    expect(copied.info.current.latest).not.toMatchObject({ id: originalRunId });
    expect(copied.items.items).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          kind: "user",
          body: expect.objectContaining({
            type: "message",
            blocks: [{ kind: "text", text: prompt }],
          }),
        }),
      ]),
    );
    await fixture.client.sessions.update({
      sessionId: child,
      version: receipt.result.value.session.version,
      title: "Renamed after publication",
    });
    await expect(call()).resolves.toEqual(receipt);
    const registrations = (await git("worktree", "list", "--porcelain")).stdout;
    expect(
      registrations.split("\n").filter((line) => line === `worktree ${destination}`),
    ).toHaveLength(1);
    await expect(readFile(join(destination, file), "utf8")).resolves.toBe(approved);
  });
});

describe("independent Session fork admission", () => {
  const fixture = useRuntimeFixture("fork-launch", { packages: [] });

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
    const {
      review,
      checkout: tree,
      destination,
    } = await reviewNewTree(fixture.client, parent.card.session);
    const namespace = fixture.discovery.scope;
    const key = "fork-before-native-write";
    const call = async () =>
      (
        await fixture.postRPC(
          "history.fork",
          { preview: review.preview },
          {
            commandKey: key,
            [HTTP_HEADERS.scope]: namespace,
          },
        )
      ).json();

    const unresolved = {
      state: "unconfirmed",
      receipt: { key, method: "history.fork", scope: namespace },
      failure: { code: "dispatch_unconfirmed", recovery: "lookup" },
    };
    const writer = fixture.worktreeWriterExecutable;
    const unavailable = writer + ".unavailable";
    await rename(writer, unavailable);
    try {
      const first = await call();
      const proof = await fixture.client.commands.get({ key });
      expect(proof).toMatchObject({
        state: "accepted",
        outcome: "unconfirmed",
        decision: unresolved,
      });
      expect(first).toHaveProperty("result", proof.decision);
      await expect(stat(destination)).rejects.toMatchObject({ code: "ENOENT" });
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

    await expect(call()).resolves.toMatchObject({ result: unresolved });
    await expect(stat(destination)).rejects.toMatchObject({ code: "ENOENT" });
    expect((await fixture.client.sessions.list()).items.map(({ session: { id } }) => id)).toEqual([
      parent.card.session.id,
    ]);
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess();

    const child = (await fixture.client.sessions.list()).items.find(
      ({ session: { id } }) => id !== parent.card.session.id,
    );
    expect(child?.session).toMatchObject({ title: "Parent", workspaceId: expect.any(String) });
    await expect(fixture.workspacePath(child?.session.workspaceId)).resolves.toBe(destination);
    await expect(call()).resolves.toMatchObject({
      result: {
        receipt: { key },
        value: { session: { id: child?.session.id, workspaceId: child?.session.workspaceId } },
      },
    });
    const checkout = gitIn(destination);
    expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(tree.target.head);
    expect((await checkout("show", ":" + file)).stdout).toBe(approved);
  });
});
