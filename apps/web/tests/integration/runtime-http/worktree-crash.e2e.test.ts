import { mkdir, readFile, rm, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { JSONRPC_VERSION } from "@flame/runtime-client";
import { HTTP_HEADERS, type Handoff, type TaskTree } from "@flame/runtime-client/wire";
import { beforeAll, describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import {
  crashAfterGit,
  crashAt,
  gitIn,
  holdGitStep,
  taskKey,
  taskOpening,
  writerFates,
} from "./gitCrash";
import { defaultTestDeadlineMilliseconds, processStartupMilliseconds, within } from "./observation";

const file = "tracked.txt";

async function openTask(fixture: ReturnType<typeof useRuntimeFixture>, name: string) {
  const source = join(fixture.root, name);
  await mkdir(source);
  const git = gitIn(source);
  await git("init", "--quiet", "--template=");
  await writeFile(join(source, file), "original\n");
  await git("add", "--", file);
  await git("commit", "--quiet", "-m", "baseline");
  const task = await fixture.client.tasks.create(await taskOpening(fixture, source));
  return { git, task, source, path: await fixture.workspacePath(task.workspaceId) };
}

const operations = (["apply", "release"] as const).flatMap((operation) =>
  writerFates.map((fate) => ({ operation, fate })),
);

describe.each(operations)(
  "Git worktree $operation receipt after Runtime exit while its writer $fate",
  ({ operation, fate }) => {
    const fixture = useRuntimeFixture(`git-${operation}-${fate}`, { packages: [] });
    const proposed = "handed off\n";
    let git: ReturnType<typeof gitIn>;
    let task: TaskTree;
    let taskPath: string;
    let preview: Handoff | undefined;

    beforeAll(async () => {
      ({ git, task, path: taskPath } = await openTask(fixture, operation));
      if (operation === "apply") {
        await writeFile(join(taskPath, file), proposed);
        preview = await fixture.client.tasks.previewHandoff(taskKey(task));
      }
    }, defaultTestDeadlineMilliseconds);

    it("retains the original receipt", async () => {
      const method = preview ? "tasks.handoff" : "tasks.release";
      const params = preview ? { preview: preview.preview, digest: preview.digest } : taskKey(task);
      const headers = {
        commandKey: crypto.randomUUID(),
        [HTTP_HEADERS.scope]: fixture.discovery.scope,
      };
      const call = () =>
        fixture.postRPC(method, params, headers).then((response) => response.json());

      await crashAfterGit(fixture, preview ? "apply" : "remove", fate, call, async () => {
        if (preview) {
          expect((await git("show", `:${file}`)).stdout).toBe(proposed);
        } else {
          await expect(stat(taskPath)).rejects.toMatchObject({ code: "ENOENT" });
          expect((await git("worktree", "list", "--porcelain")).stdout).not.toContain(taskPath);
        }
      });
      // A receipt is readable without Git. Only an unfinished write needs it again.
      await fixture.startRuntimeProcess(fate === "lives" ? { executableSearchPath: "" } : {});

      expect(fixture.discovery.features.includes("git")).toBe(fate === "dies");
      const recovered = await call();
      expect(recovered).toEqual({
        jsonrpc: JSONRPC_VERSION,
        id: method,
        result: {
          state: "done",
          receipt: expect.objectContaining({ method, key: headers.commandKey }),
          value: expect.objectContaining({
            id: task.id,
            version: expect.not.stringMatching(new RegExp(`^${task.version}$`)),
            state: preview ? "ready" : "released",
            available: !!preview,
          }),
        },
      });
      await expect(call()).resolves.toEqual(recovered);
      if (preview) expect((await git("show", `:${file}`)).stdout).toBe(proposed);
    });
  },
);

describe("worktree handoff after the writer exits", () => {
  const fixture = useRuntimeFixture("index-change", { packages: [] });

  it(
    "rejects a handoff when new work is staged during recovery",
    async () => {
      const { git, task, path, source } = await openTask(fixture, "source");
      const proposed = "approved for handoff\n";
      await writeFile(join(path, file), proposed);
      const { preview, digest } = await fixture.client.tasks.previewHandoff(taskKey(task));
      const commandKey = crypto.randomUUID();
      const call = () =>
        fixture
          .postRPC(
            "tasks.handoff",
            { preview, digest },
            {
              commandKey,
              [HTTP_HEADERS.scope]: fixture.discovery.scope,
            },
          )
          .then((response) => response.json());
      const apply = await holdGitStep(fixture, "apply", "before");
      try {
        await crashAt(fixture, apply, "dies", call);
      } finally {
        await apply.abandon();
      }
      // Only the index holds the approved patch. Staging the new work later
      // makes the files match the index, but the approved tree never held both.
      const blob = (await git("hash-object", "-w", join(path, file))).stdout.trim();
      await git("update-index", "--cacheinfo", "100644", blob, file);

      const edited = "new work before recovery\n";
      await writeFile(join(source, file), edited);
      const comparison = await holdGitStep(fixture, "compare-index", "after");
      const restarting = fixture.startRuntimeProcess();
      try {
        await within(comparison.entered, "the index comparison");
        await git("add", "--", file);
      } finally {
        await comparison.resume();
        await restarting;
      }
      const receipt = await call();
      expect((await git("show", `:${file}`)).stdout).toBe(edited);
      await expect(readFile(join(source, file), "utf8")).resolves.toBe(edited);
      expect(receipt).toMatchObject({
        result: { state: "failed", failure: { code: "workspace_changed", recorded: true } },
      });
      await expect(call()).resolves.toEqual(receipt);
    },
    processStartupMilliseconds,
  );
});

describe("Git worktree removal that stopped halfway", () => {
  const fixture = useRuntimeFixture("git-half-removed", { packages: [] });

  async function stopHalfway(name: string) {
    const { git, task, path } = await openTask(fixture, name);
    const commandKey = crypto.randomUUID();
    const call = () =>
      fixture
        .postRPC("tasks.release", taskKey(task), {
          commandKey,
          [HTTP_HEADERS.scope]: fixture.discovery.scope,
        })
        .then((response) => response.json());
    const boundary = await holdGitStep(fixture, "remove", "before");
    try {
      await crashAt(fixture, boundary, "dies", call, async () => {
        await rm(join(path, file));
        await rm(join(path, ".git"));
      });
    } finally {
      await boundary.abandon();
    }
    return { git, task, path, call };
  }

  it("is completed at the next start", async () => {
    const { git, path, call } = await stopHalfway("completed");
    await fixture.startRuntimeProcess();

    await expect(call()).resolves.toMatchObject({
      result: { state: "done", value: { state: "released", available: false } },
    });
    await expect(stat(path)).rejects.toMatchObject({ code: "ENOENT" });
    expect((await git("worktree", "list", "--porcelain")).stdout).not.toContain(path);
  });

  it("is undone when the checkout holds new work", async () => {
    const { task, path, call } = await stopHalfway("undone");
    await writeFile(join(path, "new-work.txt"), "written meanwhile\n");
    await fixture.startRuntimeProcess();

    await expect(call()).resolves.toMatchObject({
      result: { state: "failed", failure: { code: "task_in_use", recorded: true } },
    });
    await expect(readFile(join(path, "new-work.txt"), "utf8")).resolves.toBe("written meanwhile\n");
    await expect(readFile(join(path, file), "utf8")).resolves.toBe("original\n");
    const { items } = await fixture.client.tasks.list({ taskId: task.id });
    expect(items).toEqual([task]);
  });
});
