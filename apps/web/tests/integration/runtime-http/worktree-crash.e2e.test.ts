import { mkdir, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { JSONRPC_VERSION } from "@flame/runtime-client";
import { HTTP_HEADERS, type Handoff, type TaskTree } from "@flame/runtime-client/wire";
import { beforeAll, describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { crashAfterGit, gitIn, taskOpening, taskKey } from "./gitCrash";
import { defaultTestDeadlineMilliseconds } from "./observation";

const operations = ["apply", "release"] as const;

describe.each(operations)("Git worktree %s receipt after Runtime exit", (operation) => {
  const fixture = useRuntimeFixture(`git-crash-${operation}`, { packages: [] });
  const source = join(fixture.root, operation);
  const git = gitIn(source);
  const file = "tracked.txt";
  const proposed = "handed off\n";
  let task: TaskTree;
  let taskPath: string;
  let preview: Handoff | undefined;

  beforeAll(async () => {
    await mkdir(source);
    await git("init", "--quiet", "--template=");
    await writeFile(join(source, file), "original\n");
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "baseline");
    task = await fixture.client.tasks.create(await taskOpening(fixture, source));
    taskPath = await fixture.workspacePath(task.workspaceId);
    if (operation === "apply") {
      await writeFile(join(taskPath, file), proposed);
      preview = await fixture.client.tasks.previewHandoff(taskKey(task));
    }
  }, defaultTestDeadlineMilliseconds);

  it("retains the original receipt", async () => {
    const method = preview ? "tasks.handoff" : "tasks.release";
    const params = preview ? { preview: preview.preview, digest: preview.digest } : taskKey(task);
    const namespace = fixture.discovery.scope;
    const headers = {
      commandKey: crypto.randomUUID(),
      [HTTP_HEADERS.scope]: namespace,
    };
    const call = () => fixture.postRPC(method, params, headers).then((response) => response.json());

    await crashAfterGit(fixture, preview ? "apply" : "remove", call, async () => {
      if (preview) {
        expect((await git("show", `:${file}`)).stdout).toBe(proposed);
      } else {
        await expect(stat(taskPath)).rejects.toMatchObject({ code: "ENOENT" });
        expect((await git("worktree", "list", "--porcelain")).stdout).not.toContain(taskPath);
      }
    });
    await fixture.startRuntimeProcess({ executableSearchPath: "" });

    expect(fixture.discovery.features.includes("git")).toBe(false);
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
  });
});
