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
  holdGitWrite,
  taskKey,
  taskOpening,
  writerFates,
} from "./gitCrash";
import { defaultTestDeadlineMilliseconds } from "./observation";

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
  return { git, task, path: await fixture.workspacePath(task.workspaceId) };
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
    const boundary = await holdGitWrite(fixture, "remove", "before");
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
