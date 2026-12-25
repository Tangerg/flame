import { mkdtemp, readFile, rename, stat } from "node:fs/promises";
import { join } from "node:path";
import { HTTP_HEADERS, type CreateTaskRequest, type TaskTree } from "@flame/runtime-client/wire";
import { beforeEach, describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import {
  crashAfterGit,
  crashAt,
  gitIn,
  holdGitWrite,
  holdTaskWriter,
  taskOpening,
  writerFates,
} from "./gitCrash";
import { defaultTestDeadlineMilliseconds, within } from "./observation";

describe("task worktree creation", () => {
  const fixture = useRuntimeFixture("creation-crash", { packages: [] });

  async function createSource() {
    const source = await mkdtemp(join(fixture.root, "source-"));
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("commit", "--quiet", "--allow-empty", "-m", "original base");
    const base = (await git("rev-parse", "HEAD")).stdout.trim();
    const opening = await taskOpening(fixture, source);
    const registrations = async () =>
      (await git("worktree", "list", "--porcelain")).stdout
        .split("\n")
        .filter((line) => line.startsWith("worktree "))
        .map((line) => line.slice("worktree ".length));
    return { git, base, opening, registrations };
  }

  async function create(params: CreateTaskRequest, commandKey: string) {
    const response = await fixture.postRPC("tasks.create", params, {
      commandKey,
      [HTTP_HEADERS.scope]: fixture.discovery.scope,
    });
    return response.json() as Promise<{ result: { value: TaskTree } }>;
  }

  let repository: Awaited<ReturnType<typeof createSource>>;
  beforeEach(async () => {
    repository = await createSource();
  }, defaultTestDeadlineMilliseconds);

  it("is refused when its writer cannot start", async () => {
    const { base, opening, registrations } = repository;
    const original = await registrations();
    const writer = fixture.worktreeWriterExecutable;
    const offline = `${writer}.offline`;
    const key = crypto.randomUUID();
    await rename(writer, offline);
    let refusal: Awaited<ReturnType<typeof create>>;
    try {
      refusal = await create(opening, key);
    } finally {
      await rename(offline, writer);
    }
    expect(refusal).toMatchObject({
      result: {
        state: "failed",
        failure: { code: "internal", recorded: true },
        receipt: { method: "tasks.create", key },
      },
    });
    await expect(create(opening, key)).resolves.toEqual(refusal);
    expect(await registrations()).toEqual(original);

    await expect(create(opening, crypto.randomUUID())).resolves.toMatchObject({
      result: { state: "done", value: { baseCommit: base, state: "ready", available: true } },
    });
  });

  it("starts from the admitted base when Runtime exits before the writer begins", async () => {
    const { git, base, opening, registrations } = repository;
    const original = await registrations();
    const key = crypto.randomUUID();
    const boundary = await holdTaskWriter(fixture);
    try {
      await crashAt(fixture, boundary, "dies", () => create(opening, key));
      expect(await registrations()).toEqual(original);
    } finally {
      await boundary.abandon();
    }
    await git("commit", "--quiet", "--allow-empty", "-m", "new base");
    await fixture.startRuntimeProcess();

    const completed = await create(opening, key);
    expect(completed).toMatchObject({
      result: { state: "done", value: { baseCommit: base, state: "ready", available: true } },
    });
    const checkout = await fixture.workspacePath(completed.result.value.workspaceId);
    expect((await gitIn(checkout)("rev-parse", "HEAD")).stdout.trim()).toBe(base);
    expect(await registrations()).toEqual([...original, checkout]);
  });

  it("goes on when only its writer was killed", async () => {
    const { opening, registrations } = repository;
    const original = await registrations();
    const boundary = await holdGitWrite(fixture, "add", "after");
    const creation = create(opening, crypto.randomUUID());
    try {
      const writer = await within(boundary.entered, "the held task writer");
      await boundary.restore();
      process.kill(writer, "SIGKILL");
    } finally {
      await boundary.resume();
    }
    const { result } = await creation;
    expect(result).toMatchObject({ state: "done", value: { state: "ready", available: true } });
    const checkout = await fixture.workspacePath(result.value.workspaceId);
    expect(await registrations()).toEqual([...original, checkout]);
  });

  it.each(writerFates)(
    "keeps one Git registration and runs its setup once when Runtime exits while the writer %s",
    async (fate) => {
      const { git, base, opening, registrations } = repository;
      const setupFile = "setup-count";
      const setup = `printf 'once\\n' >> ${setupFile} && printf 'setup finished\\n'`;
      const sandboxed = fixture.discovery.features.includes("isolation");
      if (!sandboxed) {
        await expect(fixture.client.tasks.create({ ...opening, setup })).rejects.toMatchObject({
          data: { code: "launch_forbidden" },
        });
      }
      const key = crypto.randomUUID();
      const call = () => create(sandboxed ? { ...opening, setup } : opening, key);
      const original = await registrations();
      let checkout = "";
      await crashAfterGit(
        fixture,
        "add",
        fate,
        call,
        async () => {
          const added = (await registrations()).filter((path) => !original.includes(path));
          expect(added).toHaveLength(1);
          checkout = added[0]!;
          await expect(stat(join(checkout, ".git"))).resolves.toBeDefined();
          await expect(stat(join(checkout, setupFile))).rejects.toMatchObject({ code: "ENOENT" });
        },
        async () => {
          await git("commit", "--quiet", "--allow-empty", "-m", "advanced source");
        },
      );

      await fixture.startRuntimeProcess();

      const listed = await fixture.client.tasks.list({});
      const workspaceId = await fixture.resolveWorkspaceId(checkout);
      const created = listed.items.filter((task) => task.workspaceId === workspaceId);
      expect(created).toEqual([
        expect.objectContaining({ workspaceId, baseCommit: base, state: "ready", available: true }),
      ]);
      const receipt = await call();
      expect(receipt.result.value).toEqual(created[0]);
      if (sandboxed) {
        expect(receipt.result.value.setup).toEqual({
          command: setup,
          exitCode: 0,
          output: [{ kind: "text", text: "setup finished\n" }],
        });
        await expect(readFile(join(checkout, setupFile), "utf8")).resolves.toBe("once\n");
      } else {
        expect(receipt.result.value.setup).toBeUndefined();
      }

      await fixture.stopRuntimeProcess();
      await fixture.startRuntimeProcess({ executableSearchPath: "" });

      expect(fixture.discovery.features.includes("git")).toBe(false);
      await expect(call()).resolves.toEqual(receipt);
      expect(await registrations()).toEqual([...original, checkout]);
      if (sandboxed) {
        await expect(readFile(join(checkout, setupFile), "utf8")).resolves.toBe("once\n");
      }
      await fixture.stopRuntimeProcess();
      await fixture.startRuntimeProcess();
    },
  );
});
