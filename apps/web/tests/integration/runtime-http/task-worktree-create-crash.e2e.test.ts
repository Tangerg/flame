import { mkdtemp, readFile, rename, stat } from "node:fs/promises";
import { join } from "node:path";
import { HTTP_HEADERS, type TaskTree } from "@flame/runtime-client/wire";
import { beforeEach, describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { crashAfterGit, gitIn, taskOpening } from "./gitCrash";
import { defaultTestDeadlineMilliseconds } from "./observation";

describe("task worktree creation after Runtime exit", () => {
  const fixture = useRuntimeFixture("creation-crash", { packages: [] });

  async function createSource() {
    const source = await mkdtemp(join(fixture.root, "source-"));
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("commit", "--quiet", "--allow-empty", "-m", "original base");
    const base = (await git("rev-parse", "HEAD")).stdout.trim();
    const opening = await taskOpening(fixture, source);
    return { git, base, opening };
  }

  let repository: Awaited<ReturnType<typeof createSource>>;
  beforeEach(async () => {
    repository = await createSource();
  }, defaultTestDeadlineMilliseconds);

  it("uses the admitted base when the writer could not launch", async () => {
    const { git, base, opening } = repository;
    const registered = (await git("worktree", "list", "--porcelain")).stdout;
    const capabilities = fixture.discovery;
    const call = () =>
      fixture
        .postRPC("tasks.create", opening, {
          commandKey: "admitted-task-creation",
          [HTTP_HEADERS.scope]: capabilities.scope,
        })
        .then((response) => response.json());

    const writer = fixture.worktreeWriterExecutable;
    const offline = `${writer}.offline`;
    await rename(writer, offline);
    try {
      await expect(call()).resolves.toMatchObject({
        result: {
          state: "unconfirmed",
          failure: { code: "dispatch_unconfirmed", recovery: "lookup" },
          receipt: {
            method: "tasks.create",
            key: "admitted-task-creation",
            scope: capabilities.scope,
          },
        },
      });
      expect((await git("worktree", "list", "--porcelain")).stdout).toBe(registered);
      await fixture.stopRuntimeProcess();
    } finally {
      await rename(offline, writer);
    }

    await git("commit", "--quiet", "--allow-empty", "-m", "new base");
    await fixture.startRuntimeProcess();

    const completed = (await call()) as { result: { value: TaskTree } };
    expect(completed).toMatchObject({
      result: { state: "done", value: { baseCommit: base, state: "ready", available: true } },
    });
    const checkout = gitIn(await fixture.workspacePath(completed.result.value.workspaceId));
    expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(base);
    await expect(call()).resolves.toEqual(completed);
  });

  it("keeps the original Git registration and runs its setup once", async () => {
    const { git, base, opening } = repository;
    const capabilities = fixture.discovery;
    const setupFile = "setup-count";
    const setup = `printf 'once\\n' >> ${setupFile} && printf 'setup finished\\n'`;
    const sandboxed = capabilities.features.includes("isolation");
    if (!sandboxed) {
      await expect(fixture.client.tasks.create({ ...opening, setup })).rejects.toMatchObject({
        data: { code: "launch_forbidden" },
      });
    }
    const params = sandboxed ? { ...opening, setup } : opening;
    const call = async () => {
      const response = await fixture.postRPC("tasks.create", params, {
        commandKey: "original-task-creation",
        [HTTP_HEADERS.scope]: capabilities.scope,
      });
      return response.json() as Promise<{ result: { value: TaskTree } }>;
    };
    const registrations = async () =>
      (await git("worktree", "list", "--porcelain")).stdout
        .split("\n")
        .filter((line) => line.startsWith("worktree "))
        .map((line) => line.slice("worktree ".length));
    const original = await registrations();
    let checkout = "";
    await crashAfterGit(
      fixture,
      "add",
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
    if (capabilities.features.includes("isolation")) {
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
    if (capabilities.features.includes("isolation")) {
      await expect(readFile(join(checkout, setupFile), "utf8")).resolves.toBe("once\n");
    }
  });
});
