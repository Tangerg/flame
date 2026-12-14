import {
  JSONRPC_VERSION,
  OperationFailure,
  RpcConnectionError,
  RpcError,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  type FlameClient,
} from "@flame/runtime-client";
import { HTTP_HEADERS, RPC_HTTP, type TaskWorktree } from "@flame/runtime-client/wire";
import { validateMethodResult } from "@flame/runtime-client/validation";
import type { WireMethodName } from "@flame/runtime-client/methods";
import { WORKSPACE_READ_FILE_KEY } from "@/features/workspace/public/queries";
import { fileReferenceHref, readFileReference } from "@/features/workspace/public/fileReference";
import { queryClient } from "@/lib/queryClient";
import { TaskWorktreeCommands } from "../../../../../plugins/task-worktrees/component/commands";
import { presentDiff, worktreeReviewProgress } from "../../../../../plugins/diff/component/diffRead";
import {
  readLineRange,
  reviewReference,
  reviewSource,
  staleReviewNotes,
} from "../../../../../plugins/diff/component/reviewFeedback";
import { parseVisualDiff } from "../../../../../plugins/diff/component/visualDiff";
import {
  addInstalledMemory,
  captureMemoryBinding,
  deleteInstalledMemory,
  readInstalledMemory,
  reviewInstalledMemory,
  updateInstalledMemory,
} from "./memoryOperations";
import { createHash } from "node:crypto";
import { link, mkdir, readFile, realpath, rename, stat, symlink, unlink, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";
import { setInterval as interval } from "node:timers/promises";
import { describe, expect, it } from "vitest";
import {
  collectRunEvents,
  nextRuntimeEvent,
  observeRuntimeEvent,
  originalOpeningEvents,
  watchRuntimeEvents,
  within,
} from "./observation";
import { useRuntimeFixture } from "./fixture";
import { gitIn } from "./gitCrash";
import { MemoryMutationStorage } from "./mutationStorage";

function worktreePanel(runtime: FlameClient) {
  const lifetime = new AbortController();
  const { signal } = lifetime;
  const commands = new TaskWorktreeCommands({ runtime, signal, track: (start) => start(signal) });
  return { commands, retire: () => lifetime.abort() };
}

describe("Go Runtime ↔ HTTP: Git command receipts", () => {
  const fixture = useRuntimeFixture("git-receipts", { packages: ["providers"] });

  it("reads committed Git receipts while Git is unavailable", async () => {
    const source = join(fixture.root, "source");
    const file = "tracked.txt";
    const baseline = "original checkout\n";
    const material = "approved handoff\n";
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await writeFile(join(source, file), baseline);
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "source baseline");

    const { capabilities } = await fixture.client.runtime.discover();
    const namespace = capabilities.limits.idempotency.namespace;
    const send = async (method: WireMethodName, params: unknown, key: string) => {
      const response = await fixture.postRPC(method, params, {
        [HTTP_HEADERS.idempotencyKey]: key,
        [HTTP_HEADERS.idempotencyNamespace]: namespace,
      });
      expect(response.status).toBe(RPC_HTTP.callStatus);
      return (await response.json()) as { result?: unknown; error?: unknown };
    };
    const create = [
      "workspaces.tasks.create",
      { source: { path: source }, base: "HEAD" },
      "create",
    ] as const;
    const created = await send(...create);
    expect(created).toHaveProperty("result.workspace.path");
    const task = created.result as TaskWorktree;
    const taskFile = join(task.workspace.path, file);
    await writeFile(taskFile, material);
    const { digest } = await fixture.client.workspaces.tasks.preview(task.id);
    const apply = ["workspaces.tasks.handoff.apply", { id: task.id, digest }, "apply"] as const;
    const applied = await send(...apply);
    expect(applied).toMatchObject({ result: { digest } });
    expect((await git("show", `:${file}`)).stdout).toBe(material);
    await writeFile(taskFile, baseline);
    const release = ["workspaces.tasks.release", { id: task.id }, "release"] as const;
    const draft = join(task.workspace.path, "draft.txt");
    const draftContents = "untracked work\n";
    await git("config", "status.showUntrackedFiles", "no");
    await writeFile(draft, draftContents);
    const releaseWithDraft = [release[0], release[1], "release-with-draft"] as const;
    const refused = await send(...releaseWithDraft);
    expect(refused).toMatchObject({
      error: { data: { problem: { type: "revision_conflict" }, recordedOutcome: true } },
    });
    await expect(readFile(draft, "utf8")).resolves.toBe(draftContents);
    await unlink(draft);
    await expect(send(...releaseWithDraft)).resolves.toEqual(refused);

    const released = await send(...release);
    expect(released).toEqual({ jsonrpc: JSONRPC_VERSION, id: release[0], result: {} });
    await expect(stat(task.workspace.path)).rejects.toMatchObject({ code: "ENOENT" });

    await git("commit", "--quiet", "-m", "approved handoff");
    const { id } = await fixture.client.sessions.create({
      workspace: { path: source },
      title: "Git command receipts",
    });
    const sessionId = asSessionId(id);
    const run = await fixture.client.runs.start({
      sessionId,
      input: [{ type: "text", text: "Capture the handed-off checkout." }],
    });
    await collectRunEvents(originalOpeningEvents(run));
    await writeFile(join(source, file), "edit after the checkpoint\n");
    const rollback = [
      "sessions.rollback",
      {
        sessionId,
        restoreType: "files",
        toRunId: run.result.runId,
        expectedLastRootRunId: run.result.runId,
        expectedWorkspacePath: await realpath(source),
      },
      "rollback",
    ] as const;
    const rolledBack = await send(...rollback);
    expect(rolledBack).toMatchObject({ result: { session: { id }, droppedRuns: [] } });
    await expect(readFile(join(source, file), "utf8")).resolves.toBe(material);

    const preview = await fixture.client.sessions.previewFork({ sessionId });
    const fork = ["sessions.fork", { sessionId, worktree: preview.worktree }, "fork"] as const;
    const unkeyed = await fixture.postRPC(fork[0], fork[1]);
    await expect(unkeyed.json()).resolves.toMatchObject({
      error: { data: { problem: { type: "invalid_params" } } },
    });
    await expect(stat(preview.destination.path)).rejects.toMatchObject({ code: "ENOENT" });
    const forked = await send(...fork);
    expect(forked).toMatchObject({ result: { workspace: { ref: preview.destination } } });
    expect((await git("worktree", "list", "--porcelain")).stdout).toContain(
      preview.destination.path,
    );

    const restart = async (executableSearchPath?: string) => {
      await fixture.stopRuntimeProcess();
      await fixture.startRuntimeProcess({ executableSearchPath });

      return fixture.negotiated;
    };
    const restricted = await restart("");
    expect(restricted.features.git?.enabled).toBe(false);
    expect(restricted.limits.idempotency.namespace).toBe(namespace);

    const denied = {
      error: { data: { problem: { type: "capability_not_negotiated" } } },
    };
    const newKey = "create-after-restart";
    await expect(send(create[0], create[1], newKey)).resolves.toMatchObject(denied);
    await expect(
      Promise.all([
        send(...create),
        send(...apply),
        send(...release),
        send(...rollback),
        send(...fork),
      ]),
    ).resolves.toEqual([created, applied, released, rolledBack, forked]);

    const rebound = await send(apply[0], { id: "different-task", digest }, apply[2]);
    expect(rebound).toMatchObject({
      error: { data: { problem: { type: "idempotency_conflict" } } },
    });
    await restart();
    await expect(send(create[0], create[1], newKey)).resolves.toHaveProperty(
      "result.workspace.path",
    );
  }, 30_000);
});

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: workspace", () => {
  const fixture = useRuntimeFixture("workspace", { packages: ["filewatch", "hooks", "memory", "providers"] });

  it("recovers the original create receipt after reopening the installed worktree panel", async () => {
    const source = join(fixture.root, "task-worktree-command");
    await mkdir(source);
    const git = gitIn(source);
    const file = "tracked.txt";
    const baseline = "original source\n";
    const change = "worktree handoff\n";
    await git("init", "--quiet", "--template=");
    await writeFile(join(source, file), baseline);
    await git("add", file);
    await git("commit", "--quiet", "-m", "source baseline");
    await git("switch", "--quiet", "--detach");

    const originalKeys: string[] = [];
    const storage = new MemoryMutationStorage();
    let deliverReceipts = false;
    const openClient = () =>
      createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          fetch: async (url, init) => {
            const headers = new Headers(init?.headers);
            const response = await fetch(url, init);
            if (headers.get(HTTP_HEADERS.method) === "workspaces.tasks.create") {
              const key = headers.get(HTTP_HEADERS.idempotencyKey);
              if (!key) throw new Error("the worktree command omitted its key");
              originalKeys.push(key);
              if (!deliverReceipts && response.ok) {
                await response.arrayBuffer();
                throw new Error("the worktree commit receipt was lost");
              }
            }
            return response;
          },
        }),
        { capabilities: () => fixture.negotiated, mutationStorage: storage },
      );
    const catalog = () => fixture.client.workspaces.tasks.list({});
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["taskWorktrees.changed"],
    });
    const disconnected = openClient();
    const first = worktreePanel(disconnected);
    const connected = openClient();
    const restored = worktreePanel(connected);
    let recoveredPath: string | undefined;
    try {
      const request = { source: { path: source }, base: "HEAD" };
      await expect(first.commands.create(request)).resolves.toBe(false);
      expect(first.commands.snapshot()).toMatchObject({
        phase: "unconfirmed",
        operation: "create",
      });
      await nextRuntimeEvent(events, "taskWorktrees.changed");
      const original = (await catalog()).tasks;
      expect(original).toHaveLength(1);
      const [worktree] = original;
      if (!worktree) throw new Error("the Runtime did not commit the original worktree");
      recoveredPath = join(worktree.workspace.path, file);
      expect(storage.size).toBe(1);
      first.retire();
      await disconnected.close();

      const { commands } = restored;
      commands.restorePending();
      expect(commands.snapshot()).toMatchObject({ phase: "unconfirmed", operation: "create" });
      const sent = originalKeys.length;
      await expect(commands.create(request)).resolves.toBe(false);
      expect(originalKeys).toHaveLength(sent);
      deliverReceipts = true;
      await expect(commands.recover()).resolves.toBe(true);
      expect(commands.snapshot()).toEqual({ phase: "committed", operation: "create" });
      expect(originalKeys).toHaveLength(sent + 1);
      expect(new Set(originalKeys).size).toBe(1);
      expect((await catalog()).tasks.map(({ id }) => id)).toEqual([worktree.id]);
      expect(storage.size).toBe(0);

      await writeFile(recoveredPath, change);
      const handoff = await connected.workspaces.tasks.preview(worktree.id);
      expect(handoff.branch).toBeUndefined();
      expect(handoff.head).toBe(worktree.base);
      await expect(commands.apply({ id: worktree.id, digest: handoff.digest })).resolves.toBe(true);
      expect(commands.snapshot()).toEqual({ phase: "committed", operation: "apply" });
      expect((await git("show", `:${file}`)).stdout).toBe(change);
      await writeFile(recoveredPath, baseline);
      await expect(commands.release(worktree.id)).resolves.toBe(true);
      expect(commands.snapshot()).toEqual({ phase: "committed", operation: "release" });
      await nextRuntimeEvent(events, "taskWorktrees.changed");
      expect((await catalog()).tasks).toEqual([]);
    } finally {
      first.retire();
      restored.retire();
      await Promise.all([disconnected.close(), connected.close()]);
      for (const worktree of (await catalog()).tasks) {
        if (recoveredPath && worktree.workspace.path === dirname(recoveredPath))
          await writeFile(recoveredPath, baseline);
        await fixture.client.workspaces.tasks.release(worktree.id);
      }
    }
  }, 30_000);

  it.each(["apply", "release"] as const)(
    "recovers the original %s receipt after reopening the installed worktree panel",
    async (operation) => {
      const source = join(fixture.root, `task-recovery-${operation}`);
      await mkdir(source);
      const git = gitIn(source);
      const file = "tracked.txt";
      const baseline = "original source\n";
      const change = "approved handoff\n";
      await git("init", "--quiet", "--template=");
      await writeFile(join(source, file), baseline);
      await git("add", "--", file);
      await git("commit", "--quiet", "-m", "source baseline");
      const { tasks } = fixture.client.workspaces;
      const task = await tasks.create({ source: { path: source }, base: "HEAD" });
      const taskFile = join(task.workspace.path, file);
      const method =
        operation === "apply" ? "workspaces.tasks.handoff.apply" : "workspaces.tasks.release";
      const storage = new MemoryMutationStorage();
      const receipts: { key: string; result: unknown }[] = [];
      const openClient = (loseReceipt: boolean) =>
        createFlameClient(
          createHttpTransport({
            baseUrl: fixture.baseUrl,
            fetch: async (url, init) => {
              const response = await fetch(url, init);
              const headers = new Headers(init?.headers);
              if (headers.get(HTTP_HEADERS.method) !== method) return response;
              const key = headers.get(HTTP_HEADERS.idempotencyKey);
              if (!key) throw new Error("the worktree command omitted its key");
              const envelope = (await response.clone().json()) as { result?: unknown };
              if (Object.hasOwn(envelope, "result"))
                receipts.push({ key, result: envelope.result });
              if (loseReceipt) {
                await response.arrayBuffer();
                throw new Error("connection lost after Git committed");
              }
              return response;
            },
          }),
          { capabilities: () => fixture.negotiated, mutationStorage: storage },
        );
      const disconnected = openClient(true);
      const { commands, retire } = worktreePanel(disconnected);
      try {
        if (operation === "apply") {
          await writeFile(taskFile, change);
          const preview = await tasks.preview(task.id);
          await expect(commands.apply({ id: task.id, digest: preview.digest })).resolves.toBe(
            false,
          );
          expect((await git("show", `:${file}`)).stdout).toBe(change);
        } else {
          await expect(commands.release(task.id)).resolves.toBe(false);
          await expect(stat(task.workspace.path)).rejects.toMatchObject({ code: "ENOENT" });
        }
        expect(commands.snapshot()).toMatchObject({ phase: "unconfirmed", operation });
        const original = receipts[0];
        if (!original) throw new Error("the original Git receipt was not captured");
        const originalAttempts = receipts.length;
        expect(storage.size).toBe(1);
        retire();
        await disconnected.close();

        const connected = openClient(false);
        const { commands: restored, retire: retireRestored } = worktreePanel(connected);
        try {
          restored.restorePending();
          expect(restored.snapshot()).toMatchObject({ phase: "unconfirmed", operation });
          await expect(restored.recover()).resolves.toBe(true);
          expect(restored.snapshot()).toEqual({ phase: "committed", operation });
          expect(receipts).toHaveLength(originalAttempts + 1);
          expect(receipts.at(-1)).toEqual(original);
          expect(storage.size).toBe(0);
        } finally {
          retireRestored();
          await connected.close();
        }
      } finally {
        retire();
        await disconnected.close();
        if ((await tasks.list({})).tasks.some(({ id }) => id === task.id)) {
          await writeFile(taskFile, baseline);
          await tasks.release(task.id);
        }
      }
    },
    30_000,
  );

  it("scopes the task worktree catalog before inspecting checkouts", async () => {
    const source = join(fixture.root, "catalog-source");
    const nested = join(source, "nested");
    const otherSource = join(fixture.root, "catalog-other-source");
    const plainFolder = join(fixture.root, "catalog-without-git");
    await mkdir(nested, { recursive: true });
    await mkdir(otherSource);
    await mkdir(plainFolder);
    for (const path of [source, otherSource]) {
      const git = gitIn(path);
      await git("init", "--quiet", "--template=", "--initial-branch=main");
      await git("commit", "--quiet", "--allow-empty", "-m", "initial");
    }

    const tasks = fixture.client.workspaces.tasks;
    const selected = await tasks.create({ source: { path: source }, base: "HEAD" });
    const other = await tasks.create({ source: { path: otherSource }, base: "HEAD" });
    const marker = join(other.workspace.path, ".git");
    const originalMarker = await readFile(marker);
    try {
      const sources = [other.source, selected.source];
      await expect(tasks.list({})).resolves.toMatchObject({
        sources,
        tasks: expect.arrayContaining([selected, other]),
      });
      await expect(tasks.list({ workspace: { path: nested }, source: selected.source })).rejects.toMatchObject({
        data: { type: "invalid_params" },
      });

      await writeFile(marker, "invalid Git metadata\n");
      await expect(tasks.list({})).rejects.toThrow();
      const expected = { source: selected.source, sources, tasks: [selected] };
      await expect(tasks.list({ workspace: { path: nested } })).resolves.toEqual(expected);
      await expect(tasks.list({ workspace: selected.workspace })).resolves.toEqual(expected);
      await expect(tasks.list({ source: selected.source })).resolves.toEqual(expected);
      await expect(tasks.list({ workspace: { path: plainFolder } })).resolves.toEqual({
        sources,
        tasks: [],
      });
    } finally {
      await writeFile(marker, originalMarker);
      await tasks.release(other.id);
      await tasks.release(selected.id);
    }
  }, 30_000);

  it("reads current diagnostic tool output through the query binding", async () => {
    const workspace = { path: join(fixture.root, "diagnostic-query") };
    await mkdir(workspace.path);
    const filename = "diagnostic-notes.txt";
    const path = join(workspace.path, filename);
    const read = () =>
      fixture.client.queryJSON("tools.invoke", {
        workspace,
        name: "read",
        arguments: { path: filename },
      });
    await writeFile(path, "original diagnostic text\n");
    await expect(read()).resolves.toContain("original diagnostic text");
    await writeFile(path, "current diagnostic text\n");
    await expect(read()).resolves.toContain("current diagnostic text");
  });

  it("reconciles an agent file write through files.changed", async () => {
    const workspaceRoot = join(fixture.root, "workspace-agent-write");
    await mkdir(workspaceRoot);
    await writeFile(join(workspaceRoot, "agent-write.txt"), "before\n");
    const session = await fixture.client.sessions.create({
      workspace: { path: workspaceRoot },
      title: "HTTP agent file write",
    });
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
    });

    const started = await fixture.client.runs.start({
      sessionId: asSessionId(session.id),
      input: [{ type: "text", text: "E2E_FILE_WRITE update the fixture." }],
    });
    const events = await collectRunEvents(originalOpeningEvents(started));
    expect(events.at(-1)?.event).toMatchObject({
      type: "segment.finished",
      run: { status: "finished", outcome: { type: "completed" } },
    });

    const changed = await nextRuntimeEvent(runtimeEvents, "files.changed");
    expect(changed).toMatchObject({
      type: "files.changed",
      paths: ["agent-write.txt"],
      workspace: session.workspace.ref,
    });
    const file = await fixture.client
      .workspace(session.workspace.ref)
      .files.read({ path: "agent-write.txt" });
    if (file.content !== "after\n") {
      const toolEvents = events.filter(
        (event) => event.event.type === "item.completed" && event.event.item.type === "toolCall",
      );
      throw new Error(`agent write did not persist: ${JSON.stringify(toolEvents)}`);
    }
  }, 30_000);

  it("publishes a watched change while its directory keeps changing", async () => {
    const root = join(fixture.root, "workspace-active-files");
    const path = "watched.txt";
    const watchId = "active-files";
    await mkdir(root);
    await writeFile(join(root, path), "before\n");
    let pulse = join(root, "pulse-a");
    let next = join(root, "pulse-b");
    await mkdir(pulse);
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: root }, paths: [path] }],
    });

    const lifetime = new AbortController();
    const churn = (async () => {
      try {
        for await (const _ of interval(10, undefined, { signal: lifetime.signal })) {
          await rename(pulse, next);
          [pulse, next] = [next, pulse];
        }
      } catch (error) {
        if (!lifetime.signal.aborted || !(error instanceof Error) || error.name !== "AbortError") {
          throw error;
        }
      }
    })();
    try {
      await writeFile(join(root, path), "after\n");
      const changed = observeRuntimeEvent(events, "watched change during sustained writes", (event) =>
        event.type === "files.changed" && event.watchId === watchId ? event : undefined,
      );
      await expect(Promise.race([changed, churn])).resolves.toMatchObject({ paths: [path] });
    } finally {
      lifetime.abort();
      await churn;
    }
  }, 30_000);

  it("publishes both watched names of an edited hard-linked file", async () => {
    const root = join(fixture.root, "workspace-file-aliases");
    for (const directory of ["first", "second", "other"]) {
      await mkdir(join(root, directory), { recursive: true });
    }
    const paths = ["first/file.txt", "second/file.txt"] as const;
    const other = "other/file.txt";
    await writeFile(join(root, paths[0]), "before\n");
    await link(join(root, paths[0]), join(root, paths[1]));
    await writeFile(join(root, other), "unrelated\n");
    const watchId = "hard-linked-files";
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: root }, paths: [...paths, other] }],
    });

    const pending = new Set<string>(paths);
    const changed = observeRuntimeEvent(events, "both hard-linked paths changed", (event) => {
      if (event.type !== "files.changed" || event.watchId !== watchId) return;
      for (const path of event.paths) {
        expect(paths).toContain(path);
        pending.delete(path);
      }
      if (pending.size === 0) return event;
    });
    await writeFile(join(root, paths[0]), "after\n");
    await changed;
  }, 30_000);

  it("ends a file subscription when its workspace directory is replaced", async () => {
    const root = join(fixture.root, "workspace-replaced-directory");
    const replacement = join(fixture.root, "replacement-directory");
    const original = join(fixture.root, "original-directory");
    const path = "watched.txt";
    const watchId = "replaced-directory";
    await mkdir(root);
    await mkdir(replacement);
    await writeFile(join(root, path), "original\n");
    await writeFile(join(replacement, path), "replacement\n");
    const subscribe = () => watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: root }, paths: [path] }],
    });

    const { events } = await subscribe();
    await rename(root, original);
    await rename(replacement, root);
    await expect(within(events.next(), "replaced observation boundary"))
      .rejects.toBeInstanceOf(RpcConnectionError);

    const { events: reopened } = await subscribe();
    await writeFile(join(root, path), "current\n");
    await expect(observeRuntimeEvent(reopened, "change after reopening", (event) =>
      event.type === "files.changed" && event.watchId === watchId ? event : undefined,
    )).resolves.toMatchObject({ paths: [path] });
  }, 30_000);

  it("observes a file through a retargeted intermediate symlink", async () => {
    const root = join(fixture.root, "workspace-link-chain");
    const selectors = join(root, "selectors");
    for (const directory of [join(root, "before", "nested"), join(root, "after", "nested"), join(root, "pending"), selectors]) {
      await mkdir(directory, { recursive: true });
    }
    await writeFile(join(root, "before", "nested", "data.txt"), "before\n");
    await writeFile(join(root, "after", "nested", "data.txt"), "after\n");
    await symlink("selectors/current", join(root, "view"), "dir");
    await symlink("../before", join(selectors, "current"), "dir");
    await symlink("../after", join(selectors, "next"), "dir");

    const path = "view/nested/data.txt";
    const watchId = "link-chain";
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: root }, paths: [path] }],
    });
    const change = () => observeRuntimeEvent(events, "change through a linked directory", (event) =>
      event.type === "files.changed" && event.watchId === watchId ? event : undefined,
    );

    const retargeted = change();
    await rename(join(selectors, "next"), join(selectors, "current"));
    await expect(retargeted).resolves.toMatchObject({ paths: [path] });
    await expect(fixture.client.workspace({ path: root }).files.read({ path }))
      .resolves.toMatchObject({ content: "after\n" });

    const edited = change();
    await writeFile(join(root, "after", "nested", "data.txt"), "updated\n");
    await expect(edited).resolves.toMatchObject({ paths: [path] });

    await symlink("../pending", join(selectors, "next"), "dir");
    const missing = change();
    await rename(join(selectors, "next"), join(selectors, "current"));
    await expect(missing).resolves.toMatchObject({ paths: [path] });

    const appeared = change();
    await mkdir(join(root, "pending", "nested"));
    await writeFile(join(root, "pending", "nested", "data.txt"), "arrived\n");
    await expect(appeared).resolves.toMatchObject({ paths: [path] });
    await expect(fixture.client.workspace({ path: root }).files.read({ path }))
      .resolves.toMatchObject({ content: "arrived\n" });
  }, 30_000);

  it("identifies the file version behind a quoted line window", async () => {
    const root = join(fixture.root, "file-source-version");
    await mkdir(root);
    const file = join(root, "notes.txt");
    const alias = "reading link.txt";
    const original = "opening\r\nquoted line\r\noriginal last line\r\n";
    const updated = "opening\r\nquoted line\r\nupdated last line\r\n";
    await writeFile(file, original);
    await symlink("notes.txt", join(root, alias));

    const reader = fixture.client.workspace({ path: root }).files;
    const originalWindow = await reader.read({ path: alias, startLine: 2, endLine: 2 });
    expect(originalWindow).toMatchObject({
      version: { path: await realpath(file), sha256: createHash("sha256").update(original).digest("hex") },
      content: "quoted line",
      startLine: 2,
      endLine: 2,
    });
    const { version, ...withoutVersion } = originalWindow;
    await expect(reader.read({ path: "notes.txt" })).resolves.toMatchObject({ version });
    const reference = { kind: "file", ...version, startLine: 2, endLine: 2 } as const;
    const address = new URL(fileReferenceHref(reference));
    expect(readFileReference(address)).toMatchObject(reference);
    address.searchParams.delete("sha256");
    expect(readFileReference(address)).toBeUndefined();
    for (const [field, response] of [
      ["version", withoutVersion],
      ["version.path", { ...withoutVersion, version: { sha256: version.sha256 } }],
      ["version.path", { ...withoutVersion, version: { ...version, path: "notes.txt" } }],
      ["version.sha256", { ...withoutVersion, version: { path: version.path } }],
      ["version.sha256", { ...withoutVersion, version: { ...version, sha256: "bad digest" } }],
    ] as const) {
      expect(validateMethodResult("workspace.files.read", response).map((v) => v.path))
        .toContain(`workspace.files.read.result.${field}`);
    }

    await writeFile(file, updated);
    await expect(reader.read({ path: alias, startLine: 2, endLine: 2 })).resolves.toMatchObject({
      content: originalWindow.content,
      version: { path: version.path, sha256: createHash("sha256").update(updated).digest("hex") },
    });
    await writeFile(file, "");
    await expect(reader.read({ path: alias })).resolves.toMatchObject({
      content: "",
      version: { path: version.path, sha256: createHash("sha256").update("").digest("hex") },
    });
  });

  it("keeps file-change signals scoped and reconciles them through cold reads", async () => {
    const repositoryRoot = join(fixture.root, "workspace-file-events");
    const workspaceRoot = join(repositoryRoot, "packages", "desktop");
    await mkdir(workspaceRoot, { recursive: true });
    const git = gitIn(repositoryRoot);
    await git("init", "--quiet", "--template=");
    await writeFile(join(workspaceRoot, "tracked.txt"), "before\n");
    await git("add", "packages/desktop/tracked.txt");
    await git("commit", "--quiet", "-m", "baseline");

    const watchId = "workspace-file-events";
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: workspaceRoot } }],
    });

    await writeFile(join(workspaceRoot, "tracked.txt"), "after\n");
    await git("add", "packages/desktop/tracked.txt");

    const changed = await nextRuntimeEvent(events, "resync");
    expect(changed.type === "resync" && changed.topics).toContain("files.changed");
    expect(changed.type === "resync" && changed.watchIds).toContain(watchId);

    const workspace = fixture.client.workspace({ path: workspaceRoot });
    await expect(workspace.files.read({ path: "tracked.txt" })).resolves.toMatchObject({
      content: "after\n",
    });
    await expect(workspace.changes.list()).resolves.toMatchObject({
      data: [{ path: "tracked.txt", status: "modified" }],
    });
    await expect(workspace.diff.get()).resolves.toMatchObject({
      type: "rows",
      rows: {
        files: [{ path: "tracked.txt", status: "modified" }],
        truncated: false,
      },
    });

    await writeFile(join(workspaceRoot, "new-中文.txt"), "新🙂");
    const raw = await workspace.diff.get({ format: "raw" });
    expect(raw.type).toBe("raw");
    if (raw.type !== "raw") throw new Error("expected the raw diff projection");
    expect(raw.patch).toContain("+新🙂\n\\ No newline at end of file\n");

    const visual = await workspace.diff.get({ format: "visual" });
    expect(visual.type).toBe("visual");
    if (visual.type !== "visual") throw new Error("expected the visual diff projection");
    expect(visual.baseline).toEqual(raw.baseline);
    expect(visual.visual).toEqual({
      patch: raw.patch,
      manifest: [
        { path: "new-中文.txt", status: "untracked", added: 1, removed: 0 },
        { path: "tracked.txt", status: "modified", added: 1, removed: 1 },
      ],
      truncated: false,
      budget: { files: 5_000, rows: 5_000, bytes: 64 * 1024 * 1024 },
    });
    expect([...parseVisualDiff(visual).rendered.keys()]).toEqual(["new-中文.txt", "tracked.txt"]);

    await expect(workspace.diff.get({ format: "visual", limit: 1 })).resolves.toEqual({
      type: "visual",
      baseline: raw.baseline,
      visual: {
        patch: "",
        manifest: [],
        truncated: true,
        budget: { files: 5_000, rows: 1, bytes: 64 * 1024 * 1024 },
      },
    });
  }, 30_000);

  it("binds copied patches, viewed files and review notes to the actual Git comparison", async () => {
    const path = join(fixture.root, "workspace-diff-review");
    await mkdir(path);
    const git = gitIn(path);
    const notes = join(path, "Notes.txt");
    const unchanged = Array.from({ length: 22 }, (_, i) => `same ${i}`).join("\n");
    const edited = `After\n${unchanged}\nchanged`;
    await git("init", "--quiet", "--template=");
    await writeFile(notes, "1\n2\n3\n4\n5\n6\nBefore\n" + unchanged + "\nlast\n");
    await writeFile(join(path, "Archive.txt"), "rename only\n");
    await git("add", ".");
    await git("commit", "--quiet", "-m", "base");
    await git("mv", "Archive.txt", "Renamed.txt");
    await writeFile(notes, edited);
    await writeFile(join(path, "Image.bin"), Buffer.from([0, 1]));
    await writeFile(join(path, "Legacy.txt"), Buffer.from([0xff, 10]));
    await git("add", ".");

    const workspace = fixture.client.workspace({ path });
    const query = { mode: "worktree" } as const;
    const read = async (limit?: number) => ({
      ...parseVisualDiff(await workspace.diff.get({ ...query, format: "visual", limit })),
      query,
      at: new Date().toISOString(),
    });
    const accepted = await read();
    const { baseline, visual } = accepted.diff;
    const reader = (path: string) =>
      presentDiff({ loading: false, accepted }, { view: "file", path, returnTo: "files" }, query);
    const patch = async (...files: string[]) =>
      (await git("diff", "--no-color", "-M", "HEAD", "--", ...files)).stdout;
    const text = await patch("Notes.txt");
    const moved = await patch("Archive.txt", "Renamed.txt");
    expect(accepted.clipboardPatch).toBe(text + moved);
    expect(accepted.clipboardPartial).toBe(true);
    expect(reader("Notes.txt").filePatch).toBe(text);
    expect(reader("Renamed.txt")).toMatchObject({ filePatch: moved, readableRendering: undefined });
    expect(reader("Image.bin").filePatch).toBeUndefined();
    expect(reader("Legacy.txt").filePatch).toBeUndefined();

    const viewed = new Map([
      ["Notes.txt", { baseline, patch: text }],
      ["Renamed.txt", { baseline, patch: moved }],
    ]);
    const current = { loading: false, accepted };
    expect(worktreeReviewProgress(current, viewed)).toEqual({ remaining: 0, total: 2 });
    expect(worktreeReviewProgress({ loading: true, accepted }, viewed)).toBeUndefined();
    expect(worktreeReviewProgress({ ...current, error: { cause: new Error("read failed") } }, viewed))
      .toBeUndefined();
    expect(worktreeReviewProgress({ loading: false, accepted: await read(1) }, viewed)).toBeUndefined();

    const source = reviewSource(accepted, visual.manifest.find((file) => file.path === "Notes.txt"))!;
    expect(readLineRange(source, "after", "7")).toBeUndefined();
    expect(readLineRange(source, "before", "7–15")).toBeUndefined();
    expect(readLineRange(source, "before", "7–9")).toEqual({ side: "before", start: 7, end: 9 });
    expect(readLineRange(source, "before", "30")).toEqual({ side: "before", start: 30, end: 30 });
    expect(readLineRange(source, "before", "7–30")).toBeUndefined();
    const lines = readLineRange(source, "before", "7");
    const note = { id: "first", source, lines, text: "Keep the old wording." };
    const stale = () =>
      staleReviewNotes([note], (query) => workspace.diff.get({ ...query, format: "visual" }));
    const original = await stale();
    expect(original).toEqual(new Set());
    const reference = JSON.parse(reviewReference({ path }, [note], original));
    expect(reference).toMatchObject({
      workspace: path,
      reviewFeedback: [{
        file: "Notes.txt", comparison: "worktree", baseline,
        afterBlob: (await git("rev-parse", "--short", ":Notes.txt")).stdout.trim(),
        lines: { side: "before", start: 7, end: 7 },
        excerpt: [{ line: 7, text: "Before\n" }], comment: note.text,
      }],
    });
    await writeFile(notes, "Different\n");
    expect(await stale()).toEqual(new Set([note.id]));
    expect(worktreeReviewProgress({ loading: false, accepted: await read() }, viewed))
      .toEqual({ remaining: 1, total: 2 });
    await writeFile(notes, edited);
    await git("commit", "--quiet", "--allow-empty", "--only", "-m", "advance HEAD");
    expect((await read()).clipboardPatch).toBe(accepted.clipboardPatch);
    expect(await stale()).toEqual(new Set([note.id]));
  });

  it("invalidates a Git comparison when its references change without file writes", async () => {
    const root = join(fixture.root, "workspace-git-refs");
    const branch = "review/nested";
    const currentBase = "refs/remotes/origin/team/main";
    const otherBase = "refs/remotes/origin/next/main";
    const baseAlias = "refs/remotes/origin/selection/default";
    const headAlias = "refs/heads/selection/checked-out";
    const otherHead = "refs/heads/alternate/base";
    await mkdir(root);
    const git = gitIn(root);
    await git("init", "--quiet", "--template=", `--initial-branch=${branch}`);
    await writeFile(join(root, "tracked.txt"), "base\n");
    await git("add", "--", "tracked.txt");
    await git("commit", "--quiet", "-m", "base");
    const base = (await git("rev-parse", "HEAD")).stdout.trim();
    await writeFile(join(root, "tracked.txt"), "head\n");
    await git("add", "--", "tracked.txt");
    await git("commit", "--quiet", "-m", "head");
    const head = (await git("rev-parse", "HEAD")).stdout.trim();
    await git("update-ref", currentBase, base);
    await git("update-ref", otherBase, base);
    await git("update-ref", otherHead, base);
    await git("symbolic-ref", baseAlias, currentBase);
    await git("symbolic-ref", "refs/remotes/origin/HEAD", baseAlias);
    await git("symbolic-ref", headAlias, `refs/heads/${branch}`);
    await git("symbolic-ref", "HEAD", headAlias);

    const watchId = "git-refs";
    const workspace = fixture.client.workspace({ path: root });
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: root } }],
    });
    const baseDiff = () => workspace.diff.get({ mode: "base" });
    const resync = (detail: string) => observeRuntimeEvent(events, detail, (event) =>
      event.type === "resync" && event.watchIds?.includes(watchId) ? event : undefined,
    );
    await expect(baseDiff()).resolves.toMatchObject({ baseline: { commit: base } });

    await git("update-ref", currentBase, head);
    await resync("advance of the selected Git base");
    await expect(baseDiff()).resolves.toMatchObject({ baseline: { commit: head } });
    await git("symbolic-ref", baseAlias, otherBase);
    await resync("retarget of the intermediate Git base reference");
    await expect(baseDiff()).resolves.toMatchObject({ baseline: { commit: base } });
    await git("update-ref", otherBase, head);
    await resync("advance of the newly selected Git base");
    await expect(baseDiff()).resolves.toMatchObject({ baseline: { commit: head } });

    await git("update-ref", currentBase, base);
    await git("symbolic-ref", "refs/remotes/origin/HEAD", currentBase);
    await resync("retarget of the default Git reference");
    await expect(baseDiff()).resolves.toMatchObject({ baseline: { commit: base } });

    await git("symbolic-ref", headAlias, otherHead);
    await resync("retarget of the intermediate Git HEAD reference");
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: base } });
    await git("update-ref", otherHead, head);
    await resync("advance of the newly selected Git HEAD");
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: head } });
  }, 30_000);

  it("tracks Git availability when the repository changes after subscribing", async () => {
    const root = join(fixture.root, "workspace-git-availability");
    const selected = join(root, "packages", "desktop");
    await mkdir(selected, { recursive: true });
    const git = gitIn(root);
    const workspace = fixture.client.workspace({ path: selected });
    await expect(workspace.diff.get()).rejects.toBeInstanceOf(RpcError);

    const watchId = "git-availability";
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: selected } }],
    });
    const resync = () => observeRuntimeEvent(events, "Git availability change", (event) =>
      event.type === "resync" && event.watchIds?.includes(watchId) ? event : undefined,
    );

    await git("init", "--quiet", "--template=", "--initial-branch=main");
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { type: "emptyTree" } });
    await resync();
    await writeFile(join(selected, "tracked.txt"), "tracked\n");
    await git("add", "--", "packages/desktop/tracked.txt");
    await git("commit", "--quiet", "-m", "first commit");
    const head = (await git("rev-parse", "HEAD")).stdout.trim();
    await resync();
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: head } });

    const metadata = join(root, ".git");
    const retained = join(fixture.root, "workspace-git-availability-metadata");
    await rename(metadata, retained);
    await resync();
    await expect(workspace.diff.get()).rejects.toBeInstanceOf(RpcError);
    await rename(retained, metadata);
    await resync();
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: head } });

    await gitIn(selected)("init", "--quiet", "--template=", "--initial-branch=main");
    await resync();
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { type: "emptyTree" } });
    await rename(join(selected, ".git"), join(fixture.root, "workspace-nested-git-metadata"));
    await resync();
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: head } });
  }, 30_000);

  it("tracks the Git locator for a linked worktree from a nested workspace", async () => {
    const root = join(fixture.root, "workspace-linked-source");
    const linked = join(fixture.root, "workspace-linked-worktree");
    const selected = join(linked, "packages", "desktop");
    await mkdir(join(root, "packages", "desktop"), { recursive: true });
    const git = gitIn(root);
    await git("init", "--quiet", "--template=", "--initial-branch=main");
    await writeFile(join(root, "packages", "desktop", "tracked.txt"), "tracked\n");
    await git("add", "--", "packages/desktop/tracked.txt");
    await git("commit", "--quiet", "-m", "linked baseline");
    const initial = (await git("rev-parse", "HEAD")).stdout.trim();
    await git("worktree", "add", "--quiet", "--detach", linked);
    const gitFile = join(linked, ".git");
    const locator = join(fixture.root, "workspace-linked-locator");
    await rename(gitFile, locator);
    await symlink(locator, gitFile, "file");

    const watchId = "git-linked-worktree";
    const workspace = fixture.client.workspace({ path: selected });
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [{ watchId, workspace: { path: selected } }],
    });
    const resync = () => observeRuntimeEvent(events, "Git locator change", (event) =>
      event.type === "resync" && event.watchIds?.includes(watchId) ? event : undefined,
    );
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: initial } });

    const linkedGit = gitIn(linked);
    await linkedGit("commit", "--quiet", "--allow-empty", "-m", "advance the linked worktree");
    const head = (await linkedGit("rev-parse", "HEAD")).stdout.trim();
    await resync();
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: head } });

    const retained = join(fixture.root, "workspace-linked-gitfile");
    expect((await stat(gitFile)).isFile()).toBe(true);
    await rename(gitFile, retained);
    await expect(workspace.diff.get()).rejects.toBeInstanceOf(RpcError);
    await resync();

    await rename(retained, gitFile);
    await resync();
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: head } });

    await writeFile(locator, `gitdir: ${join(root, ".git")}\n`);
    await resync();
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: initial } });
  }, 30_000);

  it("reads and watches a primary checkout with a separate Git directory", async () => {
    const root = join(fixture.root, "workspace-separate-checkout");
    const nested = join(root, "nested");
    const metadata = join(fixture.root, "workspace-separate-metadata");
    await mkdir(nested, { recursive: true });
    const git = gitIn(root);
    await git("init", "--quiet", "--template=", "--initial-branch=main", "--separate-git-dir", metadata);
    await git("commit", "--quiet", "--allow-empty", "-m", "initial commit");
    const initial = (await git("rev-parse", "HEAD")).stdout.trim();
    const workspace = fixture.client.workspace({ path: root });
    await expect(workspace.checkout.get()).resolves.toMatchObject({
      checkout: { root: await realpath(root), head: initial, branch: "main", linked: false },
    });

    const watchId = "git-separate-metadata";
    const nestedWatchId = "git-separate-nested";
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed"],
      watches: [
        { watchId, workspace: { path: root } },
        { watchId: nestedWatchId, workspace: { path: nested } },
      ],
    });
    await git("commit", "--quiet", "--allow-empty", "-m", "advance the separate Git directory");
    const head = (await git("rev-parse", "HEAD")).stdout.trim();
    const pending = new Set([watchId, nestedWatchId]);
    await observeRuntimeEvent(events, "advance for both views of the separate Git directory", (event) => {
      if (event.type !== "resync") return;
      for (const id of event.watchIds ?? []) pending.delete(id);
      return pending.size === 0 ? event : undefined;
    });
    await expect(workspace.diff.get()).resolves.toMatchObject({ baseline: { commit: head } });
  }, 30_000);

  it("reports an unresolved Git comparison base and reads again once it exists", async () => {
    const workspaceRoot = join(fixture.root, "workspace-diff-no-base");
    const file = "tracked.txt";
    await mkdir(workspaceRoot);
    const git = gitIn(workspaceRoot);
    await git("init", "--quiet", "--template=", "--initial-branch=review");
    await writeFile(join(workspaceRoot, file), "before\n");
    await git("add", "--", file);
    await git("commit", "--quiet", "-m", "baseline");
    const commit = (await git("rev-parse", "HEAD")).stdout.trim();
    await writeFile(join(workspaceRoot, file), "after\n");

    const workspace = fixture.client.workspace({ path: workspaceRoot });
    await expect(workspace.diff.get({ format: "visual", mode: "base" })).rejects.toSatisfy(
      (error: unknown) =>
        error instanceof RpcError &&
        error.data.type === "invalid_params" &&
        error.data.detail === "git could not find a base commit for this comparison",
    );

    const visual = {
      patch: expect.stringContaining("-before\n+after\n"),
      manifest: [{ path: file, status: "modified", added: 1, removed: 1 }],
      truncated: false,
    };
    await expect(workspace.diff.get({ format: "visual", mode: "worktree" })).resolves.toMatchObject(
      {
        type: "visual",
        baseline: { type: "head", commit },
        visual,
      },
    );

    await git("branch", "main", commit);
    await expect(workspace.diff.get({ format: "visual", mode: "base" })).resolves.toMatchObject({
      type: "visual",
      baseline: { type: "mergeBase", commit },
      visual,
    });
  }, 30_000);

  it("round-trips project and user agent memory through durable cold reads", async () => {
    const workspaceRoot = join(fixture.root, "workspace-agent-memory");
    await mkdir(workspaceRoot);
    const workspace = fixture.client.workspace({ path: workspaceRoot });
    const binding = await captureMemoryBinding(fixture.client);
    const { events: runtimeEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["plugins.dataChanged", "sessions.changed"],
    });
    const project = await addInstalledMemory(fixture.client, binding, {
      scope: "project",
      cwd: workspaceRoot,
      content: "project memory marker",
    });
    await expect(nextRuntimeEvent(runtimeEvents, "plugins.dataChanged")).resolves.toMatchObject({
      type: "plugins.dataChanged",
    });
    expect(project).toMatchObject({
      scope: "project",
      content: "project memory marker",
      origin: "user",
      status: "active",
      pinned: false,
    });
    const duplicate = await addInstalledMemory(fixture.client, binding, {
      scope: "project",
      cwd: workspaceRoot,
      content: "project memory marker",
    });
    expect(duplicate.id).toBe(project.id);
    await expect(nextRuntimeEvent(runtimeEvents, "plugins.dataChanged")).resolves.toMatchObject({
      type: "plugins.dataChanged",
    });
    await expect(
      readInstalledMemory(fixture.client, binding, "project", workspaceRoot),
    ).resolves.toEqual([project]);

    const orderingMarker = await fixture.client.sessions.create({
      workspace: { path: workspaceRoot },
      title: "Agent memory duplicate ordering marker",
    });
    const next = await within(runtimeEvents.next(), "event after duplicate agent-memory add");
    expect(next).toMatchObject({
      done: false,
      value: { type: "sessions.changed", sessionIds: expect.arrayContaining([orderingMarker.id]) },
    });

    const user = await addInstalledMemory(fixture.client, binding, {
      scope: "user",
      content: "user memory marker",
    });
    await expect(nextRuntimeEvent(runtimeEvents, "plugins.dataChanged")).resolves.toMatchObject({
      type: "plugins.dataChanged",
    });
    expect(user).toMatchObject({ scope: "user", origin: "user", status: "active" });
    await expect(
      readInstalledMemory(fixture.client, binding, "project", workspace.ref.path).then((data) => ({
        data,
      })),
    ).resolves.toMatchObject({
      data: [expect.objectContaining({ id: project.id, content: "project memory marker" })],
    });
    await expect(
      readInstalledMemory(fixture.client, binding, "user", "").then((data) => ({ data })),
    ).resolves.toMatchObject({
      data: [expect.objectContaining({ id: user.id, content: "user memory marker" })],
    });

    const updated = await updateInstalledMemory(fixture.client, binding, {
      id: project.id,
      expectedRevision: project.revision,
      content: "project memory marker updated",
      pinned: true,
    });
    await expect(nextRuntimeEvent(runtimeEvents, "plugins.dataChanged")).resolves.toMatchObject({
      type: "plugins.dataChanged",
    });
    expect(updated).toMatchObject({
      id: project.id,
      content: "project memory marker updated",
      pinned: true,
    });
    await expect(
      readInstalledMemory(fixture.client, binding, "project", workspace.ref.path).then((data) => ({
        data,
      })),
    ).resolves.toMatchObject({
      data: [
        expect.objectContaining({
          id: project.id,
          content: "project memory marker updated",
          pinned: true,
        }),
      ],
    });
    await expect(
      reviewInstalledMemory(fixture.client, binding, project.id, updated.revision, "approve"),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof OperationFailure && error.code === "not_pending",
    );

    await deleteInstalledMemory(fixture.client, binding, project.id, updated.revision);
    await expect(nextRuntimeEvent(runtimeEvents, "plugins.dataChanged")).resolves.toMatchObject({
      type: "plugins.dataChanged",
    });
    await deleteInstalledMemory(fixture.client, binding, user.id, user.revision);
    await expect(nextRuntimeEvent(runtimeEvents, "plugins.dataChanged")).resolves.toMatchObject({
      type: "plugins.dataChanged",
    });
    expect(
      (
        await readInstalledMemory(fixture.client, binding, "project", workspace.ref.path).then(
          (data) => ({
            data,
          }),
        )
      ).data.some((item) => item.id === project.id),
    ).toBe(false);
    expect(
      (
        await readInstalledMemory(fixture.client, binding, "user", "").then((data) => ({ data }))
      ).data.some((item) => item.id === user.id),
    ).toBe(false);
  }, 30_000);

  it("settles an out-of-range file read on the first Runtime rejection", async () => {
    const path = "rejected-range.txt";
    await writeFile(join(fixture.root, path), "first line");
    const workspace = fixture.client.workspace({ path: fixture.root });
    const request = { path, startLine: 2, endLine: 2 };
    const queryKey = [WORKSPACE_READ_FILE_KEY, { cwd: fixture.root, ...request }] as const;
    let attempts = 0;
    try {
      await expect(
        queryClient.fetchQuery({
          queryKey,
          queryFn: ({ signal }) => {
            attempts += 1;
            return workspace.files.read(request, signal);
          },
        }),
      ).rejects.toSatisfy(
        (error: unknown) => error instanceof RpcError && error.data.type === "invalid_params",
      );
      expect(attempts).toBe(1);
    } finally {
      queryClient.removeQueries({ queryKey, exact: true });
    }
  });

  it("consumes workspace files and hook trust through bound APIs", async () => {
    const repositoryRoot = join(fixture.root, "workspace-side-api-project");
    const workspaceRoot = join(repositoryRoot, "packages", "desktop");
    await mkdir(workspaceRoot, { recursive: true });
    await gitIn(repositoryRoot)("init", "--quiet", "--template=");

    await Promise.all([
      mkdir(join(repositoryRoot, ".flame"), { recursive: true }),
      mkdir(join(workspaceRoot, ".flame"), { recursive: true }),
      mkdir(join(fixture.runtimeHome, ".flame"), { recursive: true }),
      mkdir(join(workspaceRoot, "nested"), { recursive: true }),
    ]);
    await Promise.all([
      writeFile(join(workspaceRoot, "alpha.txt"), "first\nworkspace-side-api-marker\nthird\n"),
      writeFile(join(workspaceRoot, "nested", "bravo.txt"), "workspace-side-api-marker\n"),
      writeFile(join(workspaceRoot, ".gitignore"), "ignored.log\n"),
      writeFile(join(workspaceRoot, "ignored.log"), "ignored marker\n"),
      writeFile(join(repositoryRoot, "AGENTS.md"), "project-root instructions\n"),
      writeFile(join(workspaceRoot, ".flame", "AGENTS.md"), "workspace instructions\n"),
      writeFile(join(fixture.runtimeHome, ".flame", "AGENTS.md"), "home instructions\n"),
      writeFile(
        join(fixture.runtimeHome, ".flame", "hooks.json"),
        JSON.stringify({ hooks: [{ event: "SessionStart", inject: "global hook context" }] }),
      ),
      writeFile(
        join(repositoryRoot, ".flame", "hooks.json"),
        JSON.stringify({
          hooks: [{ event: "PreToolUse", matcher: "shell", command: "true" }],
        }),
      ),
    ]);

    const resolved = await fixture.client.workspaces.resolve({ path: workspaceRoot });
    const canonicalWorkspaceRoot = await realpath(workspaceRoot);
    expect(resolved).toMatchObject({
      ref: { path: canonicalWorkspaceRoot },
      repositoryRoot: await realpath(repositoryRoot),
      availability: "available",
    });
    if (!resolved.repositoryRoot) throw new Error("nested Git workspace omitted its project root");

    const workspace = fixture.client.workspace({ path: workspaceRoot });
    await expect(
      workspace.files.read({ path: "alpha.txt", startLine: 1, endLine: 2 }),
    ).resolves.toMatchObject({ content: "first\nworkspace-side-api-marker", startLine: 1 });

    const searched = await fixture.postRPC("workspace.files.search", {
      workspace: { path: workspaceRoot },
      query: "workspace-side-api-marker",
      limit: 1,
    });
    expect(searched.status).toBe(RPC_HTTP.callStatus);
    await expect(searched.json()).resolves.toMatchObject({
      result: {
        complete: false,
        coverage: { remainingPaths: 1 },
        matches: [{ path: "alpha.txt", lineNumber: 2 }],
      },
    });

    const listed = await workspace.files.list({ recursive: true, limit: 1 }).autoPagingToArray();
    expect(listed).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ path: "alpha.txt", name: "alpha.txt", type: "file" }),
        expect.objectContaining({ path: "nested/bravo.txt", name: "bravo.txt", type: "file" }),
      ]),
    );
    expect(listed.some((entry) => entry.path === "ignored.log")).toBe(false);
    await expect(workspace.files.list({ nameQuery: "brv", limit: 1 })).resolves.toMatchObject({
      data: [{ path: "nested/bravo.txt", name: "bravo.txt", type: "file" }],
    });
    const includingIgnored = await workspace.files
      .list({ recursive: true, includeIgnored: true, limit: 1 })
      .autoPagingToArray();
    expect(includingIgnored).toEqual(
      expect.arrayContaining([expect.objectContaining({ path: "ignored.log", type: "file" })]),
    );

    // A plain workspace cannot depend on Git's diagnosis of broken repository metadata.
    const plainRoot = join(fixture.suiteRoot, "workspace-side-api-plain");
    await mkdir(join(plainRoot, "empty"), { recursive: true });
    await writeFile(join(plainRoot, "visible.txt"), "visible\n");
    const plainListing = await fixture.client.workspace({ path: plainRoot }).files.list();
    expect(plainListing.data.toSorted((a, b) => a.path.localeCompare(b.path))).toMatchObject([
      { path: "empty", name: "empty", type: "dir" },
      { path: "visible.txt", name: "visible.txt", type: "file" },
    ]);
    await writeFile(join(plainRoot, ".git"), "gitdir: ../not-a-repository\n");
    const plainIncludingIgnored = await fixture.client
      .workspace({ path: plainRoot })
      .files.list({ includeIgnored: true });
    expect(plainIncludingIgnored.data.toSorted((a, b) => a.path.localeCompare(b.path))).toEqual(
      plainListing.data.toSorted((a, b) => a.path.localeCompare(b.path)),
    );
    expect(plainIncludingIgnored.data.some((entry) => entry.path === ".git")).toBe(false);
    const outsidePlainRoot = join(fixture.suiteRoot, "workspace-side-api-outside");
    await mkdir(outsidePlainRoot);
    await writeFile(join(outsidePlainRoot, "secret.txt"), "secret\n");
    await symlink(outsidePlainRoot, join(plainRoot, "escape"), "dir");
    await expect(
      fixture.client.workspace({ path: plainRoot }).files.list({ path: "escape" }),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "path_outside_root",
    );
    await expect(workspace.files.read({ path: "../AGENTS.md" })).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "path_outside_root",
    );

    const untrusted = await workspace.hooks.list();
    expect(untrusted).toMatchObject({
      repositoryRoot: resolved.repositoryRoot,
      repositoryTrusted: false,
    });
    expect(untrusted.hooks).toEqual([
      expect.objectContaining({
        event: "SessionStart",
        scope: "global",
        inject: "global hook context",
        active: true,
      }),
      expect.objectContaining({
        event: "PreToolUse",
        scope: "repository",
        matcher: "shell",
        command: "true",
        active: false,
      }),
    ]);
    const { events: hookEvents } = await watchRuntimeEvents(fixture.client, {
      topics: ["files.changed", "hooks.changed"],
      watches: [{ watchId: "hook-files", workspace: { path: workspaceRoot } }],
    });
    await fixture.client.hooks.setTrust(resolved.repositoryRoot, true);
    await expect(nextRuntimeEvent(hookEvents, "hooks.changed")).resolves.toMatchObject({
      type: "hooks.changed",
    });
    await expect(workspace.hooks.list()).resolves.toMatchObject({
      repositoryRoot: resolved.repositoryRoot,
      repositoryTrusted: true,
      hooks: [
        expect.objectContaining({ scope: "global", active: true }),
        expect.objectContaining({ scope: "repository", active: true }),
      ],
    });
    await fixture.client.hooks.setTrust(resolved.repositoryRoot, false);
    await expect(nextRuntimeEvent(hookEvents, "hooks.changed")).resolves.toMatchObject({
      type: "hooks.changed",
    });
    await expect(workspace.hooks.list()).resolves.toMatchObject({ repositoryTrusted: false });

    const externalHookChanges = [
      {
        path: join(fixture.runtimeHome, ".flame", "hooks.json"),
        marker: "external global hook",
        scope: "global",
        event: "SessionStart",
      },
      {
        path: join(repositoryRoot, ".flame", "hooks.json"),
        marker: "external project hook",
        scope: "repository",
        event: "UserPromptSubmit",
      },
      {
        path: join(workspaceRoot, ".flame", "hooks.json"),
        marker: "external cwd hook",
        scope: "repository",
        event: "Notification",
      },
    ] as const;
    for (const change of externalHookChanges) {
      await mkdir(dirname(change.path), { recursive: true });
      await writeFile(
        change.path,
        JSON.stringify({ hooks: [{ event: change.event, inject: change.marker }] }),
      );
      await expect(nextRuntimeEvent(hookEvents, "hooks.changed")).resolves.toMatchObject({
        type: "hooks.changed",
      });
      await expect(workspace.hooks.list()).resolves.toMatchObject({
        hooks: expect.arrayContaining([
          expect.objectContaining({ scope: change.scope, inject: change.marker }),
        ]),
      });
    }
  }, 30_000);
});
