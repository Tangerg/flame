import { releaseID } from "@/features/plugins/adapters/packages";
import { openComponentRealm } from "./componentRealm";
import { faultUnaryResponse, lookupKey } from "./transportFaults";
import { openWebSession } from "./webSessionFixture";
import { bindAgentSession } from "@/features/agent/adapters/agentSessionBinding";
import {
  readRuntimeSessionSummaries,
  readRuntimeSessionSummary,
} from "@/features/agent/adapters/runtimeSessionSummary";
import { sessionPlace } from "@/features/agent/application/session/sessionPlace";
import { workbenchSessionCatalog } from "@/features/command/menu/application/sessionMatches";
import { t } from "@/lib/i18n/index";
import { toolCardModel } from "@/features/chat/tools/application/toolCardModel";
import { buildTranscriptRows } from "@/features/agent/application/conversation/transcriptRows";
import {
  changedFiles,
  changedLines,
  settledApproval,
} from "@/features/agent/public/messagePresentation";
import { changesByMessage } from "@/features/chat/message/application/turnChanges";
import { runtimeServiceInspector } from "@/features/connection/adapters/runtimeServiceInspector";
import { QueryObserver } from "@tanstack/react-query";
import { startWorkspaceEventSubscription } from "@/features/workspace/application/workspaceEventLoop";
import { subscribeWorkspaceReadTargets } from "@/features/workspace/adapters/workspaceReadObservation";
import { subscribeRuntimeWorkspaceEvents } from "@/features/workspace/adapters/runtimeWorkspaceEvents";
import {
  invalidateWorkspaceEvent,
  replaceWorkspaceReadModels,
  retireWorkspaceReadModels,
} from "@/features/workspace/adapters/queryInvalidation";

import { readArchive, restoreArchive, reviewNewTree, reviewRestore } from "./transfer";
import {
  readDiff,
  readToolResult,
  JSONRPC_VERSION,
  RpcStreamError,
  RpcError,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  createSidecarClient,
  mutationSettlementIsUnknown,
  type FlameClient,
} from "@flame/runtime-client";
import {
  HTTP_HEADERS,
  RPC_HTTP,
  type TaskTree,
  type SessionView,
} from "@flame/runtime-client/wire";
import { validateMethodResult } from "@flame/runtime-client/validation";
import type { WireMethodName } from "@flame/runtime-client/methods";
import { WORKSPACE_READ_FILE_KEY } from "@/features/workspace/public/queries";
import { fileReferenceHref, readFileReference } from "@/features/workspace/public/fileReference";
import { queryClient } from "@/lib/queryClient";
import { TaskWorktreeCommands } from "../../../../../plugins/task-worktrees/component/commands";
import { sessionSearchCatalog } from "../../../../../plugins/session-search/component/catalog";
import {
  readWorktrees,
  startOrResumeSession,
} from "../../../../../plugins/task-worktrees/component/worktrees";
import {
  commentsText,
  commentSubject,
  placeComment,
} from "../../../../../plugins/diff/component/comments";
import { viewedPaths } from "../../../../../plugins/diff/component/diffRead";
import { parseVisualDiff, readVisualDiff } from "../../../../../plugins/diff/component/visualDiff";
import { createHash } from "node:crypto";
import {
  chmod,
  link,
  mkdir,
  readFile,
  realpath,
  rename,
  stat,
  symlink,
  unlink,
  utimes,
  writeFile,
} from "node:fs/promises";
import { dirname, join } from "node:path";
import { setInterval as interval } from "node:timers/promises";
import { describe, expect, it } from "vitest";
import {
  awaitRun,
  nextInvalidation,
  observeInvalidation,
  onlyApproval,
  response,
  sessionKey,
  waitingSet,
  watchCatalog,
  within,
  runKey,
} from "./observation";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { gitIn, taskOpening, taskKey } from "./gitCrash";
import { MemoryMutationStorage } from "./mutationStorage";

function worktreePanel(runtime: FlameClient) {
  const lifetime = new AbortController();
  const { signal } = lifetime;
  const commands = new TaskWorktreeCommands({ runtime, signal, track: (start) => start(signal) });
  return { commands, retire: () => lifetime.abort() };
}

describe("Go Runtime ↔ HTTP: Git command receipts", () => {
  const fixture = useRuntimeFixture({ packages: ["providers"] });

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

    const namespace = fixture.discovery.scope;
    const send = async (
      method: WireMethodName,
      params: unknown,
      key: string,
      expected: "done" | "failed" = "done",
    ) => {
      const response = await fixture.postRPC(method, params, {
        commandKey: key,
        [HTTP_HEADERS.scope]: namespace,
      });
      expect(response.status).toBe(RPC_HTTP.callStatus);
      const reply = (await response.json()) as { result?: { value: unknown }; error?: unknown };
      if (reply.result) {
        expect(reply.result).toMatchObject({
          state: expected,
          receipt: { method, key, scope: namespace },
        });
      }
      return reply;
    };
    const create = [
      "tasks.create",
      await taskOpening(fixture, source),
      crypto.randomUUID(),
    ] as const;
    const created = await send(...create);
    expect(created).toHaveProperty("result.value.workspaceId");
    const task = created.result!.value as TaskTree;
    const taskPath = await fixture.workspacePath(task.workspaceId);
    const taskFile = join(taskPath, file);
    await writeFile(taskFile, material);
    const reviewed = async () => {
      const { preview, digest } = await fixture.client.tasks.previewHandoff(taskKey(task));
      return ["tasks.handoff", { preview, digest }, crypto.randomUUID()] as const;
    };
    const staleBranch = await reviewed();
    await git("switch", "-q", "-c", "alternate");
    const refusedBranch = await send(...staleBranch);
    expect(refusedBranch).toMatchObject({
      error: { data: { code: "workspace_changed", recorded: true } },
    });
    expect((await git("show", `:${file}`)).stdout).toBe(baseline);

    const staleFile = await reviewed();
    const external = join(fixture.suiteRoot, "outside-checkout.txt");
    const tracked = join(source, file);
    await writeFile(external, "unrelated\n");
    const saved = join(fixture.suiteRoot, "tracked-original.txt");
    await rename(tracked, saved);
    await symlink(external, tracked);
    try {
      await expect(
        fixture.client.files.read({
          workspaceId: await fixture.resolveWorkspaceId(source),
          path: file,
          mode: "text",
        }),
      ).rejects.toMatchObject({ data: { code: "path_forbidden" } });
      await expect(send(...staleFile)).resolves.toMatchObject({
        error: { data: { code: "workspace_changed", recorded: true } },
      });
      expect(await readFile(external, "utf8")).toBe("unrelated\n");
    } finally {
      await unlink(tracked);
      await rename(saved, tracked);
      await utimes(tracked, 1, 1);
    }
    await expect(send(...staleBranch)).resolves.toEqual(refusedBranch);
    const { preview, digest } = await fixture.client.tasks.previewHandoff(taskKey(task));
    const apply = ["tasks.handoff", { preview, digest }, crypto.randomUUID()] as const;
    const applied = await send(...apply);
    expect(applied).toMatchObject({
      result: { value: { id: task.id, state: "ready", available: true } },
    });
    const settled = applied.result!.value as TaskTree;
    expect(settled.version).not.toBe(task.version);
    await expect(fixture.client.tasks.release(taskKey(task))).rejects.toMatchObject({
      data: { code: "version_conflict", recovery: "refresh" },
    });
    expect((await git("show", `:${file}`)).stdout).toBe(material);
    await writeFile(taskFile, baseline);
    const release = ["tasks.release", taskKey(settled), crypto.randomUUID()] as const;
    const draft = join(taskPath, "draft.txt");
    const draftContents = "untracked work\n";
    await git("config", "status.showUntrackedFiles", "no");
    await writeFile(draft, draftContents);
    const releaseWithDraft = [release[0], release[1], crypto.randomUUID()] as const;
    const refused = await send(...releaseWithDraft, "failed");
    expect(refused).toMatchObject({
      result: { state: "failed", failure: { code: "task_in_use", recorded: true } },
    });
    await expect(readFile(draft, "utf8")).resolves.toBe(draftContents);
    await unlink(draft);
    await expect(send(...releaseWithDraft, "failed")).resolves.toEqual(refused);

    const released = await send(...release);
    expect(released).toEqual({
      jsonrpc: JSONRPC_VERSION,
      id: release[0],
      result: {
        state: "done",
        receipt: expect.any(Object),
        value: expect.objectContaining({ id: task.id, available: false, state: "released" }),
      },
    });
    await expect(stat(taskPath)).rejects.toMatchObject({ code: "ENOENT" });

    await git("commit", "--quiet", "-m", "approved handoff");
    const {
      card: {
        session: { id, historyId },
      },
    } = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(source),
      title: "Git command receipts",
    });
    const sessionId = asSessionId(id);
    const run = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "Capture the handed-off checkout." }],
    });
    await awaitRun(fixture.client, run);
    await writeFile(join(source, file), "edit after the checkpoint\n");
    const fileReview = await fixture.client.history.preview({
      sessionId,
      historyId,
      kind: "rollback",
      scope: "files",
      boundary: { position: "through", runId: run.runId },
    });
    const rollback = [
      "history.rollback",
      { preview: fileReview.preview },
      crypto.randomUUID(),
    ] as const;
    const rolledBack = await send(...rollback);
    expect(rolledBack).toMatchObject({
      result: {
        value: {
          maintenance: { sessionId: id, priorHistoryId: historyId, state: "committed" },
          unavailable: "noOpening",
        },
      },
    });
    await expect(readFile(join(source, file), "utf8")).resolves.toBe(material);

    const { review, destination } = await reviewNewTree(
      fixture.client,
      (await fixture.client.sessions.get(sessionId)).card.session,
    );
    const fork = ["history.fork", { preview: review.preview }, crypto.randomUUID()] as const;
    const unkeyed = await fixture.postRPC(fork[0], fork[1]);
    await expect(unkeyed.json()).resolves.toMatchObject({
      error: { data: { code: "invalid_params" } },
    });
    await expect(stat(destination)).rejects.toMatchObject({ code: "ENOENT" });
    const forked = await send(...fork);
    expect(forked).toMatchObject({
      result: { value: { session: { workspaceId: expect.any(String) } } },
    });
    const child = (await fixture.client.sessions.list()).items.find(
      (card) => card.session.id !== sessionId,
    );
    await expect(fixture.workspacePath(child?.session.workspaceId)).resolves.toBe(destination);
    expect(forked).toMatchObject({ result: { value: { session: child?.session } } });
    expect((await git("worktree", "list", "--porcelain")).stdout).toContain(destination);

    const restart = async (executableSearchPath?: string) => {
      await fixture.stopRuntimeProcess();
      await fixture.startRuntimeProcess({ executableSearchPath });

      return fixture.discovery;
    };
    const restricted = await restart("");
    expect(restricted.features.includes("git")).toBe(false);

    const denied = {
      error: { data: { code: "capability_unavailable" } },
    };
    const newKey = crypto.randomUUID();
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

    const rebound = await send(apply[0], { preview, digest: "0".repeat(64) }, apply[2]);
    expect(rebound).toMatchObject({
      error: { data: { code: "key_conflict" } },
    });
    await restart();
    await expect(send(create[0], create[1], newKey)).resolves.toMatchObject({
      error: { data: { code: "workspace_changed" } },
    });
    await expect(
      send(create[0], await taskOpening(fixture, source), crypto.randomUUID()),
    ).resolves.toHaveProperty("result.value.workspaceId");
  }, 30_000);
});

describe("Approved file history", () => {
  const fixture = useRuntimeFixture({ packages: ["providers"] });

  it("reopens the approved lines after a restart even when the original patch named the same file and hunk", async () => {
    const { client } = fixture;
    const path = join(fixture.root, "agent-write.txt");
    await writeFile(path, "before\n");
    const { version } = await client.approval.getMode();
    await client.approval.setMode({ mode: "safe", version });
    const workspaceId = await fixture.resolveWorkspaceId(fixture.root);
    const session = await client.sessions.create({ workspaceId });
    const sessionId = asSessionId(session.card.session.id);
    const started = await client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_FILE_WRITE revise the proposal." }],
    });
    const set = await waitingSet(client, started);
    const approval = onlyApproval(set);
    expect(approval.options.proposal.tool.name).toBe("apply_patch");
    const patch = "--- a/agent-write.txt\n+++ b/agent-write.txt\n@@ -1 +1 @@\n-before\n+reviewed\n";
    const { preview } = await client.requests.preview({
      ...sessionKey(started),
      condition: set.condition,
      requestId: approval.id,
      decision: "allow",
      arguments: { patch },
    });
    await client.runs.respond(
      response(set, { requestId: approval.id, decision: "allow", preview }),
    );
    await expect(awaitRun(client, started)).resolves.toMatchObject({
      outcome: { kind: "completed" },
    });
    expect(await readFile(path, "utf8")).toBe("reviewed\n");

    const archive = await readArchive(client, sessionId);
    const body = archive.items.find((item) => item.id === approval.itemId)?.body;
    if (body?.type !== "tool") throw new Error("missing archived file edit");
    expect(body.editedArguments).toEqual({ patch });
    body.editedArguments = body.arguments;
    await expect(reviewRestore(client, workspaceId, archive)).rejects.toMatchObject({
      data: { code: "archive_invalid" },
    });
    // An archive can carry the revision on the invocation alone.
    delete body.editedArguments;
    await restoreArchive(client, workspaceId, archive);

    await fixture.stopRuntimeProcess();
    await writeFile(path, "later\n");
    await fixture.startRuntimeProcess();
    const web = openWebSession(fixture.client, sessionId);
    try {
      expect(await web.agent.access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
      const view = web.agent.dependencies.view.getCurrentView();
      const tool = view.toolCalls[approval.itemId]!;
      expect(tool.args.patch).toContain("+after");
      expect(tool.editedArgs).toEqual({ patch });
      expect(settledApproval(tool)).toBe("edited");
      const changes = changesByMessage(buildTranscriptRows(view), fixture.root);
      expect([...changes.values()].flat()).toMatchObject([
        {
          path: "agent-write.txt",
          revised: true,
          patches: [{ patch: expect.stringContaining("+reviewed") }],
        },
      ]);
    } finally {
      web.dispose();
    }
  }, 30_000);
});

describe("Git file identity in workspace and task reviews", () => {
  const fixture = useRuntimeFixture({ packages: [] });

  it("reviews and stages the exact Git files across mode, name and type changes", async () => {
    const source = join(fixture.root, "patch-files");
    const script = "scripts b/start.sh";
    const symlinkPath = "material.txt";
    const renamed = "new b/name.txt";
    await mkdir(join(source, "scripts b"), { recursive: true });
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("config", "core.filemode", "true");
    await git("config", "core.symlinks", "true");
    await writeFile(join(source, script), "#!/bin/sh\n", { mode: 0o644 });
    await writeFile(join(source, symlinkPath), "first\nsecond\n");
    await writeFile(join(source, "old.txt"), "destination\n");
    await git("add", ".");
    await git("commit", "--quiet", "-m", "patch baseline");

    const { tasks } = fixture.client;
    const task = await tasks.create(await taskOpening(fixture, source));
    const checkout = await fixture.workspacePath(task.workspaceId);
    const work = gitIn(checkout);
    await chmod(join(checkout, script), 0o755);
    await mkdir(join(checkout, "new b"));
    await work("mv", "old.txt", renamed);
    await unlink(join(checkout, symlinkPath));
    await symlink(renamed, join(checkout, symlinkPath));
    const captured = await readVisualDiff(
      fixture.client,
      task.workspaceId!,
      "all",
      new AbortController().signal,
    );
    const visual = parseVisualDiff(captured);
    expect(visual.patches.get(script)?.source).toContain("new mode 100755");
    expect(visual.files.find(({ path }) => path === renamed)?.oldPath).toBe("old.txt");
    expect(commentSubject(visual, symlinkPath, { side: "before", start: 2, end: 2 }).code).toEqual([
      "second\n",
    ]);
    expect(commentSubject(visual, symlinkPath, { side: "after", start: 1, end: 1 }).code).toEqual([
      renamed,
    ]);
    expect(visual.patch).toBe(captured.files.map(({ text }) => text).join(""));

    const { files, preview, digest } = await tasks.previewHandoff(taskKey(task));
    expect(files.map(({ path }) => path)).toEqual(visual.files.map(({ path }) => path));
    expect(files.find(({ path }) => path === renamed)).toMatchObject({
      oldPath: "old.txt",
      kind: "renamed",
    });
    expect(files.find(({ path }) => path === symlinkPath)).toMatchObject({
      kind: "modified",
      addedLines: 1,
      deletedLines: 2,
      fragments: [
        expect.stringContaining("deleted file mode"),
        expect.stringContaining("new file mode"),
      ],
    });
    const original = await work("diff", "--binary", "-M", "--relative", "HEAD");
    expect(files.flatMap(({ fragments }) => fragments).join("")).toBe(original.stdout);
    await tasks.handoff({ preview, digest });
    expect((await git("ls-files", "--stage", "--", script)).stdout).toMatch(/^100755 /);
    expect((await git("show", ":" + symlinkPath)).stdout).toBe(renamed);
    expect((await git("show", ":" + renamed)).stdout).toBe("destination\n");
  });
});

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: workspace", () => {
  const fixture = useRuntimeFixture({
    packages: ["filewatch", "hooks", "providers", "task-worktrees"],
  });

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
    const recoveredKeys: string[] = [];
    const storage = new MemoryMutationStorage();
    let deliverReceipts = false;
    const openClient = () =>
      createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: async (url, init) => {
            const headers = new Headers(init?.headers);
            const response = await fetch(url, init);
            const lookup = lookupKey(init);
            if (lookup) {
              if (!deliverReceipts) throw new TypeError("worktree receipt lookup unavailable");
              recoveredKeys.push(lookup);
            }
            if (headers.get(HTTP_HEADERS.method) === "tasks.create") {
              const key = rpcCommandKey(init?.body);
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
        { capabilities: () => fixture.discovery, mutationStorage: storage },
      );
    const catalog = () => fixture.client.tasks.list({});
    const { events } = await watchCatalog(fixture.client, {
      topics: [{ name: "tasks" }],
    });
    const disconnected = openClient();
    const first = worktreePanel(disconnected);
    const connected = openClient();
    const restored = worktreePanel(connected);
    let recoveredPath: string | undefined;
    try {
      const request = {
        source: { workspaceId: await fixture.resolveWorkspaceId(source) },
        base: "HEAD",
      };
      await expect(first.commands.create(request)).resolves.toBeUndefined();
      expect(first.commands.snapshot()).toMatchObject({
        phase: "unconfirmed",
        operation: "create",
      });
      await nextInvalidation(events, "tasks");
      const original = (await catalog()).items;
      expect(original).toHaveLength(1);
      const [worktree] = original;
      if (!worktree) throw new Error("the Runtime did not commit the original worktree");
      recoveredPath = join(await fixture.workspacePath(worktree.workspaceId), file);
      expect(storage.size).toBe(1);
      first.retire();
      await disconnected.close();

      const { commands } = restored;
      commands.restorePending();
      expect(commands.snapshot()).toMatchObject({ phase: "unconfirmed", operation: "create" });
      const sent = originalKeys.length;
      await expect(commands.create(request)).resolves.toBeUndefined();
      expect(originalKeys).toHaveLength(sent);
      deliverReceipts = true;
      await expect(commands.recover()).resolves.toMatchObject({ id: worktree.id });
      expect(commands.snapshot()).toEqual({ phase: "idle" });
      expect(originalKeys).toHaveLength(1);
      expect(recoveredKeys).toEqual(originalKeys);
      expect(new Set(originalKeys).size).toBe(1);
      expect((await catalog()).items.map(({ id }) => id)).toEqual([worktree.id]);
      expect(storage.size).toBe(0);

      await writeFile(recoveredPath, change);
      const handoff = await connected.tasks.previewHandoff(taskKey(worktree));
      expect(handoff.target.branch).toBeUndefined();
      expect(handoff.target.head).toBe(worktree.baseCommit);
      await expect(
        commands.apply({ preview: handoff.preview, digest: handoff.digest }),
      ).resolves.toMatchObject({ id: worktree.id });
      expect(commands.snapshot()).toEqual({ phase: "idle" });
      expect((await git("show", `:${file}`)).stdout).toBe(change);
      await writeFile(recoveredPath, baseline);
      const present = (await catalog()).items.find((item) => item.id === worktree.id);
      if (!present) throw new Error("handoff lost the task");
      await expect(commands.release(taskKey(present))).resolves.toMatchObject({ id: worktree.id });
      expect(commands.snapshot()).toEqual({ phase: "idle" });
      await nextInvalidation(events, "tasks");
      expect((await catalog()).items).toEqual([]);
    } finally {
      first.retire();
      restored.retire();
      await Promise.all([disconnected.close(), connected.close()]);
      for (const worktree of (await catalog()).items) {
        if (
          recoveredPath &&
          (await fixture.workspacePath(worktree.workspaceId)) === dirname(recoveredPath)
        )
          await writeFile(recoveredPath, baseline);
        await fixture.client.tasks.release(taskKey(worktree));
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
      const { tasks } = fixture.client;
      const task = await tasks.create(await taskOpening(fixture, source));
      const taskPath = await fixture.workspacePath(task.workspaceId);
      const taskFile = join(taskPath, file);
      const method = operation === "apply" ? "tasks.handoff" : "tasks.release";
      const storage = new MemoryMutationStorage();
      const receipts: { key: string; result: unknown }[] = [];
      const checked: typeof receipts = [];
      const openClient = (loseReceipt: boolean) =>
        createFlameClient(
          createHttpTransport({
            baseUrl: fixture.baseUrl,
            localToken: fixture.localToken,
            fetch: async (url, init) => {
              const response = await fetch(url, init);
              const headers = new Headers(init?.headers);
              const lookup = lookupKey(init);
              if (lookup) {
                if (loseReceipt) throw new TypeError("Git receipt lookup unavailable");
                const envelope = (await response.clone().json()) as {
                  result: { decision: unknown };
                };
                checked.push({ key: lookup, result: envelope.result.decision });
                return response;
              }
              if (headers.get(HTTP_HEADERS.method) !== method) return response;
              const key = rpcCommandKey(init?.body);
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
          { capabilities: () => fixture.discovery, mutationStorage: storage },
        );
      const disconnected = openClient(true);
      const { commands, retire } = worktreePanel(disconnected);
      try {
        if (operation === "apply") {
          await writeFile(taskFile, change);
          const preview = await tasks.previewHandoff(taskKey(task));
          await expect(
            commands.apply({ preview: preview.preview, digest: preview.digest }),
          ).resolves.toBeUndefined();
          expect((await git("show", `:${file}`)).stdout).toBe(change);
        } else {
          await expect(commands.release(taskKey(task))).resolves.toBeUndefined();
          await expect(stat(taskPath)).rejects.toMatchObject({ code: "ENOENT" });
        }
        expect(commands.snapshot()).toMatchObject({ phase: "unconfirmed", operation });
        const original = receipts[0];
        if (!original) throw new Error("the original Git receipt was not captured");
        expect(receipts).toHaveLength(1);
        expect(storage.size).toBe(1);
        retire();
        await disconnected.close();

        const connected = openClient(false);
        const { commands: restored, retire: retireRestored } = worktreePanel(connected);
        try {
          restored.restorePending();
          expect(restored.snapshot()).toMatchObject({ phase: "unconfirmed", operation });
          await expect(restored.recover()).resolves.toMatchObject({ id: task.id });
          expect(restored.snapshot()).toEqual({ phase: "idle" });
          expect(receipts).toEqual([original]);
          expect(checked).toEqual([original]);
          expect(storage.size).toBe(0);
        } finally {
          retireRestored();
          await connected.close();
        }
      } finally {
        retire();
        await disconnected.close();
        const present = (await tasks.list({ taskId: task.id })).items[0];
        if (present?.state === "ready") {
          await writeFile(taskFile, baseline);
          await tasks.release(taskKey(present));
        }
      }
    },
    30_000,
  );

  it("grants the workspace panel access to the task catalog and only opens sessions in ready tasks", async () => {
    const source = join(fixture.root, "panel-source");
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=", "--initial-branch=main");
    await git("commit", "--quiet", "--allow-empty", "-m", "initial");
    const installed = await fixture.packageNamed("flame.task-worktrees");
    const component = installed.release.components.find((entry) => entry.id === "tasks")!;
    const asset = { ...releaseID(installed), componentId: component.id, path: component.entry };
    const panel = await openComponentRealm(fixture, asset, {
      scope: "workspace",
      workspaceId: fixture.workspaceId,
    });
    try {
      const { client, delegated, access } = panel;
      expect(access.scope).toBe("workspace");
      expect(access.runtime).not.toHaveProperty("files");
      expect(access.runtime).not.toHaveProperty("plugins");
      expect(access.runtime).not.toHaveProperty("sessions.get");
      expect(access.runtime).not.toHaveProperty("changes");
      expect(access.runtime).toHaveProperty("sessions.list");
      expect(access.runtime).toHaveProperty("tasks.create");
      expect(delegated.methods).not.toContain("providers.update");
      expect(delegated.methods).not.toContain("files.read");
      expect(delegated.methods).not.toContain("sessions.get");
      const refusal = { data: { code: "audience_forbidden" } };
      await expect(client.sessions.list({})).rejects.toMatchObject(refusal);
      await expect(
        client.sessions.create({ workspaceId: fixture.workspaceId }),
      ).rejects.toMatchObject(refusal);
      const target = await client.workspaces.resolve({ kind: "hostPath", path: source });
      const checkout = await client.workspaces.checkout({ workspaceId: target.id });
      const task = await client.tasks.create({
        sourceId: target.id,
        revision: checkout!.revision,
        base: "HEAD",
      });
      try {
        const workspaceId = task.workspaceId!;
        expect((await client.tasks.list({ sourceId: target.id })).items).toContainEqual(task);
        const result = await client.sessions.create({ workspaceId });
        const sessionId = asSessionId(result.card.session.id);
        try {
          expect((await client.sessions.list({ workspaceId, limit: 1 })).items[0]?.session.id).toBe(
            sessionId,
          );
          await expect(client.sessions.list({ workspaceId: target.id })).rejects.toMatchObject(
            refusal,
          );
          const opened = await readRuntimeSessionSummary(fixture.client, sessionId);
          const listed = (await readRuntimeSessionSummaries(fixture.client)).find(
            ({ id }) => id === sessionId,
          );
          expect(opened?.workspace).toMatchObject({ id: workspaceId, kind: "task" });
          expect(listed?.workspace).toEqual(opened?.workspace);
          expect(sessionPlace(opened!).folder).toMatchObject({ workspaceId, kind: "task" });
          const label = (id: string) => t("folder.worktree", { id });
          const name = label(task.id.slice(0, 7));
          const search = sessionSearchCatalog(
            [result.card],
            (await client.workspaces.list({ workspaceId })).items,
            "Untitled",
            label,
          );
          const workbench = workbenchSessionCatalog([listed!], [], t);
          for (const catalog of [search, workbench]) {
            expect(catalog.matches(name)).toMatchObject([
              { id: sessionId, workspace: name, path: listed!.workspace.path },
            ]);
            expect(catalog.matches(listed!.workspace.path)[0]?.id).toBe(sessionId);
          }
        } finally {
          await fixture.client.sessions.delete(await fixture.deletionTarget(sessionId));
        }
      } finally {
        await client.tasks.release(taskKey(task));
      }
    } finally {
      await panel.close();
    }
  }, 30_000);

  it("opens the displayed worktree session and recovers its first creation once", async () => {
    const source = join(fixture.root, "task-session");
    await mkdir(source);
    const git = gitIn(source);
    await git("init", "--quiet", "--template=");
    await git("commit", "--quiet", "--allow-empty", "-m", "initial");
    const installed = await fixture.packageNamed("flame.task-worktrees");
    const component = installed.release.components.find((entry) => entry.id === "tasks")!;
    const loss = faultUnaryResponse("sessions.create", "afterCommit");
    const panel = await openComponentRealm(
      fixture,
      { ...releaseID(installed), componentId: component.id, path: component.entry },
      { scope: "workspace", workspaceId: fixture.workspaceId },
      { fetch: loss.fetch },
    );
    const { client } = panel;
    const signal = new AbortController().signal;
    try {
      const task = await client.tasks.create(await taskOpening(fixture, source));
      const workspaceId = task.workspaceId!;
      const scope = { workspaceId: fixture.workspaceId, filter: { sourceId: task.sourceId } };
      try {
        const first = await startOrResumeSession(client.sessions, { workspaceId }, signal);
        if (first.state !== "unknown") throw new Error("Expected to lose the creation receipt");
        const recovered = await startOrResumeSession(
          client.sessions,
          { workspaceId, retry: first.command },
          signal,
        );
        if (recovered.state !== "ready") throw new Error("Failed to recover the original session");
        expect(loss.attempts()).toBe(1);
        expect(loss.lookups()).toEqual([first.command.idempotencyKey]);
        const [row] = (await readWorktrees(client, scope, signal)).items;
        expect(row?.session?.id).toBe(recovered.session.id);
        await expect(
          startOrResumeSession(client.sessions, { workspaceId }, signal),
        ).resolves.toEqual({ state: "changed" });
        const original = (await client.sessions.list({ workspaceId, limit: 1 })).items[0]!;
        await fixture.client.sessions.setFavorite({
          sessionId: original.session.id,
          version: original.preferences.version,
          favorite: true,
        });
        const other = await fixture.client.sessions.create({
          workspaceId,
          title: "Another window",
        });
        const favorites = await client.sessions.list({ workspaceId, limit: 1 });
        expect(favorites.items[0]?.session.id).toBe(recovered.session.id);
        expect(favorites.next).toBeTruthy();
        const more = await client.sessions.list({ workspaceId, cursor: favorites.next, limit: 1 });
        expect(more.items[0]?.session.id).toBe(other.card.session.id);
        const found = await client.sessions.list({ workspaceId, search: "window" });
        expect(found.items.map(({ session }) => session.id)).toEqual([other.card.session.id]);
        expect((await readWorktrees(client, scope, signal)).items[0]?.session?.id).toBe(
          other.card.session.id,
        );
        await expect(
          startOrResumeSession(client.sessions, { workspaceId, displayed: row!.session }, signal),
        ).resolves.toMatchObject({
          state: "ready",
          session: { id: recovered.session.id },
        });
        expect(loss.attempts()).toBe(1);
        expect((await client.sessions.list({ workspaceId })).items).toHaveLength(2);
      } finally {
        for (const { session } of await fixture.client.sessions
          .list({ workspaceId })
          .autoPagingToArray())
          await fixture.client.sessions.delete(
            await fixture.deletionTarget(asSessionId(session.id)),
          );
        await fixture.client.tasks.release(taskKey(task));
      }
    } finally {
      await panel.close();
    }
  }, 30_000);

  it("keeps the current repository when restoring another worktree filter from a subdirectory", async () => {
    const home = join(fixture.root, "home-source");
    const nested = join(home, "nested");
    const other = join(fixture.root, "other-source");
    await mkdir(nested, { recursive: true });
    await mkdir(other);
    for (const path of [home, other]) {
      const git = gitIn(path);
      await git("init", "--quiet", "--template=");
      await git("commit", "--quiet", "--allow-empty", "-m", "initial");
    }

    const workspaceId = await fixture.resolveWorkspaceId(nested);
    const installed = await fixture.packageNamed("flame.task-worktrees");
    const component = installed.release.components.find((entry) => entry.id === "tasks")!;
    const panel = await openComponentRealm(
      fixture,
      { ...releaseID(installed), componentId: component.id, path: component.entry },
      { scope: "workspace", workspaceId },
    );
    const { client } = panel;
    const signal = new AbortController().signal;
    try {
      const task = await client.tasks.create(await taskOpening(fixture, other));
      const elsewhere = { workspaceId, filter: { sourceId: task.sourceId } };
      try {
        const restored = await readWorktrees(client, elsewhere, signal);
        expect(restored.items.map(({ task }) => task.id)).toEqual([task.id]);
        const homeId = await fixture.resolveWorkspaceId(home);
        expect(restored.current?.id).toBe(homeId);
        expect(restored.sources.map(({ id }) => id).sort()).toEqual([homeId, task.sourceId].sort());
        const all = await readWorktrees(client, { workspaceId, filter: "all" }, signal);
        expect(all.current?.id).toBe(homeId);
        expect(all.items.map(({ task }) => task.id)).toEqual([task.id]);
        expect((await readWorktrees(client, { workspaceId }, signal)).items).toEqual([]);
        const checkout = await readWorktrees(client, { workspaceId: task.workspaceId! }, signal);
        expect(checkout.current?.id).toBe(task.sourceId);
      } finally {
        await client.tasks.release(taskKey(task));
      }
      const emptied = await readWorktrees(client, elsewhere, signal);
      expect(emptied.items).toEqual([]);
      expect(emptied.sources.map(({ id }) => id)).toContain(task.sourceId);
    } finally {
      await panel.close();
    }
  }, 30_000);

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

    const tasks = fixture.client.tasks;
    const selected = await tasks.create(await taskOpening(fixture, source));
    const other = await tasks.create(await taskOpening(fixture, otherSource));
    const marker = join(await fixture.workspacePath(other.workspaceId), ".git");
    const originalMarker = await readFile(marker);
    try {
      const sources = (await tasks.list({})).sources;
      expect(sources.map((value) => value.id)).toEqual([other.sourceId, selected.sourceId]);
      expect((await tasks.list({})).items).toEqual(expect.arrayContaining([selected, other]));
      const first = await tasks.list({ limit: 1 });
      expect(first.items).toHaveLength(1);
      expect(first.next).toBeTruthy();
      await expect(
        tasks.list({ cursor: first.next, sourceId: selected.sourceId }),
      ).rejects.toMatchObject({ data: { code: "cursor_invalid" } });
      const subdirectory = await fixture.resolveWorkspaceId(nested);
      expect(
        (await tasks.list({ workspaceId: subdirectory, sourceId: selected.sourceId })).items,
      ).toEqual([]);
      await writeFile(marker, "invalid Git metadata\n");
      await expect(tasks.list({})).rejects.toThrow();
      const expected = { sources, items: [selected] };
      await expect(tasks.list({ taskId: selected.id })).resolves.toEqual(expected);
      await expect(tasks.list({ workspaceId: selected.workspaceId })).resolves.toEqual(expected);
      await expect(tasks.list({ sourceId: selected.sourceId })).resolves.toEqual(expected);
      const workspaceId = await fixture.resolveWorkspaceId(plainFolder);
      await expect(tasks.list({ sourceId: workspaceId })).resolves.toEqual({ sources, items: [] });
      const plain = await readWorktrees(
        fixture.client,
        { workspaceId },
        new AbortController().signal,
      );
      expect(plain.items).toEqual([]);
      expect(plain.current).toBeUndefined();
      expect(plain.sources).toEqual(sources);
    } finally {
      await writeFile(marker, originalMarker);
      await tasks.release(taskKey(other));
      const released = await tasks.release(taskKey(selected));
      await expect(tasks.list({ taskId: selected.id })).resolves.toMatchObject({
        items: [released],
      });
    }
  }, 30_000);

  it("reads current diagnostic tool output through the query binding", async () => {
    const workspace = { path: join(fixture.root, "diagnostic-query") };
    await mkdir(workspace.path);
    const filename = "diagnostic-notes.txt";
    const path = join(workspace.path, filename);
    const workspaceId = await fixture.resolveWorkspaceId(workspace.path);
    const tools = await fixture.client.tools.list({ workspaceId, limit: 1 }).autoPagingToArray();
    const readTool = tools.find((entry) => entry.name === "read");
    expect(readTool).toMatchObject({ safety: "read", diagnostic: true, enabled: true });
    const tool = readTool!.identity;
    const request = { workspaceId, tool, arguments: { path: filename } };
    const read = async () => JSON.stringify((await fixture.client.tools.inspect(request)).output);
    const other = tools.find(
      ({ diagnostic, identity }) => !diagnostic && identity.origin === "builtin",
    );
    expect(other).toBeDefined();
    await expect(
      fixture.client.tools.inspect({ ...request, tool: other!.identity }),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "diagnostic_forbidden",
    );
    await expect(
      fixture.client.tools.inspect({ ...request, tool: { ...tool, fingerprint: "0".repeat(64) } }),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "source_changed",
    );
    await writeFile(path, "original diagnostic text\n");
    await expect(read()).resolves.toContain("original diagnostic text");
    const keyed = await fixture.postRPC("tools.inspect", request, {
      commandKey: crypto.randomUUID(),
    });
    await expect(keyed.json()).resolves.toMatchObject({
      error: { data: { code: "invalid_params" } },
    });
    await writeFile(path, "current diagnostic text\n");
    await expect(read()).resolves.toContain("current diagnostic text");
  });

  it("reconciles an agent file write through the workspace topic", async () => {
    const workspaceRoot = join(fixture.root, "workspace-agent-write");
    await mkdir(workspaceRoot);
    await writeFile(join(workspaceRoot, "agent-write.txt"), "before\n");
    const session = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(workspaceRoot),
      title: "HTTP agent file write",
    });
    const { events: runtimeEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "workspace", workspaceId: session.card.session.workspaceId }],
    });

    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(asSessionId(session.card.session.id)),
      input: [{ kind: "text", text: "E2E_FILE_WRITE update the fixture." }],
    });
    await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
      status: "finished",
      outcome: { kind: "completed" },
    });
    const changed = await observeInvalidation(runtimeEvents, "agent write", (event) =>
      event.changedPaths?.includes("agent-write.txt") ? event : undefined,
    );
    expect(changed).toMatchObject({
      topic: { name: "workspace", workspaceId: session.card.session.workspaceId },
      changedPaths: ["agent-write.txt"],
    });
    if (!session.card.session.workspaceId) throw new Error("agent session has no workspace");
    const file = await fixture.client.files.read({
      workspaceId: session.card.session.workspaceId,
      path: "agent-write.txt",
      mode: "text",
    });
    if (file.text !== "after\n") {
      const toolEvents = await fixture.client.items.list({ ...runKey(started), kind: ["tool"] });
      throw new Error(`agent write did not persist: ${JSON.stringify(toolEvents)}`);
    }
  }, 30_000);

  it("keeps a search with a skipped file inspectable when no match was returned", async () => {
    const root = join(fixture.root, "workspace-search-coverage");
    await mkdir(root);
    await writeFile(join(root, "a.txt"), "searchable\n");
    await symlink("a.txt", join(root, "link.txt"));
    const session = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(root),
    });
    const sessionId = asSessionId(session.card.session.id);
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_SEARCH_COVERAGE search every file." }],
    });
    await awaitRun(fixture.client, started);
    const web = openWebSession(fixture.client, sessionId);
    try {
      expect(await web.agent.access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
      const { toolCalls } = web.agent.dependencies.view.getCurrentView();
      const call = Object.values(toolCalls).find((tool) => tool.name === "grep");
      if (!call?.source) throw new Error("missing recorded search");
      const { items } = await fixture.client.items.results({
        ...runKey(started),
        tool: call.source,
      });
      expect(items).toHaveLength(1);
      expect(await readToolResult(fixture.client, items[0]!)).toEqual(call.search);
      expect(call.search).toMatchObject({
        total: 0,
        hits: [],
        complete: false,
        coverage: { skippedFiles: 1, remainingPaths: 0 },
      });
      const card = toolCardModel(t, call);
      expect(card.disclosable).toBe(true);
      const labels = card.metaItems.map((item) => item.label);
      expect(labels).toContain(t("tool.meta.partialSearch"));
      expect(labels).not.toContain(t("tool.meta.noMatches"));
    } finally {
      web.dispose();
    }
  }, 30_000);

  it("reopens a multi-file unified diff with each file's own lines and counts", async () => {
    const root = join(fixture.root, "workspace-multi-file");
    await mkdir(root);
    await writeFile(join(root, "morning.txt"), "-- before\n");
    await writeFile(join(root, "evening.txt"), "dusk\n");
    await writeFile(join(root, "noon.txt"), "noon\n");
    const session = await fixture.client.sessions.create({
      workspaceId: await fixture.resolveWorkspaceId(root),
    });
    const sessionId = asSessionId(session.card.session.id);
    const started = await fixture.client.runs.start({
      target: await fixture.startTarget(sessionId),
      input: [{ kind: "text", text: "E2E_MULTI_FILE_DIFF update the daily schedule." }],
    });
    await awaitRun(fixture.client, started);
    expect(await readFile(join(root, "morning.txt"), "utf8")).toBe("++ after\n");
    expect(await readFile(join(root, "evening.txt"), "utf8")).toBe("sunset\ntwilight\n");
    expect(await readFile(join(root, "midday.txt"), "utf8")).toBe("noon\n");
    expect(await readFile(join(root, "night.txt"), "utf8")).toBe("midnight\n");

    const web = openWebSession(fixture.client, sessionId);
    try {
      expect(await web.agent.access.synchronizeRewrittenSessionView(sessionId)).toBe(true);
      const { toolCalls } = web.agent.dependencies.view.getCurrentView();
      const changes = Object.values(toolCalls).flatMap((tool) => changedFiles(tool, root));
      expect(changes).toMatchObject([
        { path: "morning.txt", added: 1, removed: 1, patch: expect.stringContaining("+++ after") },
        { path: "evening.txt", added: 2, removed: 1, patch: expect.stringContaining("+twilight") },
        { path: "midday.txt", status: "moved", from: "noon.txt", added: 0, removed: 0 },
        {
          path: "night.txt",
          status: "added",
          added: 1,
          removed: 0,
          patch: expect.stringContaining("+midnight"),
        },
      ]);
      expect(changes[0]!.patch).not.toContain("twilight");
      expect(changes[2]!.patch).toBeUndefined();
      expect(changedLines([changes[2]!])).toBeUndefined();
      expect(changedLines(changes)).toEqual({ added: 4, removed: 2 });
    } finally {
      web.dispose();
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
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        {
          name: "workspace",
          watchId,
          workspaceId: await fixture.resolveWorkspaceId(root),
          paths: [path],
        },
      ],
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
      const changed = observeInvalidation(
        events,
        "watched change during sustained writes",
        (event) =>
          event.topic.name === "workspace" && event.topic.watchId === watchId ? event : undefined,
      );
      await expect(Promise.race([changed, churn])).resolves.toMatchObject({ changedPaths: [path] });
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
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        {
          name: "workspace",
          watchId,
          workspaceId: await fixture.resolveWorkspaceId(root),
          paths: [...paths, other],
        },
      ],
    });

    const pending = new Set<string>(paths);
    const changed = observeInvalidation(events, "both hard-linked paths changed", (event) => {
      if (event.topic.name !== "workspace" || event.topic.watchId !== watchId) return;
      for (const path of event.changedPaths ?? []) {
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
    const workspaceId = await fixture.resolveWorkspaceId(root);
    const subscribe = async (workspaceId: string) =>
      watchCatalog(fixture.client, {
        topics: [
          {
            name: "workspace",
            watchId,
            workspaceId,
            paths: [path],
          },
        ],
      });

    const { events } = await subscribe(workspaceId);
    await rename(root, original);
    await rename(replacement, root);
    const ending = within(events.next(), "replaced observation boundary");
    await expect(ending).rejects.toBeInstanceOf(RpcStreamError);
    await expect(ending).rejects.toMatchObject({
      data: { code: "path_forbidden", recovery: "reauthorize" },
      requestId: expect.any(String),
      reconnect: false,
    });
    await expect(ending).rejects.not.toHaveProperty("data.recorded");

    await expect(
      fixture.client.files.read({ workspaceId, path, mode: "text" }),
    ).rejects.toMatchObject({ data: { code: "path_forbidden" } });
    const next = await fixture.resolveWorkspaceId(root);
    expect(next).not.toBe(workspaceId);
    await expect(
      fixture.client.files.read({ workspaceId: next, path, mode: "text" }),
    ).resolves.toMatchObject({ text: "replacement\n" });
    const { events: reopened } = await subscribe(next);
    await writeFile(join(root, path), "current\n");
    await expect(
      observeInvalidation(reopened, "change after reopening", (event) =>
        event.topic.name === "workspace" && event.topic.watchId === watchId ? event : undefined,
      ),
    ).resolves.toMatchObject({ changedPaths: [path] });
  }, 30_000);

  it("observes an already open file on connection and keeps the mounted Session through file watch failure", async () => {
    const root = join(fixture.root, "web-catalog-root");
    const replacement = root + "-replacement";
    await mkdir(replacement);
    const path = "panel.txt";
    await mkdir(root);
    await writeFile(join(root, path), "initial");
    const workspaceId = await fixture.resolveWorkspaceId(root);
    const { card } = await fixture.client.sessions.create({
      workspaceId: fixture.workspaceId,
      title: "Still live",
    });
    const sessionId = asSessionId(card.session.id);
    const client = fixture.createRuntimeClient();
    const web = openWebSession(client, sessionId);
    const sidecar = createSidecarClient({ baseUrl: fixture.baseUrl });
    const read = (path: string) => ({
      queryKey: [WORKSPACE_READ_FILE_KEY, { cwd: root, workspaceId, path }],
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        client.files.read({ workspaceId, path, mode: "text" }, signal),
    });
    const observer = new QueryObserver(queryClient, read(path));
    const saved = Promise.withResolvers<void>();
    const unwatch = observer.subscribe(({ data }) => {
      if (data?.text === "saved") saved.resolve();
    });
    await observer.refetch({ throwOnError: true });
    const ready = Promise.withResolvers<void>();
    const recovered = Promise.withResolvers<void>();
    const renamed = Promise.withResolvers<void>();
    const modelChange = Promise.withResolvers<void>();
    const failures: unknown[] = [];
    web.connection.start(runtimeServiceInspector({ endpoint: fixture.baseUrl, client, sidecar }));
    const stop = startWorkspaceEventSubscription({
      stream: web.connection.stream,
      retireReadModels: () => retireWorkspaceReadModels(web.agent.access),
      subscribeReadTargets: (update) =>
        subscribeWorkspaceReadTargets(web.connection.capabilities, update),
      subscribeRuntime: (reads, signal) =>
        subscribeRuntimeWorkspaceEvents(() => client, reads, signal),
      handleEvent(event) {
        invalidateWorkspaceEvent(web.agent.access, event);
        if (event.workspaceIds?.includes(workspaceId)) ready.resolve();
        if (event.topics.includes("workspace") && event.topics.includes("sessions"))
          recovered.resolve();
        if (event.sessionIds?.includes(sessionId) && event.topics.includes("sessions"))
          renamed.resolve();
        if (event.topics.length === 1 && event.topics.includes("models")) modelChange.resolve();
      },
      invalidateAll: () => replaceWorkspaceReadModels(web.agent.access),
      reportWatchFailure: (error) => failures.push(error),
    });
    await web.connection.status.refresh();
    const generation = web.connection.stream.connectionGeneration();
    if (!generation) throw new Error("missing Runtime generation");
    const unregister = web.agent.dependencies.sharedMaterial.register<SessionView>(
      "title",
      (_, view) => view.info.card.session.title,
    );
    const unbind = bindAgentSession(
      web.agent.sessionDependencies(),
      () => client,
      sessionId,
      () => web.connection.stream.reportConnectionLoss(generation),
    );
    const entry = () => web.agent.dependencies.view.getSession(sessionId);
    try {
      await within(ready.promise, "file observation handover", 2000);
      await writeFile(join(root, path), "saved");
      await within(saved.promise, "the file opened before connection to update", 2000);
      await expect.poll(() => Boolean(entry()?.actions)).toBe(true);
      const original = entry()!.actions;
      await rename(root, root + "-retired");
      await rename(replacement, root);
      await within(recovered.promise, "catalog resync after directory withdrawal", 2000);
      expect(failures).toMatchObject([{ data: { code: "path_forbidden" } }]);
      observer.setOptions(read("other.txt"));
      await expect.poll(() => failures.length).toBe(2);
      expect(failures[1]).toMatchObject({ data: { code: "topic_invalid" } });
      await fixture.client.sessions.update({
        sessionId,
        version: card.session.version,
        title: "Still observing",
      });
      await within(renamed.promise, "another window's session rename", 2000);
      await expect.poll(() => entry()?.view.shared.title).toBe("Still observing");
      const role = await fixture.client.models.role({ role: "utility" });
      const next = await fixture.client.models.setRole({
        ...role,
        model: { provider: "openai-compatible", model: "e2e-model" },
      });
      try {
        await within(
          modelChange.promise,
          "model role invalidation on the recovered base catalog",
          2000,
        );
      } finally {
        await fixture.client.models.setRole({ ...role, version: next.version });
      }
      expect(entry()?.actions).toBe(original);
      expect(web.connection.stream.connectionGeneration()).toBe(generation);
    } finally {
      stop();
      unwatch();
      queryClient.removeQueries({ queryKey: [WORKSPACE_READ_FILE_KEY, { workspaceId }] });
      unbind();
      unregister();
      web.dispose();
      await client.close();
    }
  });

  it("observes a file through a retargeted intermediate symlink", async () => {
    const root = join(fixture.root, "workspace-link-chain");
    const selectors = join(root, "selectors");
    for (const directory of [
      join(root, "before", "nested"),
      join(root, "after", "nested"),
      join(root, "pending"),
      selectors,
    ]) {
      await mkdir(directory, { recursive: true });
    }
    await writeFile(join(root, "before", "nested", "data.txt"), "before\n");
    await writeFile(join(root, "after", "nested", "data.txt"), "after\n");
    await symlink("selectors/current", join(root, "view"), "dir");
    await symlink("../before", join(selectors, "current"), "dir");
    await symlink("../after", join(selectors, "next"), "dir");

    const path = "view/nested/data.txt";
    const watchId = "link-chain";
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        {
          name: "workspace",
          watchId,
          workspaceId: await fixture.resolveWorkspaceId(root),
          paths: [path],
        },
      ],
    });
    const change = () =>
      observeInvalidation(events, "change through a linked directory", (event) =>
        event.topic.name === "workspace" && event.topic.watchId === watchId ? event : undefined,
      );

    const retargeted = change();
    await rename(join(selectors, "next"), join(selectors, "current"));
    await expect(retargeted).resolves.toMatchObject({ changedPaths: [path] });
    await expect(
      fixture.client.files.read({
        workspaceId: await fixture.resolveWorkspaceId(root),
        path,
        mode: "text",
      }),
    ).resolves.toMatchObject({ text: "after\n" });

    const edited = change();
    await writeFile(join(root, "after", "nested", "data.txt"), "updated\n");
    await expect(edited).resolves.toMatchObject({ changedPaths: [path] });

    await symlink("../pending", join(selectors, "next"), "dir");
    const missing = change();
    await rename(join(selectors, "next"), join(selectors, "current"));
    await expect(missing).resolves.toMatchObject({ changedPaths: [path] });

    const appeared = change();
    await mkdir(join(root, "pending", "nested"));
    await writeFile(join(root, "pending", "nested", "data.txt"), "arrived\n");
    await expect(appeared).resolves.toMatchObject({ changedPaths: [path] });
    await expect(
      fixture.client.files.read({
        workspaceId: await fixture.resolveWorkspaceId(root),
        path,
        mode: "text",
      }),
    ).resolves.toMatchObject({ text: "arrived\n" });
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

    const reader = fixture.client.files;
    const query = {
      workspaceId: await fixture.resolveWorkspaceId(root),
      path: alias,
      mode: "text",
    } as const;
    const line = { ...query, firstLine: 2, lineCount: 1 };
    const originalWindow = await reader.read(line);
    expect(originalWindow).toMatchObject({
      version: expect.any(String),
      path: "notes.txt",
      sha256: createHash("sha256").update(original).digest("hex"),
      text: "quoted line",
      firstLine: 2,
      lastLine: 2,
      range: { start: "9", end: "20" },
    });
    const { version, ...withoutVersion } = originalWindow;
    const focus = { line: 2, before: 1 };
    await expect(reader.read({ ...query, version, focus, byteLimit: 11 })).resolves.toEqual(
      originalWindow,
    );
    await expect(reader.read({ ...query, path: "notes.txt", version })).resolves.toMatchObject({
      version,
      text: original,
    });
    const reference = {
      kind: "file",
      path: await realpath(file),
      sha256: originalWindow.sha256,
      startLine: 2,
      endLine: 2,
    } as const;
    const address = new URL(fileReferenceHref(reference));
    expect(readFileReference(address)).toMatchObject(reference);
    address.searchParams.delete("sha256");
    expect(readFileReference(address)).toBeUndefined();
    for (const [field, response] of [
      ["version", withoutVersion],
      ["path", { ...originalWindow, path: "" }],
      ["sha256", { ...originalWindow, sha256: "bad digest" }],
      ["lastLine", { ...originalWindow, lastLine: 0 }],
      ["file", { ...originalWindow, file: {} }],
    ] as const) {
      expect(validateMethodResult("files.read", response).map((v) => v.path)).toContain(
        `files.read.result.${field}`,
      );
    }
    await writeFile(file, updated);
    await expect(reader.read({ ...line, version })).rejects.toMatchObject({
      data: { code: "workspace_changed" },
    });
    await expect(reader.read(line)).resolves.toMatchObject({
      text: originalWindow.text,
      sha256: createHash("sha256").update(updated).digest("hex"),
    });
    await writeFile(file, "");
    await expect(reader.read(query)).resolves.toMatchObject({
      text: "",
      sha256: createHash("sha256").update("").digest("hex"),
      range: { start: "0", end: "0" },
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
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        {
          name: "workspace",
          watchId,
          workspaceId: await fixture.resolveWorkspaceId(workspaceRoot),
        },
      ],
    });

    await writeFile(join(workspaceRoot, "tracked.txt"), "after\n");
    await git("add", "packages/desktop/tracked.txt");

    const changed = await nextInvalidation(events, "workspace");
    expect(changed.topic).toMatchObject({ name: "workspace", watchId });
    const workspaceId = await fixture.resolveWorkspaceId(workspaceRoot);
    await expect(
      fixture.client.files.read({ workspaceId, path: "tracked.txt", mode: "text" }),
    ).resolves.toMatchObject({ text: "after\n" });
    const { changes } = fixture.client;
    const first = await changes.list({ workspaceId, mode: "all" });
    expect(first.items).toMatchObject([
      { path: "tracked.txt", kind: "modified", staged: true, unstaged: false },
    ]);
    await expect(changes.diff({ workspaceId, mode: "all", format: "rows" })).resolves.toMatchObject(
      {
        files: [
          {
            change: first.items[0],
            rows: [
              { kind: "hunk" },
              { kind: "deleted", text: "before" },
              { kind: "added", text: "after" },
            ],
          },
        ],
      },
    );

    await writeFile(join(workspaceRoot, "new-中文.txt"), "新🙂");
    const { revision } = first.comparison;
    await expect(
      changes.diff({ workspaceId, mode: "all", revision, format: "unified" }),
    ).rejects.toMatchObject({ data: { code: "workspace_changed" } });
    const listing = changes.list({ workspaceId, mode: "all", limit: 1 });
    const { next } = await listing;
    expect(next).toBeTruthy();
    const items = await listing.autoPagingToArray();
    expect(items).toMatchObject([
      {
        path: "new-中文.txt",
        kind: "untracked",
        addedLines: 1,
        deletedLines: 0,
        staged: false,
        unstaged: true,
      },
      {
        path: "tracked.txt",
        kind: "modified",
        addedLines: 1,
        deletedLines: 1,
        staged: true,
        unstaged: false,
      },
    ]);
    const visual = await readDiff(fixture.client, { workspaceId, mode: "all", format: "unified" });
    expect(visual.files.map((f) => f.change)).toEqual(items);
    expect(visual.files[0]?.text).toContain("+新🙂\n\\ No newline at end of file\n");
    expect([...parseVisualDiff(visual).patches.keys()]).toEqual(["new-中文.txt", "tracked.txt"]);
    const limited = await readDiff(fixture.client, {
      workspaceId,
      mode: "all",
      format: "unified",
      changeIds: [items[0]!.id],
    });
    expect(limited.files).toEqual(visual.files.slice(0, 1));
    await expect(
      changes.diff({
        workspaceId,
        mode: "all",
        format: "summary",
        changeIds: [first.items[0]!.id],
      }),
    ).rejects.toMatchObject({ data: { code: "change_invalid" } });
    await writeFile(join(workspaceRoot, "tracked.txt"), "later\n");
    await expect(changes.list({ workspaceId, mode: "all", cursor: next })).rejects.toMatchObject({
      data: { code: "workspace_changed" },
    });
    const staged = await changes.list({ workspaceId, mode: "staged" });
    expect(staged.items).toMatchObject([{ path: "tracked.txt", staged: true }]);
    const unstaged = await changes.list({ workspaceId, mode: "unstaged" });
    expect(unstaged.items).toMatchObject([
      { path: "new-中文.txt" },
      { path: "tracked.txt", unstaged: true },
    ]);
    for (const [mode, removed, added] of [
      ["staged", "before", "after"],
      ["unstaged", "after", "later"],
    ] as const) {
      const diff = await readDiff(fixture.client, { workspaceId, mode, format: "unified" });
      const patch = diff.files.find((file) => file.change.path === "tracked.txt")?.text;
      expect(patch).toContain(`-${removed}\n+${added}\n`);
    }
  }, 30_000);

  it("binds copied patches, viewed files and review comments to the actual Git comparison", async () => {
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

    const signal = new AbortController().signal;
    const workspaceId = await fixture.resolveWorkspaceId(path);
    const read = async () =>
      parseVisualDiff(await readVisualDiff(fixture.client, workspaceId, "all", signal));
    const accepted = await read();
    const { comparison } = accepted;
    const patch = async (...files: string[]) =>
      (await git("diff", "--no-color", "-M", "HEAD", "--", ...files)).stdout;
    const text = await patch("Notes.txt");
    const moved = await patch("Archive.txt", "Renamed.txt");
    expect(accepted.patch).toBe(text + moved);
    expect(accepted.files.map((file) => file.path).sort()).toEqual([
      "Image.bin",
      "Legacy.txt",
      "Notes.txt",
      "Renamed.txt",
    ]);

    const viewed = new Map([
      ["Notes.txt", { comparison, patch: text }],
      ["Renamed.txt", { comparison, patch: moved }],
    ]);
    expect(viewedPaths(accepted, viewed)).toEqual(new Set(["Notes.txt", "Renamed.txt"]));

    const comment = {
      ...commentSubject(accepted, "Notes.txt", { side: "before", start: 7, end: 7 }),
      id: "first",
      text: "Keep the old wording.",
    };
    // Lines the diff leaves out are not part of what the reader pointed at.
    expect(
      commentSubject(accepted, "Notes.txt", { side: "before", start: 7, end: 30 }).lines,
    ).toEqual({ side: "before", start: 7, end: 10 });
    expect(commentsText(path, [comment], accepted)).toBe(
      `Review comments on the uncommitted changes in ${path}\n\n` +
        "Notes.txt:7 (in the version before the change)\n> Before\nKeep the old wording.",
    );

    const last = {
      ...commentSubject(accepted, "Notes.txt", { side: "after", start: 24, end: 24 }),
      id: "last",
      text: "Say what changed.",
    };
    await writeFile(notes, `Above\n${edited}`);
    const shifted = await read();
    expect(viewedPaths(shifted, viewed)).toEqual(new Set(["Renamed.txt"]));
    expect(placeComment(shifted, last)).toEqual({
      path: "Notes.txt",
      lines: { side: "after", start: 25, end: 25 },
      outdated: false,
    });
    await writeFile(notes, "Different\n");
    const replaced = await read();
    expect(placeComment(replaced, last)).toEqual({ path: "Notes.txt", outdated: true });
    expect(commentsText(path, [last], replaced)).toContain(
      "Notes.txt:24 (these lines have changed since)\n> changed\nSay what changed.",
    );
    expect(viewedPaths(replaced, viewed)).toEqual(new Set(["Renamed.txt"]));
    await writeFile(notes, edited);
    await git("commit", "--quiet", "--allow-empty", "--only", "-m", "advance HEAD");
    const advanced = await read();
    expect(advanced.patch).toBe(accepted.patch);
    expect(viewedPaths(advanced, viewed)).toEqual(new Set());
  }, 30_000);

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
    const workspaceId = await fixture.resolveWorkspaceId(root);
    const allChanges = () => fixture.client.changes.list({ workspaceId, mode: "all" });
    const { events } = await watchCatalog(fixture.client, {
      topics: [{ name: "workspace", watchId, workspaceId: await fixture.resolveWorkspaceId(root) }],
    });
    const baseDiff = () => fixture.client.changes.list({ workspaceId, mode: "base" });
    const resync = (detail: string) =>
      observeInvalidation(events, detail, (event) =>
        event.topic.name === "workspace" &&
        event.topic.watchId === watchId &&
        !event.changedPaths?.length
          ? event
          : undefined,
      );
    await expect(baseDiff()).resolves.toMatchObject({ comparison: { baseCommit: base } });

    await git("update-ref", currentBase, head);
    await resync("advance of the selected Git base");
    await expect(baseDiff()).resolves.toMatchObject({ comparison: { baseCommit: head } });
    await git("symbolic-ref", baseAlias, otherBase);
    await resync("retarget of the intermediate Git base reference");
    await expect(baseDiff()).resolves.toMatchObject({ comparison: { baseCommit: base } });
    await git("update-ref", otherBase, head);
    await resync("advance of the newly selected Git base");
    await expect(baseDiff()).resolves.toMatchObject({ comparison: { baseCommit: head } });

    await git("update-ref", currentBase, base);
    await git("symbolic-ref", "refs/remotes/origin/HEAD", currentBase);
    await resync("retarget of the default Git reference");
    await expect(baseDiff()).resolves.toMatchObject({ comparison: { baseCommit: base } });

    await git("symbolic-ref", headAlias, otherHead);
    await resync("retarget of the intermediate Git HEAD reference");
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: base } });
    await git("update-ref", otherHead, head);
    await resync("advance of the newly selected Git HEAD");
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: head } });
  }, 30_000);

  it("tracks Git availability when the repository changes after subscribing", async () => {
    const root = join(fixture.root, "workspace-git-availability");
    const selected = join(root, "packages", "desktop");
    await mkdir(selected, { recursive: true });
    const git = gitIn(root);
    const workspaceId = await fixture.resolveWorkspaceId(selected);
    const allChanges = () => fixture.client.changes.list({ workspaceId, mode: "all" });
    await expect(allChanges()).rejects.toBeInstanceOf(RpcError);

    const watchId = "git-availability";
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        { name: "workspace", watchId, workspaceId: await fixture.resolveWorkspaceId(selected) },
      ],
    });
    const resync = () =>
      observeInvalidation(events, "Git availability change", (event) =>
        event.topic.name === "workspace" &&
        event.topic.watchId === watchId &&
        !event.changedPaths?.length
          ? event
          : undefined,
      );

    await git("init", "--quiet", "--template=", "--initial-branch=main");
    await expect(allChanges()).resolves.toMatchObject({ comparison: { before: "empty" } });
    await resync();
    await writeFile(join(selected, "tracked.txt"), "tracked\n");
    await git("add", "--", "packages/desktop/tracked.txt");
    await git("commit", "--quiet", "-m", "first commit");
    const head = (await git("rev-parse", "HEAD")).stdout.trim();
    await resync();
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: head } });

    const metadata = join(root, ".git");
    const retained = join(fixture.root, "workspace-git-availability-metadata");
    await rename(metadata, retained);
    await resync();
    await expect(allChanges()).rejects.toBeInstanceOf(RpcError);
    await rename(retained, metadata);
    await resync();
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: head } });

    await gitIn(selected)("init", "--quiet", "--template=", "--initial-branch=main");
    await resync();
    await expect(allChanges()).resolves.toMatchObject({ comparison: { before: "empty" } });
    await rename(join(selected, ".git"), join(fixture.root, "workspace-nested-git-metadata"));
    await resync();
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: head } });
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
    const workspaceId = await fixture.resolveWorkspaceId(selected);
    const allChanges = () => fixture.client.changes.list({ workspaceId, mode: "all" });
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        { name: "workspace", watchId, workspaceId: await fixture.resolveWorkspaceId(selected) },
      ],
    });
    const resync = () =>
      observeInvalidation(events, "Git locator change", (event) =>
        event.topic.name === "workspace" &&
        event.topic.watchId === watchId &&
        !event.changedPaths?.length
          ? event
          : undefined,
      );
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: initial } });

    const linkedGit = gitIn(linked);
    await linkedGit("commit", "--quiet", "--allow-empty", "-m", "advance the linked worktree");
    const head = (await linkedGit("rev-parse", "HEAD")).stdout.trim();
    await resync();
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: head } });

    const retained = join(fixture.root, "workspace-linked-gitfile");
    expect((await stat(gitFile)).isFile()).toBe(true);
    await rename(gitFile, retained);
    await expect(allChanges()).rejects.toBeInstanceOf(RpcError);
    await resync();

    await rename(retained, gitFile);
    await resync();
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: head } });

    await writeFile(locator, `gitdir: ${join(root, ".git")}\n`);
    await resync();
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: initial } });
  }, 30_000);

  it("reads and watches a primary checkout with a separate Git directory", async () => {
    const root = join(fixture.root, "workspace-separate-checkout");
    const nested = join(root, "nested");
    const metadata = join(fixture.root, "workspace-separate-metadata");
    await mkdir(nested, { recursive: true });
    const git = gitIn(root);
    await git(
      "init",
      "--quiet",
      "--template=",
      "--initial-branch=main",
      "--separate-git-dir",
      metadata,
    );
    await git("commit", "--quiet", "--allow-empty", "-m", "initial commit");
    const initial = (await git("rev-parse", "HEAD")).stdout.trim();
    const workspaceId = await fixture.resolveWorkspaceId(root);
    const allChanges = () => fixture.client.changes.list({ workspaceId, mode: "all" });
    await expect(fixture.client.workspaces.checkout({ workspaceId })).resolves.toMatchObject({
      workspaceId,
      head: initial,
      branch: "main",
      linked: false,
    });

    const watchId = "git-separate-metadata";
    const nestedWatchId = "git-separate-nested";
    const { events } = await watchCatalog(fixture.client, {
      topics: [
        { name: "workspace", watchId, workspaceId: await fixture.resolveWorkspaceId(root) },
        {
          name: "workspace",
          watchId: nestedWatchId,
          workspaceId: await fixture.resolveWorkspaceId(nested),
        },
      ],
    });
    await git("commit", "--quiet", "--allow-empty", "-m", "advance the separate Git directory");
    const head = (await git("rev-parse", "HEAD")).stdout.trim();
    const pending = new Set([watchId, nestedWatchId]);
    await observeInvalidation(
      events,
      "advance for both views of the separate Git directory",
      (event) => {
        if (event.topic.name !== "workspace" || !event.topic.watchId || event.changedPaths?.length)
          return;
        pending.delete(event.topic.watchId);
        return pending.size === 0 ? event : undefined;
      },
    );
    await expect(allChanges()).resolves.toMatchObject({ comparison: { head: head } });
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

    const workspaceId = await fixture.resolveWorkspaceId(workspaceRoot);
    const read = (mode: "all" | "base") =>
      readVisualDiff(fixture.client, workspaceId, mode, new AbortController().signal);
    await expect(read("base")).rejects.toMatchObject({
      data: {
        code: "vcs_unavailable",
        message: "git could not find a base commit for this comparison",
      },
    });
    const files = [
      {
        text: expect.stringContaining("-before\n+after\n"),
        change: { path: file, kind: "modified", addedLines: 1, deletedLines: 1 },
      },
    ];
    await expect(read("all")).resolves.toMatchObject({
      comparison: { before: "head", head: commit },
      files,
    });
    await git("branch", "main", commit);
    await expect(read("base")).resolves.toMatchObject({
      comparison: { before: "mergeBase", baseCommit: commit },
      files,
    });
  }, 30_000);

  it("settles an out-of-range file read on the first Runtime rejection", async () => {
    const path = "rejected-range.txt";
    await writeFile(join(fixture.root, path), "first line");
    const workspaceId = await fixture.resolveWorkspaceId(fixture.root);
    const request = { path, mode: "text", workspaceId, firstLine: 2, lineCount: 1 } as const;
    const queryKey = [WORKSPACE_READ_FILE_KEY, { cwd: fixture.root, ...request }] as const;
    let attempts = 0;
    try {
      await expect(
        queryClient.fetchQuery({
          queryKey,
          queryFn: ({ signal }) => {
            attempts += 1;
            return fixture.client.files.read(request, signal);
          },
        }),
      ).rejects.toSatisfy(
        (error: unknown) => error instanceof RpcError && error.data.code === "invalid_params",
      );
      expect(attempts).toBe(1);
    } finally {
      queryClient.removeQueries({ queryKey, exact: true });
    }
  });

  it("returns the original hook trust receipt without granting trust to changed files", async () => {
    const root = join(fixture.root, "workspace-hook-trust-receipt");
    const hooks = join(root, ".flame", "hooks.json");
    await mkdir(join(root, ".flame"), { recursive: true });
    await gitIn(root)("init", "--quiet", "--template=");
    const writeHooks = (inject: string) =>
      writeFile(hooks, JSON.stringify({ hooks: [{ event: "SessionStart", inject }] }));
    await writeHooks("First version");
    const workspaceId = await fixture.resolveWorkspaceId(root);
    const read = () => fixture.client.hooks.list({ workspaceId });
    const initial = await read();
    const loss = faultUnaryResponse("hooks.setTrust", "afterCommit");
    const client = fixture.createRuntimeClient(loss.fetch);
    try {
      const command = client.hooks.setTrust({
        workspaceId,
        version: initial.version,
        trusted: true,
      });
      await expect(command).rejects.toSatisfy(mutationSettlementIsUnknown);
      const granted = await read();
      expect(granted.trusted).toBe(true);
      await writeHooks("Second version");
      const changed = await read();
      expect(changed.trusted).toBe(false);
      expect(changed.version).not.toBe(granted.version);
      await expect(command.retry()).resolves.toEqual(granted);
      expect(loss.attempts()).toBe(1);
      expect(loss.lookups()).toEqual([command.idempotencyKey]);
      await expect(read()).resolves.toEqual(changed);
    } finally {
      await client.close();
    }
  }, 30_000);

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
      writeFile(join(repositoryRoot, "packages", "outside.txt"), "outside\n"),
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

    const resolved = await fixture.client.workspaces.resolve({
      kind: "hostPath",
      path: workspaceRoot,
    });
    const canonicalWorkspaceRoot = await realpath(workspaceRoot);
    expect(resolved).toMatchObject({
      root: { hostPath: canonicalWorkspaceRoot },
      repositoryId: expect.any(String),
      state: "ready",
    });
    const canonicalRepository = await realpath(repositoryRoot);
    const repository = await fixture.client.workspaces.resolve({
      kind: "hostPath",
      path: canonicalRepository,
    });
    expect(resolved.repositoryId).toEqual(repository.repositoryId);

    const files = fixture.client.files;
    const workspaceId = resolved.id;
    await expect(
      files.read({ workspaceId, path: "alpha.txt", mode: "text", firstLine: 1, lineCount: 2 }),
    ).resolves.toMatchObject({ text: "first\nworkspace-side-api-marker", firstLine: 1 });
    const searched = files.search({
      workspaceId,
      query: "workspace-side-api-marker",
      in: "content",
      limit: 1,
    });
    await expect(searched).resolves.toMatchObject({
      partial: true,
      remainingPaths: 1,
      items: [{ path: "alpha.txt", span: { startLine: 2 } }],
    });
    const listing = { workspaceId, directory: "", recursive: true, limit: 1 };
    const listed = await files.list(listing).autoPagingToArray();
    expect(listed).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ path: "alpha.txt", kind: "file" }),
        expect.objectContaining({ path: "nested/bravo.txt", kind: "file" }),
      ]),
    );
    expect(listed.some((entry) => entry.path === "ignored.log")).toBe(false);
    await expect(files.list({ ...listing, nameQuery: "rav" })).resolves.toMatchObject({
      items: [{ path: "nested/bravo.txt", kind: "file" }],
    });
    const includingIgnored = await files
      .list({ ...listing, includeIgnored: true })
      .autoPagingToArray();
    expect(includingIgnored).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ path: "ignored.log", kind: "file", ignored: true }),
      ]),
    );
    // A plain workspace cannot depend on Git's diagnosis of broken repository metadata.
    const plainRoot = join(fixture.suiteRoot, "workspace-side-api-plain");
    await mkdir(join(plainRoot, "empty"), { recursive: true });
    await writeFile(join(plainRoot, "visible.txt"), "visible\n");
    const plain = { workspaceId: await fixture.resolveWorkspaceId(plainRoot), directory: "" };
    const plainListing = await files.list(plain);
    expect(plainListing.items.toSorted((a, b) => a.path.localeCompare(b.path))).toMatchObject([
      { path: "empty", kind: "directory" },
      { path: "visible.txt", kind: "file" },
    ]);
    await writeFile(join(plainRoot, ".git"), "gitdir: ../not-a-repository\n");
    const plainIncludingIgnored = await files.list({ ...plain, includeIgnored: true });
    expect(plainIncludingIgnored.items.toSorted((a, b) => a.path.localeCompare(b.path))).toEqual(
      plainListing.items.toSorted((a, b) => a.path.localeCompare(b.path)),
    );
    expect(plainIncludingIgnored.items.some((entry) => entry.path === ".git")).toBe(false);
    await expect(files.list({ ...plain, recursive: true })).resolves.toMatchObject({
      items: [{ path: "visible.txt", kind: "file" }],
    });
    await expect(
      files.search({ workspaceId: plain.workspaceId, query: "visible", in: "content" }),
    ).resolves.toMatchObject({ items: [{ path: "visible.txt" }] });
    const outsidePlainRoot = join(fixture.suiteRoot, "workspace-side-api-outside");
    await mkdir(outsidePlainRoot);
    await writeFile(join(outsidePlainRoot, "secret.txt"), "secret\n");
    await symlink(outsidePlainRoot, join(plainRoot, "escape"), "dir");
    await expect(files.list({ ...plain, directory: "escape" })).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "path_forbidden",
    );
    await expect(
      files.read({ workspaceId, path: "../outside.txt", mode: "text" }),
    ).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "path_forbidden",
    );

    const untrusted = await fixture.client.hooks.list({ workspaceId });
    expect(untrusted).toMatchObject({
      root: { id: repository.root.id, hostPath: canonicalRepository },
      trusted: false,
    });
    expect(untrusted.items).toEqual([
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
    const { events: hookEvents } = await watchCatalog(fixture.client, {
      topics: [{ name: "hooks", workspaceId: await fixture.resolveWorkspaceId(workspaceRoot) }],
    });
    const trusted = await fixture.client.hooks.setTrust({
      workspaceId,
      version: untrusted.version,
      trusted: true,
    });
    await expect(nextInvalidation(hookEvents, "hooks")).resolves.toMatchObject({
      topic: { name: "hooks" },
    });
    await expect(fixture.client.hooks.list({ workspaceId })).resolves.toMatchObject({
      root: { id: repository.root.id, hostPath: canonicalRepository },
      trusted: true,
      items: [
        expect.objectContaining({ scope: "global", active: true }),
        expect.objectContaining({ scope: "repository", active: true }),
      ],
    });
    const revoked = await fixture.client.hooks.setTrust({
      workspaceId,
      version: trusted.version,
      trusted: false,
    });
    await expect(nextInvalidation(hookEvents, "hooks")).resolves.toMatchObject({
      topic: { name: "hooks" },
    });
    await expect(fixture.client.hooks.list({ workspaceId })).resolves.toMatchObject({
      trusted: false,
    });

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
      await expect(nextInvalidation(hookEvents, "hooks")).resolves.toMatchObject({
        topic: { name: "hooks" },
      });
      await expect(fixture.client.hooks.list({ workspaceId })).resolves.toMatchObject({
        items: expect.arrayContaining([
          expect.objectContaining({ scope: change.scope, inject: change.marker }),
        ]),
      });
    }
    await expect(
      fixture.client.hooks.setTrust({ workspaceId, version: revoked.version, trusted: true }),
    ).rejects.toMatchObject({ data: { code: "workspace_changed" } });
    await expect(fixture.client.hooks.list({ workspaceId })).resolves.toMatchObject({
      trusted: false,
    });
  }, 30_000);
});
