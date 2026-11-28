import { mkdir, readFile, rename, stat } from "node:fs/promises";
import { join } from "node:path";
import { HTTP_HEADERS, type TaskWorktree } from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { crashAfterGit, gitIn } from "./gitCrash";

describe("task worktree creation after Runtime exit", () => {
  const fixture = useRuntimeFixture("creation-crash");

  it("uses the admitted base when the writer could not launch", async () => {
    const source = join(fixture.root, "pending-source");
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("commit", "--quiet", "--allow-empty", "-m", "original base");
    const base = (await git("rev-parse", "HEAD")).stdout.trim();
    const registered = (await git("worktree", "list", "--porcelain")).stdout;
    const { capabilities } = await fixture.client.runtime.discover();
    const call = () =>
      fixture
        .postRPC(
          "workspaces.tasks.create",
          { source: { path: source }, base: "HEAD" },
          {
            [HTTP_HEADERS.idempotencyKey]: "admitted-task-creation",
            [HTTP_HEADERS.idempotencyNamespace]: capabilities.limits.idempotency.namespace,
          },
        )
        .then((response) => response.json());

    const writer = join(fixture.environmentRoot, "flame-worktree-writer");
    const offline = `${writer}.offline`;
    await rename(writer, offline);
    try {
      await expect(call()).resolves.toMatchObject({
        error: { data: { problem: { type: "idempotency_in_progress" } } },
      });
      expect((await git("worktree", "list", "--porcelain")).stdout).toBe(registered);
      await fixture.client.close();
      await fixture.stopRuntimeProcess();
    } finally {
      await rename(offline, writer);
    }

    await git("commit", "--quiet", "--allow-empty", "-m", "new base");
    await fixture.startRuntimeProcess();
    fixture.client = fixture.createRuntimeClient();
    const completed = (await call()) as { result: TaskWorktree };
    expect(completed).toMatchObject({ result: { base, available: true } });
    const checkout = gitIn(completed.result.workspace.path);
    expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(base);
    await expect(call()).resolves.toEqual(completed);
  });

  it("keeps the original Git registration and runs its setup once", async () => {
    const source = join(fixture.root, "source");
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("commit", "--quiet", "--allow-empty", "-m", "baseline");
    const base = (await git("rev-parse", "HEAD")).stdout.trim();
    const { capabilities } = await fixture.client.runtime.discover();
    const setupFile = "setup-count";
    const setup = `printf 'once\\n' >> ${setupFile} && printf 'setup finished\\n'`;
    const params = { source: { path: source }, base: "HEAD", setup };
    const call = async () => {
      const response = await fixture.postRPC("workspaces.tasks.create", params, {
        [HTTP_HEADERS.idempotencyKey]: "original-task-creation",
        [HTTP_HEADERS.idempotencyNamespace]: capabilities.limits.idempotency.namespace,
      });
      return response.json() as Promise<{ result: TaskWorktree }>;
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
    fixture.client = fixture.createRuntimeClient();
    const listed = await fixture.client.workspaces.tasks.list();
    const created = listed.data.filter((task) => task.workspace.path === checkout);
    expect(created).toEqual([
      expect.objectContaining({ workspace: { path: checkout }, base, available: true }),
    ]);
    const receipt = await call();
    expect(receipt.result).toEqual(created[0]);
    if (capabilities.features.isolation?.enabled) {
      expect(receipt.result.setup).toEqual({
        command: setup,
        exitCode: 0,
        output: "setup finished\n",
      });
      await expect(readFile(join(checkout, setupFile), "utf8")).resolves.toBe("once\n");
    } else {
      expect(receipt.result.setup).toEqual({
        command: setup,
        output: expect.stringContaining("command isolation is unavailable"),
      });
    }

    await fixture.client.close();
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess({ executableSearchPath: "" });
    fixture.client = fixture.createRuntimeClient();
    expect((await fixture.client.runtime.discover()).capabilities.features.git?.enabled).toBe(
      false,
    );
    await expect(call()).resolves.toEqual(receipt);
    await expect(call()).resolves.toEqual(receipt);
    expect(await registrations()).toEqual([...original, checkout]);
    if (capabilities.features.isolation?.enabled) {
      await expect(readFile(join(checkout, setupFile), "utf8")).resolves.toBe("once\n");
    }
  });
});
