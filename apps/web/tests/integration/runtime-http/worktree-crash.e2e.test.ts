import { mkdir, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { JSONRPC_VERSION } from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { crashAfterGit, gitIn, taskOpening, taskKey } from "./gitCrash";

const operations = ["apply", "release"] as const;

describe.each(operations)("Git worktree %s receipt after Runtime exit", (operation) => {
  const fixture = useRuntimeFixture(`git-crash-${operation}`, { packages: [] });

  it("retains the original receipt", async () => {
    const source = join(fixture.root, operation);
    await mkdir(source);
    const git = gitIn(source);
    const file = "tracked.txt";
    const baseline = "original\n";
    const proposed = "handed off\n";
    await git("init", "--quiet", "--template=");
    await writeFile(join(source, file), baseline);
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "baseline");
    const task = await fixture.client.tasks.create(await taskOpening(fixture, source));
    const taskPath = await fixture.workspacePath(task.workspaceId);
    if (operation === "apply") await writeFile(join(taskPath, file), proposed);
    const preview =
      operation === "apply" ? await fixture.client.tasks.previewHandoff(taskKey(task)) : null;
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
