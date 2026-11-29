import { mkdir, readFile, rename, stat, watch, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { useRuntimeFixture } from "./fixture";
import { gitIn, holdGitWrite, shellWord } from "./gitCrash";
import { within } from "./observation";

describe("task worktree release", () => {
  const fixture = useRuntimeFixture("release-head");

  it("keeps a commit made after preflight and records the refusal under the original key", async () => {
    const source = join(fixture.root, "source");
    const control = join(fixture.root, "release-control");
    await Promise.all([mkdir(source), mkdir(control)]);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("commit", "--quiet", "--allow-empty", "-m", "baseline");
    const task = await fixture.client.workspaces.tasks.create({
      source: { path: source },
      base: "HEAD",
    });
    const { capabilities } = await fixture.client.runtime.discover();
    const call = () =>
      fixture
        .postRPC(
          "workspaces.tasks.release",
          { id: task.id },
          {
            [HTTP_HEADERS.idempotencyKey]: "release-after-checkout-advanced",
            [HTTP_HEADERS.idempotencyNamespace]: capabilities.limits.idempotency.namespace,
          },
        )
        .then((response) => response.json());

    const writer = join(fixture.environmentRoot, "flame-worktree-writer");
    const actualWriter = `${writer}.actual`;
    const marker = "writer-entered";
    const resume = join(control, "continue");
    await rename(writer, actualWriter);
    try {
      await writeFile(
        writer,
        `#!/bin/sh
: > ${shellWord(join(control, marker))} || exit
while [ ! -f ${shellWord(resume)} ]; do sleep 0.02 || exit; done
exec ${shellWord(actualWriter)} "$@"
`,
        { mode: 0o700 },
      );
      const cut = new AbortController();
      const entering = (async () => {
        for await (const event of watch(control, { signal: cut.signal })) {
          if (event.filename === marker) return;
        }
        throw new Error("the admitted release did not enter its writer");
      })();
      const release = call();
      const checkout = gitIn(task.workspace.path);
      const name = "retained.txt";
      const contents = "committed before the writer started\n";
      let head: string;
      try {
        await within(
          Promise.race([
            entering,
            release.then((outcome) => {
              throw new Error(
                `release answered before reaching its writer: ${JSON.stringify(outcome)}`,
              );
            }),
          ]),
          "the release writer after preflight",
        );
        await writeFile(join(task.workspace.path, name), contents);
        await checkout("add", "--", name);
        await checkout("commit", "--quiet", "-m", "preserve the new commit");
        head = (await checkout("rev-parse", "HEAD")).stdout.trim();
        expect(head).not.toBe(task.base);
        expect((await checkout("status", "--porcelain")).stdout).toBe("");
      } finally {
        cut.abort();
        await writeFile(resume, "");
      }

      const receipt = await within(release, "the release response after the external commit");
      expect(receipt).toMatchObject({
        error: { data: { problem: { type: "revision_conflict" }, recordedOutcome: true } },
      });
      await expect(call()).resolves.toEqual(receipt);
      expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(head);
      await expect(readFile(join(task.workspace.path, name), "utf8")).resolves.toBe(contents);
      const listed = await fixture.client.workspaces.tasks.list();
      expect(listed.data).toContainEqual(task);
    } finally {
      await rename(actualWriter, writer);
    }
  });

  it("keeps HEAD and its attached branch locked through native removal", async () => {
    const source = join(fixture.root, "attached-source");
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("commit", "--quiet", "--allow-empty", "-m", "approved base");
    const task = await fixture.client.workspaces.tasks.create({
      source: { path: source },
      base: "HEAD",
    });
    const checkout = gitIn(task.workspace.path);
    const branch = "refs/heads/task-draft";
    await checkout("switch", "-c", "task-draft");
    await git("commit", "--quiet", "--allow-empty", "-m", "later commit in source");
    const later = (await git("rev-parse", "HEAD")).stdout.trim();

    const boundary = await holdGitWrite(fixture, "remove", "before");
    const release = fixture.client.workspaces.tasks.release(task.id);
    try {
      await within(
        Promise.race([
          boundary.entered,
          release.then(() => {
            throw new Error("release answered before native removal");
          }),
        ]),
        "protected native removal",
      );
      await expect(
        checkout("symbolic-ref", "HEAD", "refs/heads/replacement"),
      ).rejects.toMatchObject({ code: 1 });
      await expect(git("update-ref", branch, later, task.base)).rejects.toMatchObject({
        code: 128,
      });
      expect((await checkout("symbolic-ref", "HEAD")).stdout.trim()).toBe(branch);
      expect((await checkout("rev-parse", "HEAD")).stdout.trim()).toBe(task.base);
    } finally {
      await boundary.resume();
    }
    await within(release, "the protected release");
    await expect(stat(task.workspace.path)).rejects.toMatchObject({ code: "ENOENT" });
    // A subsequent Git write must be able to acquire the branch lock.
    await git("update-ref", branch, later, task.base);
  });
});
