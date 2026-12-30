import { reviewNewTree } from "./transfer";
import { mkdir, readFile, rename, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { asSessionId } from "@flame/runtime-client";
import { HTTP_HEADERS, type Session } from "@flame/runtime-client/wire";
import { beforeAll, describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { crashAfterGit, crashAt, gitIn, holdTaskWriter, writerFates } from "./gitCrash";
import { awaitRun } from "./observation";

describe.each(writerFates)("independent Session fork commit whose writer %s", (fate) => {
  const fixture = useRuntimeFixture(`fork-crash-${fate}`, { packages: ["providers"] });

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
      fate,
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
        expect(head.stdout.trim()).toBe(tree.source.head);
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

    // A receipt is readable without Git. Only an unfinished write needs it again.
    await fixture.startRuntimeProcess(fate === "lives" ? { executableSearchPath: "" } : {});

    expect(fixture.discovery.features.includes("git")).toBe(fate === "dies");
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
    expect(copied.info.card.lastRoot?.id).toBe(runs.items[0]!.id);
    expect(copied.info.card.lastRoot?.id).not.toBe(originalRunId);
    expect(copied.info.card.lastRoot?.inherited).toBe(true);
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
  const file = "tracked.txt";
  const approved = "approved for the original fork\n";

  async function reviewFork(name: string) {
    const source = join(fixture.root, name);
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await writeFile(join(source, file), "baseline\n");
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "baseline");
    const parent = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(source),
      title: name,
    });
    await writeFile(join(source, file), approved);
    const { review, checkout, destination } = await reviewNewTree(
      fixture.client,
      parent.card.session,
    );
    const fork = async (commandKey: string) =>
      (
        await fixture.postRPC(
          "history.fork",
          { preview: review.preview },
          { commandKey, [HTTP_HEADERS.scope]: fixture.discovery.scope },
        )
      ).json();
    return {
      source,
      git,
      parent: parent.card.session,
      head: checkout.source.head,
      destination,
      fork,
    };
  }

  const titled = async (title: string) =>
    (await fixture.client.sessions.list()).items
      .map(({ session }) => session)
      .filter((session) => session.title === title);

  it("is refused when its writer cannot start", async () => {
    const { parent, destination, fork } = await reviewFork("Refused");
    const writer = fixture.worktreeWriterExecutable;
    const unavailable = writer + ".unavailable";
    const key = crypto.randomUUID();
    await rename(writer, unavailable);
    let refusal: unknown;
    try {
      refusal = await fork(key);
    } finally {
      await rename(unavailable, writer);
    }
    expect(refusal).toMatchObject({
      result: {
        state: "failed",
        failure: { code: "internal", recorded: true },
        receipt: { method: "history.fork", key },
      },
    });
    await expect(fork(key)).resolves.toEqual(refusal);
    await expect(stat(destination)).rejects.toMatchObject({ code: "ENOENT" });
    expect((await titled("Refused")).map(({ id }) => id)).toEqual([parent.id]);

    await expect(fork(crypto.randomUUID())).resolves.toMatchObject({ result: { state: "done" } });
    await expect(readFile(join(destination, file), "utf8")).resolves.toBe(approved);
  });

  it("is carried out at the next start when Runtime exits before the writer begins", async () => {
    const { source, git, parent, head, destination, fork } = await reviewFork("Resumed");
    const key = crypto.randomUUID();
    const boundary = await holdTaskWriter(fixture);
    try {
      await crashAt(fixture, boundary, "dies", () => fork(key));
      await expect(stat(destination)).rejects.toMatchObject({ code: "ENOENT" });
    } finally {
      await boundary.abandon();
    }
    await writeFile(join(source, file), "later source content\n");
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "advance the source after admission");
    await fixture.startRuntimeProcess();

    const child = (await titled("Resumed")).find(({ id }) => id !== parent.id);
    expect(child).toBeDefined();
    await expect(fixture.workspacePath(child?.workspaceId)).resolves.toBe(destination);
    await expect(fork(key)).resolves.toMatchObject({
      result: {
        receipt: { key },
        value: { session: { id: child?.id, workspaceId: child?.workspaceId } },
      },
    });
    const checkout = gitIn(destination);
    expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(head);
    expect((await checkout("show", ":" + file)).stdout).toBe(approved);
  });
});
