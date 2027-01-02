import { MemoryMutationStorage } from "./mutationStorage";
import { installTestPackage, uploadTestPackage } from "./transfer";
import {
  installedBackendsSettled,
  observeInvalidation,
  watchCatalog,
  catalogBeforeSessionChange,
  nextInvalidation,
  processStartupMilliseconds,
  within,
  sessionKey,
  runKey,
  awaitRun,
} from "./observation";

import { readComponentModule, openComponentRealm } from "./componentRealm";
import { chmod, cp, readFile, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { beforeEach, describe, expect, it, onTestFinished } from "vitest";
import { observeRuntimeSnapshot } from "@flame/component-sdk";
import { readInstalledViewReference } from "@flame/component-sdk/view-reference";
import { createWorkspace } from "@/features/workspace/adapters/workspace";
import { createBrowserHost } from "@/platform/browserHost";
import { createMemoryNavigator } from "@/test/memoryNavigator";
import { hostModuleProfile } from "@flame/component-sdk/runtime-profile";
import { Lifetime } from "@frame/sdk";
import {
  MutationJournalOwnershipError,
  RpcStreamError,
  asSessionId,
  createFlameClient,
  createHttpTransport,
  mutationSettlementIsUnknown,
  type PluginCommandChange,
  type PluginRecoveryResolution,
} from "@flame/runtime-client";
import {
  HTTP_HEADERS,
  type PluginInstallation,
  type RealmOpened,
  type TopicName,
  type Use,
  type PackageSource,
} from "@flame/runtime-client/wire";
import { trackComponentWork } from "@/features/plugins/adapters/componentLifetime";
import { RecordedContents } from "@/features/agent/adapters/runtimeContent";
import { runtimeSessionMaterial } from "@/features/agent/adapters/runtimeSessionMaterial";
import { createAgentSharedMaterial } from "@/features/agent/application/session/sharedMaterial";
import { projectAgentSessionSnapshot } from "@/features/agent/application/session/sessionSnapshot";
import { METHODS } from "../../../../../plugins/deliverables/contracts/methods";
import {
  DELIVERABLES_VIEW,
  encodeTarget,
} from "../../../../../plugins/deliverables/component/targets";
import { METHODS as REPORTS } from "../../../../../plugins/usagereports/contracts/methods";
import { bindDeliverableOperations } from "../../../../../plugins/deliverables/component/operations";
import type { Revision } from "../../../../../plugins/deliverables/component/types";
import { faultUnaryResponse } from "./transportFaults";
import {
  operationBinding,
  packageScopedId,
  installationTarget,
  releaseID,
} from "@/features/plugins/application/packages";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: selection changes", () => {
  const fixture = useRuntimeFixture({
    packages: ["skills", "hooks", "feedback", "providers", "goals", "plans", "code-mode"],
  });

  beforeEach(() => installedBackendsSettled(fixture.client));

  it.each([
    [
      "flame.skills.v1",
      ["bindings", "skills", "tools"],
      ["list_skills", "load_skill", "read_skill_resource", "propose_skill", "search_tools"],
    ],
    ["flame.goal-workflow.v2", ["bindings", "tools"], ["create_goal"]],
    [
      "flame.plan-workflow.v1",
      ["bindings", "tools"],
      ["enter_plan_mode", "exit_plan_mode", "set_plan"],
    ],
    ["flame.code-mode.v2", ["bindings", "tools"], ["run_script"]],
    ["flame.hooks.v1", ["bindings", "hooks"], []],
    ["flame.feedback.v2", ["bindings"], []],
    ["flame.model-provider.v1/anthropic", ["bindings", "models"], []],
  ] as const)(
    "publishes only changed catalogs for %s, including replay and same-value writes",
    async (role, expected, removed: readonly string[]) => {
      const { bindings, sessions, tools } = fixture.client;
      const published = async () =>
        (await tools.list({ workspaceId: fixture.workspaceId }).autoPagingToArray()).map(
          (entry) => entry.name,
        );
      const before = await published();
      expect(before).toEqual(expect.arrayContaining([...removed]));
      const [initial] = await bindings.roles({ role }).autoPagingToArray();
      if (!initial?.resolved) throw new Error("missing selected role " + role);
      const { card } = await sessions.create({ workspaceId: fixture.workspaceId });
      const names: TopicName[] = [
        "bindings",
        "plugins",
        "components",
        "models",
        "settings",
        "tools",
        "policy",
        "skills",
        "hooks",
        "feedback",
        "trajectory",
        "sessions",
      ];
      const { events, close } = await watchCatalog(fixture.client, {
        topics: names.map((name) => ({ name })),
      });
      const input = { role, version: initial.version, selected: null };
      const command = bindings.choose(input);
      const cleared = await command;
      try {
        const replay = await fixture.postRPC("bindings.choose", input, {
          commandKey: command.idempotencyKey,
        });
        expect(await replay.json()).toMatchObject({ result: { state: "done" } });
        await expect(bindings.choose({ ...input, version: cleared.version })).resolves.toEqual(
          cleared,
        );
        await sessions.setFavorite({
          sessionId: card.session.id,
          version: card.preferences.version,
          favorite: true,
        });
        const observed = await catalogBeforeSessionChange(events, card.session.id);
        expect(observed.toSorted()).toEqual(expected.toSorted());
        expect(await published()).toEqual(before.filter((name) => !removed.includes(name)));
      } finally {
        await close();
        await bindings.choose({ role, version: cleared.version, selected: initial.resolved });
      }
    },
  );

  it("reports the provider catalog once its failed backend is restarted", async () => {
    const { client } = fixture;
    const profile = async () =>
      (await client.providers.list({ provider: "openai-compatible" })).items[0]?.profile ?? null;
    expect(await profile()).not.toBeNull();
    const installed = await fixture.packageNamed("flame.providers");
    const directory = join(fixture.runtimeStore, "plugins", "data", installed.id);
    const { mode } = await stat(directory);

    const backends = await watchCatalog(client, { topics: [{ name: "backends" }] });
    const disabled = await client.plugins.setEnabled({
      ...installationTarget(installed),
      enabled: false,
    });
    await chmod(directory, 0);
    try {
      await client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
      await observeInvalidation(
        backends.events,
        "failed backend",
        async () => {
          const statuses = await client.backends.list().autoPagingToArray();
          return statuses.find(
            ({ installationId, state }) => installationId === installed.id && state === "failed",
          );
        },
        processStartupMilliseconds,
      );
      expect(await profile()).toBeNull();
      const models = await watchCatalog(client, { topics: [{ name: "models" }] });
      await chmod(directory, mode);
      await client.backends.restart({ installationId: installed.id });
      await observeInvalidation(
        models.events,
        "provider catalog",
        async () => (await profile()) ?? undefined,
        processStartupMilliseconds,
      );
    } finally {
      await chmod(directory, mode);
    }
  }, 30_000);
});

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: installed contributions", () => {
  const fixture = useRuntimeFixture({
    packages: ["knowledgebase", "deliverables", "providers"],
  });

  it("only shares Deliverables selections that reopen intact without the sender's Session", async () => {
    const installed = await fixture.packageNamed("flame.deliverables");
    const view = packageScopedId(installed.id, DELIVERABLES_VIEW);
    const page = new URL("/workbench/", fixture.baseUrl);
    const workspace = createWorkspace(
      createMemoryNavigator({ session: "reader" }, page.href),
      createBrowserHost(),
      () => false,
    );
    onTestFinished(workspace.dispose);
    const navigation = workspace.access.navigation;
    const selection = (object: string) =>
      encodeTarget({ document: "a".repeat(64), revision: "b".repeat(64), object });
    const target = selection("表格 & notes!A1:C4");
    const href = navigation.viewReference(view, target);
    if (!href) throw new Error("the selection has no share link");
    const link = new URL(href);
    expect(link.searchParams.has("session")).toBe(false);
    expect(readInstalledViewReference(link, page)).toEqual({ view, target });
    expect(navigation.viewReference(view, selection("文".repeat(250)))).toBeUndefined();
  });

  it("locates a document review in the publishing Session even after a fork", async () => {
    const { client, workspaceId } = fixture;
    const installed = await fixture.packageNamed("flame.deliverables");
    const component = installed.release.components.find(({ id }) => id === "deliverables")!;
    const { identity: tool } = await fixture.awaitTool(
      { installationId: installed.id },
      "deliverables_create",
    );
    await client.rules.put({
      spec: { tool, scope: "global", subject: { kind: "all" }, decision: "allow" },
    });
    const started = await client.runs.start({
      target: { kind: "new", opening: { workspaceId } },
      input: [{ kind: "text", text: "E2E_PUBLISH_DOCUMENT" }],
    });
    const run = await awaitRun(client, started);
    expect(run.outcome?.kind).toBe("completed");
    const { items } = await client.items.results({ ...runKey(started), tool });
    expect(items).toHaveLength(1);

    const lifetime = new Lifetime("document review");
    onTestFinished(async () => {
      expect(await lifetime.close()).toMatchObject({ status: "released", failures: [] });
    });
    const view = bindDeliverableOperations({
      binding: operationBinding(installed, component),
      runtime: client,
      signal: lifetime.signal,
      track: (operation) => trackComponentWork(lifetime, lifetime.signal, operation),
    });
    const list = async () => (await view.query(METHODS.list, { limit: 10 })).entries;
    const document = (await list()).find((entry) => entry.headCall);
    if (!document?.headCall) throw new Error("Missing Tool call for the published document");
    const { invocationId } = document.headCall;
    const { revision } = await view.query(METHODS.read, { id: document.id });
    expect(revision).toMatchObject({
      id: document.head,
      operation: "create",
      author: { origin: "model", invocationId },
    });
    await client.history.fork(
      await client.history.preview({
        ...sessionKey(started),
        kind: "fork",
        destination: { workspaceId, title: "Separate copy" },
        boundary: { position: "through", runId: started.runId },
      }),
    );
    const origins = async () =>
      (await client.items.resultOrigins({ invocationIds: [invocationId] })).origins;
    expect(await origins()).toEqual({
      [invocationId]: { ...sessionKey(started), itemId: items[0]!.itemId, tool },
    });
    await client.sessions.delete(await fixture.deletionTarget(asSessionId(started.sessionId)));
    expect(await origins()).toEqual({});

    const edited = await view.command(METHODS.edit, {
      id: document.id,
      expectedRevision: document.head,
      operationsJSON: JSON.stringify({
        operations: [{ type: "appendParagraph", text: "Revised by hand" }],
      }),
    });
    expect(edited.author.origin).toBe("human");
    const current = (await list()).find((entry) => entry.id === document.id);
    expect(current?.head).toBe(edited.id);
    expect(current?.headCall).toBeUndefined();
  }, 30_000);

  it("reports a provider refusal with the same source and outcome on delivery and lookup", async () => {
    const installed = await fixture.packageNamed("flame.deliverables");
    if (!installed?.enabled) throw new Error("the distribution did not enable Deliverables");
    const component = installed.release.components.find(({ id }) => id === "deliverables")!;
    let reply: unknown;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "plugins.call") {
        reply = await response.clone().json();
      }
      return response;
    });
    const lifetime = new Lifetime("deliverables");
    try {
      const view = bindDeliverableOperations({
        binding: operationBinding(installed, component),
        runtime: client,
        signal: lifetime.signal,
        track: (operation) => trackComponentWork(lifetime, lifetime.signal, operation),
      });
      const command = view.command(METHODS.copy, {
        id: "0".repeat(64),
        revision: "1".repeat(64),
        title: "missing revision",
      });
      await expect(command).rejects.toMatchObject({ code: "revision_not_found" });
      const evidence = await client.commands.get({ key: command.idempotencyKey });
      expect(evidence).toMatchObject({
        state: "accepted",
        outcome: "failed",
        body: { state: "included" },
        decision: {
          state: "failed",
          failure: { code: "plugin_refused", plugin: { code: "revision_not_found" } },
        },
        receipt: {
          operation: METHODS.copy,
          source: { installationId: installed.id, release: installed.selected.digest },
        },
      });
      expect(reply).toMatchObject({
        result: {
          state: "failed",
          receipt: evidence.receipt,
          failure: {
            code: "plugin_refused",
            recovery: "review",
            plugin: {
              source: evidence.receipt?.source,
              operation: METHODS.copy,
              code: "revision_not_found",
            },
          },
        },
      });
      expect(reply).not.toHaveProperty("result.value");
      expect(client.plugins.commands()).toEqual([]);
    } finally {
      await lifetime.close();
      await client.close();
    }
  }, 30_000);

  it("delivers the committed revision to the original matching view after recovery", async () => {
    const installed = await fixture.packageNamed("flame.deliverables");
    if (!installed?.enabled) throw new Error("the distribution did not enable Deliverables");
    const component = installed.release.components.find(({ id }) => id === "deliverables")!;

    const fault = faultUnaryResponse("plugins.call", "afterCommit");
    let disconnected = true;
    const client = fixture.createRuntimeClient((url, init) => {
      if (!disconnected) return fetch(url, init);
      if (fault.attempts() !== 0) throw new Error("the reply remains unavailable");
      return fault.fetch(url, init);
    });
    const lifetime = new Lifetime("deliverables");
    const settlements: PluginRecoveryResolution<Revision>[] = [];
    const unrelated: unknown[] = [];
    const announcements: PluginCommandChange[] = [];
    const stop = client.plugins.subscribeCommands((change) => {
      if (change.type === "resolved") announcements.push(change);
    });
    try {
      const view = bindDeliverableOperations({
        binding: operationBinding(installed, component),
        runtime: client,
        signal: lifetime.signal,
        track: (operation) => trackComponentWork(lifetime, lifetime.signal, operation),
      });
      const title = "Receipt belongs to the original Deliverables view";
      const command = view.command(METHODS.create, {
        title,
        format: "docx",
        contentJSON: JSON.stringify({
          title,
          blocks: [{ type: "paragraph", runs: [{ text: "Committed once" }] }],
        }),
        provenance: { sources: [], assumptions: [], units: "", reproduction: "" },
      });
      const id = command.idempotencyKey;
      view.observeRecovery(METHODS.create, id, (resolution) => settlements.push(resolution));
      view.observeRecovery(METHODS.copy, id, (resolution) => unrelated.push(resolution));
      await expect(command).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(settlements).toEqual([]);
      disconnected = false;
      const original = client.plugins
        .commands()
        .find(({ idempotencyKey }) => idempotencyKey === id);
      if (original?.state !== "recoverable") {
        throw new Error("the original create was not retained");
      }

      // The caller can edit its display copy without rebinding the pending command.
      original.binding.operation = METHODS.copy;
      original.binding.source.installationId = "another-installation";
      const decoderFailure = new Error("the recovering caller cannot read the result");
      await expect(
        original.recover(() => {
          throw decoderFailure;
        }),
      ).rejects.toBe(decoderFailure);
      const [resolution] = settlements;
      expect(settlements).toHaveLength(1);
      if (resolution?.type !== "confirmed") {
        throw new Error("the originating view did not receive confirmation");
      }
      const retained = await view.query(METHODS.list, { limit: 10 });
      const documents = retained.entries.filter((entry) => entry.title === title);
      expect(documents).toMatchObject([
        { id: resolution.output.documentId, head: resolution.output.id },
      ]);
      expect(client.plugins.commands()).toEqual([]);
      expect(unrelated).toEqual([]);
      expect(announcements).toEqual([
        { type: "resolved", idempotencyKey: id, resolution: { type: "confirmed" } },
      ]);
    } finally {
      stop();
      const outcome = await lifetime.close();
      await client.close();
      expect(outcome).toMatchObject({ status: "released", failures: [] });
    }
  }, 30_000);

  it("resolves an exact dependency source and distinguishes optional absence from a stale owner", async () => {
    const reader = await fixture.packageNamed("flame.knowledgebase");
    const provider = await fixture.packageNamed("flame.deliverables");
    const source = (installation: typeof reader, contribution: string) =>
      installation.release.contributions.find((entry) => entry.id === contribution)!.source;
    const owner = source(reader, "knowledgebase-operations");
    const release = await fixture.client.plugins.release({
      installationId: reader.id,
      release: owner.release,
    });
    expect(release.summary.digest).toBe(owner.release);
    expect(release.contributions).toEqual(reader.release.contributions);
    await expect(
      fixture.client.plugins.release({ installationId: provider.id, release: owner.release }),
    ).rejects.toMatchObject({ data: { code: "release_unavailable" } });
    const inspect = () => fixture.client.bindings.resolve({ kind: "requirements", owner });
    const first = await inspect();
    expect(first.ready).toBe(true);
    expect(first.requirements).toEqual([
      {
        id: "research-artifacts",
        state: "satisfied",
        bindings: [source(provider, "research-artifact")],
      },
    ]);
    await expect(
      fixture.client.bindings.resolve({
        kind: "requirements",
        owner: { ...owner, contractDigest: provider.selected.digest },
      }),
    ).rejects.toMatchObject({ data: { code: "source_changed" } });
    const disabled = await fixture.client.plugins.setEnabled({
      ...installationTarget(provider),
      enabled: false,
    });
    try {
      const empty = await inspect();
      expect(empty.ready).toBe(true);
      expect(empty.requirements).toEqual([
        { id: "research-artifacts", state: "optionalEmpty", bindings: [] },
      ]);
      expect(empty.version).not.toBe(first.version);
    } finally {
      await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
  });
});

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: plugins", () => {
  const fixture = useRuntimeFixture({ packages: "all" });

  function reopenHost(storage: MemoryMutationStorage) {
    return createFlameClient(
      createHttpTransport({ baseUrl: fixture.baseUrl, localToken: fixture.localToken }),
      { capabilities: () => fixture.discovery, mutationStorage: storage },
    );
  }

  it("keeps the original capture and intersects resource grants through a composed export", async () => {
    const asset = async (name: string, componentId: string) => {
      const installed = await fixture.packageNamed(name);
      const component = installed.release.components.find((entry) => entry.id === componentId);
      if (!component) throw new Error("Missing component " + componentId);
      return { ...releaseID(installed), componentId, path: component.entry };
    };
    const target = { scope: "workspace", workspaceId: fixture.workspaceId } as const;
    const diagnostics = await asset("flame.diagnostics", "diagnostics");
    const files = await asset("flame.file-browser", "files");
    const panel = await openComponentRealm(
      fixture,
      await asset("flame.task-worktrees", "tasks"),
      target,
    );
    try {
      const child = await panel.acquireChild(panel.use, diagnostics, {
        scope: "installation",
        installationId: diagnostics.installationId,
      });
      try {
        expect(child.context).toEqual(target);
        expect(child.access.runtime).toHaveProperty("tasks.list");
        expect(child.access.runtime).not.toHaveProperty("files");
        const leaf = await panel.acquireChild(child.use, files, target);
        try {
          expect(leaf.context).toEqual(target);
          expect(leaf.access.runtime).not.toHaveProperty("files");
          expect(leaf.access.runtime).not.toHaveProperty("tasks");
          const { methods } = await leaf.client.runtime.describe();
          expect(methods).not.toContain("files.list");
          expect(methods).not.toContain("tasks.list");
          await expect(leaf.client.tasks.list({})).rejects.toMatchObject({
            data: { code: "audience_forbidden" },
          });
        } finally {
          await leaf.close();
        }
      } finally {
        await child.close();
      }
    } finally {
      await panel.close();
    }
  });

  it("revalidates catalog membership, projection and operations when a package is disabled", async () => {
    const { plugins } = fixture.client;
    const enabled = await plugins.list({ enabled: true, limit: 1 });
    const all = await plugins.list({ limit: 1 });
    const installation = await fixture.packageNamed("flame.schedules");
    expect(installation.id).not.toBe(enabled.items[0]?.id);
    expect(installation.id).not.toBe(all.items[0]?.id);
    if (!enabled.next || !all.next) throw new Error("missing continuation");
    const provider = installation.release.contributions.find(
      ({ id }) => id === "schedules-provider",
    )!;
    const { source } = provider;
    const request = {
      source,
      operation: "flame.schedules/list.v2",
      target: { scope: "installation", reference: installation.id },
      input: { limit: 1 },
    };
    const document = () => plugins.contract({ source });
    const initial = (await document()).signatures!.find(
      ({ operation }) => operation.name === request.operation,
    )!.operation;
    expect(initial.callable).toBe(true);
    for (const method of provider.operations) {
      expect(method).not.toHaveProperty("budget");
      expect(method).not.toHaveProperty("callable");
    }
    const reports = await fixture.packageNamed("flame.usagereports");
    const component = reports.release.components.find(({ id }) => id === "usage-reports")!;
    const restricted = await openComponentRealm(
      fixture,
      { ...releaseID(reports), componentId: component.id, path: component.entry },
      { scope: "client", clientId: crypto.randomUUID() },
    );
    try {
      const other = restricted.client.plugins;
      await expect(other.release(releaseID(installation))).resolves.toEqual(installation.release);
      const { signatures } = await other.contract({ source });
      expect(
        signatures!.find(({ operation }) => operation.name === request.operation)?.operation,
      ).toMatchObject({
        callable: false,
        budget: { availability: "unavailable", reason: "audience_forbidden" },
      });
      await expect(other.call(request)).rejects.toMatchObject({
        data: { code: "audience_forbidden" },
      });
    } finally {
      await restricted.close();
    }
    await plugins.call(request);
    const disabled = await plugins.setEnabled({
      ...installationTarget(installation),
      enabled: false,
    });
    try {
      const remaining = await plugins
        .list({ enabled: true, cursor: enabled.next })
        .autoPagingToArray();
      expect(remaining.some(({ id }) => id === installation.id)).toBe(false);
      const unfiltered = await plugins.list({ cursor: all.next }).autoPagingToArray();
      expect(unfiltered.find(({ id }) => id === installation.id)).toMatchObject({
        enabled: false,
        version: disabled.version,
      });
      await expect(plugins.release(releaseID(disabled))).resolves.toEqual(installation.release);
      const signatures = (await document()).signatures!;
      expect(signatures.length).toBeGreaterThan(0);
      for (const { operation } of signatures) {
        expect(operation).toMatchObject({
          callable: false,
          budget: { availability: "unavailable", reason: "plugin_unavailable" },
        });
      }
      await expect(plugins.call(request)).rejects.toMatchObject({
        data: { code: "plugin_unavailable" },
      });
    } finally {
      await plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
    expect(
      (await document()).signatures!.find(({ operation }) => operation.name === request.operation)
        ?.operation,
    ).toEqual(initial);
  }, 30000);

  it("delivers the advertised input budget including escapes and rejects one excess byte before dispatch", async () => {
    const installed = await fixture.packageNamed("flame.schedules");
    const { source } = installed.release.contributions.find(
      ({ id }) => id === "schedules-provider",
    )!;
    const operation = "flame.schedules/delete.v3";
    const { signatures } = await fixture.client.plugins.contract({ source });
    const { budget } = signatures!.find((entry) => entry.operation.name === operation)!.operation;
    expect(budget.availability).toBe("restricted");
    const target = { scope: "installation", reference: installed.id };
    const send = async (size: number, commandKey: string) => {
      const input = { id: "", expectedRevision: 1 };
      const count = size - JSON.stringify(input).length;
      input.id = "\\".repeat(Math.floor(count / 2)) + "x".repeat(count % 2);
      expect(Buffer.byteLength(JSON.stringify(input))).toBe(size);
      return (
        await fixture.postRPC("plugins.call", { source, target, operation, input }, { commandKey })
      ).json();
    };
    const key = crypto.randomUUID();
    const delivered = await send(budget.requestBytes, key);
    expect(delivered).toMatchObject({
      result: {
        state: "failed",
        failure: { code: "plugin_refused", plugin: { source, operation } },
      },
    });
    expect(delivered).toHaveProperty(
      "result",
      (await fixture.client.commands.get({ key })).decision,
    );
    const excessive = crypto.randomUUID();
    expect(await send(budget.requestBytes + 1, excessive)).toMatchObject({
      error: { data: { code: "operation_limited" } },
    });
    expect(await fixture.client.commands.get({ key: excessive })).toMatchObject({
      state: "absent",
    });
  }, 30000);

  it("discloses a provider operation reserved for the host without granting it", async () => {
    const memory = await fixture.packageNamed("flame.memory");
    const signature = async (contribution: string, operation: string) => {
      const { source } = memory.release.contributions.find(({ id }) => id === contribution)!;
      const doc = await fixture.client.plugins.contract({ source });
      expect(doc.source).toEqual(source);
      return doc.signatures!.find((entry) => entry.operation.name === operation)!;
    };
    const reserved = await signature("memory-context", "flame.run-context/contribute.v2");
    expect(reserved).toMatchObject({
      operation: { audience: "host", callable: false, kind: "query" },
      input: expect.any(Object),
      output: expect.any(Object),
    });
    const listing = await signature("memory-operations", "flame.memory/list.v3");
    expect(listing.operation).toMatchObject({
      audience: "professional",
      callable: true,
      kind: "query",
    });
    await expect(
      fixture.client.plugins.call({
        source: reserved.source,
        operation: reserved.operation.name,
        target: { scope: "installation", reference: memory.id },
        input: {
          execution: { sessionId: "ses_fixture", cwd: "/fixture", workspace: "/fixture" },
          message: "fixture",
        },
      }),
    ).rejects.toMatchObject({ data: { code: "audience_forbidden" } });
    await expect(
      fixture.client.plugins.contract({
        source: { ...listing.source, contractDigest: listing.source.release },
      }),
    ).rejects.toMatchObject({ data: { code: "source_changed" } });
  });

  it("revokes only the subscriptions of a plugin that is turned off", async () => {
    const { plugins, sessions } = fixture.client;
    const provider = await fixture.packageNamed("flame.deliverables");
    const { source } = provider.release.contributions.find((c) => c.id === "research-artifact")!;
    const request = { topics: [{ name: "contribution" as const, source }] };
    const unrelated = await fixture.packageNamed("flame.schedules");
    const other = unrelated.release.contributions.find((c) => c.id === "schedules-provider")!;
    const survivor = await watchCatalog(fixture.client, {
      topics: [{ name: "contribution", source: other.source }, { name: "sessions" }],
    });
    const { events } = await watchCatalog(fixture.client, request);
    const signal = new AbortController().signal;
    const observe = (read: (signal: AbortSignal) => void) => {
      const failed = Promise.withResolvers<unknown>();
      const stop = observeRuntimeSnapshot(
        { runtime: fixture.client, signal, track: (start) => start(signal) },
        request,
        read,
        failed.resolve,
      );
      onTestFinished(stop);
      return failed.promise;
    };
    const started = Promise.withResolvers<AbortSignal>();
    const revoked = observe(started.resolve);
    const reading = await within(started.promise, "initial contribution read");
    const disabled = await plugins.setEnabled({ ...installationTarget(provider), enabled: false });
    try {
      const failure = await within(
        events.next().catch((error: unknown) => error),
        "contribution watch revocation",
      );
      expect(failure).toBeInstanceOf(RpcStreamError);
      expect(failure).toMatchObject({ data: { code: "forbidden" }, reconnect: false });
      expect(failure).not.toHaveProperty("data.recorded");
      await expect(
        fixture.client.runtime.watch(request, AbortSignal.timeout(5000)),
      ).rejects.toMatchObject({ data: { code: "topic_invalid" } });
      await expect(within(revoked, "revoked contribution read")).resolves.toMatchObject({
        data: { code: "forbidden" },
      });
      let reads = 0;
      const rejected = observe(() => {
        reads++;
      });
      await expect(within(rejected, "inactive contribution")).resolves.toMatchObject({
        data: { code: "topic_invalid" },
      });
      expect({ canceled: reading.aborted, reads }).toEqual({ canceled: true, reads: 0 });
      await expect(plugins.release(releaseID(disabled))).resolves.toEqual(provider.release);
      const created = await sessions.create({ workspaceId: fixture.workspaceId });
      await expect(
        catalogBeforeSessionChange(survivor.events, created.card.session.id),
      ).resolves.toEqual([]);
    } finally {
      await plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
    const reopened = await watchCatalog(fixture.client, request);
    await reopened.close();
  });

  it("admits the shipped portable package through the shared client and revokes its reads", async () => {
    const invalid = await fixture.postRPC(
      "plugins.install",
      { source: "relative/package" },
      { commandKey: crypto.randomUUID() },
    );
    await expect(invalid.json()).resolves.toMatchObject({
      error: { data: { code: "invalid_params" } },
    });
    const packages = await fixture.client.plugins.list({ enabled: true }).autoPagingToArray();
    const releases = await Promise.all(
      packages.map((entry) => fixture.client.plugins.release(releaseID(entry))),
    );
    const workspaceViews = releases
      .flatMap((item) => item.components)
      .filter((entry) => entry.placement === "workspaceView");
    for (const [role, resources] of Object.entries({
      files: ["files", "changes"],
      worktrees: ["repositories", "tasks", "taskSessions"],
      diff: ["changes"],
    })) {
      expect(workspaceViews.filter((view) => view.material === role)).toMatchObject([
        { scope: "workspace", resources },
      ]);
    }
    const defaultTrajectory = packages.find((item) => item.selected.name === "flame.trajectory")!;
    const original = await fixture.client.plugins.setEnabled({
      ...installationTarget(defaultTrajectory),
      enabled: false,
    });
    const catalog = await fixture.client.plugins
      .catalog({ catalogId: "distribution" })
      .autoPagingToArray();
    const entry = catalog.find((entry) => entry.name === defaultTrajectory.selected.name);
    if (!entry) throw new Error("the catalog has no trajectory release");
    const { catalogId, entryId, sha256 } = entry;
    const target = await fixture.client.plugins.install({
      source: { kind: "catalog", catalogId, entryId, sha256 },
    });
    const reader = fixture.createRuntimeClient();
    try {
      const installed = await fixture.getInstallation(target.id);
      expect(installed.selected.digest).toBe(target.selected.digest);
      expect(installed.enabled).toBe(false);
      expect(installed.release.themes).toHaveLength(1);
      expect(installed.release.skills).toHaveLength(1);
      const enabled = await fixture.client.plugins.setEnabled({
        ...installationTarget(installed),
        enabled: true,
      });
      const component = installed.release.components.find((value) => value.id === "trajectory")!;
      expect(component).toMatchObject({
        scope: "session",
        placement: "workspaceView",
        material: "trajectory",
      });
      const effect = installed.release.components.find(
        (value) => value.placement === "clientEffect",
      )!;
      expect(effect).toMatchObject({
        id: "session-transfers",
        scope: "client",
        export: "SessionTransfers",
      });
      const resourceRequest = {
        ...releaseID(target),
        componentId: component.id,
        path: component.entry,
      };
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "Package evidence",
      });
      const query = {
        sessionId: session.card.session.id,
        historyId: session.card.session.historyId,
        limit: 1,
      };
      const captured = {
        scope: "session" as const,
        sessionId: query.sessionId,
        historyId: query.historyId,
      };
      const live = await openComponentRealm(fixture, resourceRequest, captured);
      const effectRequest = { ...releaseID(target), componentId: effect.id, path: effect.entry };
      try {
        const module = await live.client.plugins.asset(resourceRequest);
        const bytes = await live.client.content.read(module);
        expect(Buffer.from(bytes)).toEqual(
          await readFile(join(fixture.shippedPluginsDirectory, "trajectory", component.entry)),
        );
        await expect(fixture.client.content.read(module)).rejects.toMatchObject({ status: 410 });
        await expect(live.client.plugins.asset(effectRequest)).rejects.toMatchObject({
          data: { code: "asset_forbidden" },
        });
        expect(
          Buffer.from(
            await readComponentModule(fixture, effectRequest, {
              scope: "client",
              clientId: crypto.randomUUID(),
            }),
          ),
        ).toEqual(Buffer.from(bytes));
      } finally {
        await live.close();
      }
      const trajectory = await reader.trajectory.list(query);
      expect(trajectory.items).toEqual([]);
      const workspaceId = await fixture.resolveWorkspaceId(fixture.root);
      const skills = await fixture.client.skills.discover({ workspaceId });
      expect(skills.items).toContainEqual(
        expect.objectContaining({
          name: "inspect-history",
          scope: "installation",
          release: expect.objectContaining({
            installationId: installed.id,
            release: target.selected.digest,
          }),
        }),
      );
      await fixture.client.plugins.setEnabled({ ...installationTarget(enabled), enabled: false });
      await expect(fixture.client.plugins.asset(resourceRequest)).rejects.toMatchObject({
        data: { code: "asset_forbidden" },
      });
      expect(await reader.trajectory.list(query)).toEqual(trajectory);
      const revokedSkills = await fixture.client.skills.discover({ workspaceId });
      expect(
        revokedSkills.items.some((skill) => skill.release?.installationId === installed.id),
      ).toBe(false);
    } finally {
      await reader.close();
      const installed = await fixture.getInstallation(target.id);
      const inactive = installed.enabled
        ? await fixture.client.plugins.setEnabled({
            ...installationTarget(installed),
            enabled: false,
          })
        : installed;
      await fixture.client.plugins.uninstall({
        installationId: inactive.id,
        version: inactive.version,
      });
      await fixture.client.plugins.setEnabled({ ...installationTarget(original), enabled: true });
    }
  }, 30_000);

  it("reads only the exact enabled installed locale catalog without executable contributions", async () => {
    const installation = await fixture.packageNamed("flame.locale.ja");
    if (!installation) throw new Error("the shipped Japanese locale is unavailable");
    expect(installation.release.locales).toEqual([{ tag: "ja", title: "日本語" }]);
    expect(installation.release.components).toEqual([]);
    expect(installation.release).not.toHaveProperty("backend");
    expect(installation.release.contributions).toEqual([]);
    const request = {
      installationId: installation.id,
      release: installation.selected.digest,
      tag: "ja",
    };
    const messages = JSON.parse(
      await readFile(
        join(fixture.shippedPluginsDirectory, "locale-ja", "io.github.tangerg.flame/messages.json"),
        "utf8",
      ),
    );
    await expect(fixture.client.plugins.readLocale(request)).resolves.toEqual({
      tag: "ja",
      messages,
    });
    await expect(
      fixture.client.plugins.readLocale({ ...request, release: "f".repeat(64) }),
    ).rejects.toMatchObject({
      data: { code: "release_unavailable" },
    });
    await expect(
      fixture.client.plugins.readLocale({ ...request, tag: "ko" }),
    ).rejects.toMatchObject({
      data: { code: "locale_missing" },
    });
    const disabled = await fixture.client.plugins.setEnabled({
      ...installationTarget(installation),
      enabled: false,
    });
    try {
      await expect(fixture.client.plugins.readLocale(request)).rejects.toMatchObject({
        data: { code: "release_unavailable" },
      });
    } finally {
      await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
    await expect(fixture.client.plugins.readLocale(request)).resolves.toEqual({
      tag: "ja",
      messages,
    });
  }, 30_000);

  it("grants a renderer only its reviewed file and exact version", async () => {
    const installed = await fixture.packageNamed("flame.file-renderers");
    const entry = installed.release.components.find(({ id }) => id === "markdown")!;
    const asset = { ...releaseID(installed), componentId: entry.id, path: entry.entry };
    const path = "review.md";
    const workspaceId = fixture.workspaceId;
    const location = join(await fixture.workspacePath(workspaceId), path);
    await writeFile(location, "reviewed file version");
    const read = { workspaceId, path, mode: "raw" as const };
    const owner = await fixture.client.files.read(read);
    const context = { scope: "file" as const, workspaceId, path, version: owner.version };
    const file = await openComponentRealm(fixture, asset, context);
    try {
      const { delegated, client, access } = file;
      expect(Object.keys(access.runtime).sort()).toEqual(["content", "files"]);
      if (access.scope !== "file") throw new Error("Expected a file grant");
      expect(await access.runtime.files.read({ mode: "raw" })).toMatchObject({
        version: owner.version,
      });
      await expect(
        access.runtime.files.read({ mode: "text", focus: { line: 1 } }),
      ).resolves.toMatchObject({ version: owner.version, text: "reviewed file version" });
      expect(delegated.actor.contextDigest).toBeTruthy();
      expect([...delegated.methods].sort()).toEqual(["files.read", "runtime.describe"]);
      const headers = {
        [HTTP_HEADERS.scope]: delegated.scope,
        [HTTP_HEADERS.use]: file.use,
        [HTTP_HEADERS.realmCredential]: file.credential,
      };
      const refused = await fixture.postRPC("files.list", { workspaceId, directory: "" }, headers);
      expect(await refused.json()).toMatchObject({
        error: { data: { code: "audience_forbidden" } },
      });
      for (const input of [
        read,
        { ...read, path: "different.md", version: owner.version },
        { ...read, version: "another" },
      ]) {
        const result = await fixture.postRPC("files.read", input, headers);
        expect(await result.json()).toMatchObject({ error: { data: { code: "path_forbidden" } } });
      }
      const delegatedFile = await client.files.read({ ...read, version: owner.version });
      expect(new TextDecoder().decode(await client.content.read(delegatedFile.file!))).toBe(
        "reviewed file version",
      );
      await expect(client.content.read(owner.file!)).rejects.toMatchObject({ status: 410 });
      await writeFile(location, "replacement");
      await expect(client.files.read({ ...read, version: owner.version })).rejects.toThrow();
      await expect(client.content.read(delegatedFile.file!)).rejects.toMatchObject({ status: 403 });
    } finally {
      await file.close();
    }
  }, 30000);

  async function feedbackSample() {
    const { client } = fixture;
    const installed = await fixture.packageNamed("flame.feedback");
    const entry = installed.release.components.find(({ id }) => id === "rate-response")!;
    const asset = { ...releaseID(installed), componentId: entry.id, path: entry.entry };
    const started = await client.runs.start({
      target: { kind: "new", opening: { workspaceId: fixture.workspaceId } },
      input: [{ kind: "text", text: "E2E_USAGE check the actual delegated author." }],
    });
    await awaitRun(client, started);
    const item = (await client.items.list({ ...runKey(started), kind: ["assistant"] })).items[0]!;
    const [role] = await client.bindings.roles({ role: "flame.feedback.v2" }).autoPagingToArray();
    if (!item.evidenceDigest || !role?.resolved) {
      throw new Error("Missing evidence or selected source");
    }
    const target = {
      ...sessionKey(started),
      target: { type: "Item", id: item.id },
      digest: item.evidenceDigest,
      source: role.resolved,
    };
    const request = { ...target, payload: { rating: "positive", text: "retained by source" } };
    const context = { scope: "session" as const, ...sessionKey(started) };
    return { installed, asset, started, item, request, context };
  }

  it.each(["beforeCommit", "afterCommit"] as const)(
    "recovers a response rating after reopening its session (%s)",
    async (cutpoint) => {
      const { asset, started, item, request, context } = await feedbackSample();
      const initial = { ...request, ifAbsent: true };
      const mutationStorage = new MemoryMutationStorage();
      const fault = faultUnaryResponse("feedback.record", cutpoint);
      const options = { mutationStorage, fetch: fault.fetch };
      const author = await openComponentRealm(fixture, asset, context, options);
      let key: string;
      try {
        if (author.access.scope !== "session") throw new Error("Missing session");
        const command = author.access.runtime.feedback.record(initial);
        key = command.idempotencyKey;
        await expect(command).rejects.toSatisfy(mutationSettlementIsUnknown);
      } finally {
        await author.close();
      }

      const reopened = await openComponentRealm(fixture, asset, context, options);
      try {
        if (reopened.access.scope !== "session") throw new Error("Missing session");
        const { feedback } = reopened.access.runtime;
        expect(() => feedback.retry(key, { ...initial, payload: { rating: "negative" } })).toThrow(
          MutationJournalOwnershipError,
        );
        const original = await feedback.retry(key, initial);
        expect(original.payload).toEqual(request.payload);
        expect(fault.lookups()).toEqual([key]);
        expect(fault.attempts()).toBe(cutpoint === "beforeCommit" ? 2 : 1);
        expect(reopened.client.runtime.pendingCommands()).toEqual([]);
        expect(() => feedback.retry(key, initial)).toThrow(MutationJournalOwnershipError);
        const correction = await feedback.record({
          ...request,
          payload: { ...request.payload, rating: "negative" },
          supersedesId: original.id,
        });
        const comment = await feedback.record({
          ...request,
          payload: { text: request.payload.text },
          supersedesId: correction.id,
        });
        const trace = await fixture.client.trajectory.list({
          ...sessionKey(started),
          kind: "item",
          itemId: item.id,
        });
        expect(trace.items[0]?.annotations).toEqual([original, correction, comment]);
        expect(correction.payload).toEqual({ ...request.payload, rating: "negative" });
        expect(comment.payload).toEqual({ text: request.payload.text });
        expect(comment.supersedesId).toBe(correction.id);
      } finally {
        await reopened.close();
      }
    },
    30_000,
  );

  it("protects the first whole-reply rating when two windows save at once", async () => {
    const { asset, started, item, request, context } = await feedbackSample();
    const initial = { ...request, ifAbsent: true };
    const owner = await fixture.client.feedback.record(initial);
    const first = await openComponentRealm(fixture, asset, context);
    try {
      const span = await first.client.feedback.record({
        ...initial,
        block: 0,
        span: { startLine: 1, startColumn: 1, endLine: 1, endColumn: 2 },
      });
      const second = await openComponentRealm(fixture, asset, context);
      try {
        const attempts = await Promise.allSettled([
          first.client.feedback.record(initial),
          second.client.feedback.record({ ...initial, payload: { rating: "negative" } }),
        ]);
        const saved = attempts.find((result) => result.status === "fulfilled");
        const conflict = attempts.find((result) => result.status === "rejected");
        expect(conflict?.reason).toMatchObject({ data: { code: "source_changed" } });
        if (!saved) throw new Error("Neither window saved its rating");
        const independent = await first.client.feedback.record(request);
        const trace = await fixture.client.trajectory.list({
          ...sessionKey(started),
          kind: "item",
          itemId: item.id,
        });
        expect(trace.items[0]?.annotations).toEqual([owner, span, saved.value, independent]);
      } finally {
        await second.close();
      }
    } finally {
      await first.close();
    }
  }, 30_000);

  it("rebases a stale reply comment on feedback from a second window", async () => {
    const { asset, started, item, request, context } = await feedbackSample();
    const first = await openComponentRealm(fixture, asset, context);
    try {
      if (first.access.scope !== "session") throw new Error("Missing session");
      const { feedback, trajectory } = first.access.runtime;
      const original = await feedback.record(request);
      const second = await openComponentRealm(fixture, asset, context);
      const payload = {
        rating: "negative",
        text: "Add the publication date.",
        criteria: { traceability: "partiallyMet" },
      };
      try {
        await second.client.feedback.record({ ...request, payload, supersedesId: original.id });
      } finally {
        await second.close();
      }
      const text = "Link the primary source.";
      await expect(
        feedback.record({ ...request, payload: { text }, supersedesId: original.id }),
      ).rejects.toMatchObject({ data: { code: "source_changed" } });
      const read = async () => {
        const result = await trajectory.list({
          ...sessionKey(started),
          kind: "item",
          itemId: item.id,
        });
        return result.items[0]!.annotations;
      };
      const [before, current] = await read();
      expect(before).toEqual(original);
      expect(current?.payload).toEqual(payload);
      const updated = await feedback.record({
        ...request,
        payload: { ...payload, text },
        supersedesId: current!.id,
      });
      expect(updated.payload).toEqual({ ...payload, text });
      expect(await read()).toEqual([original, current, updated]);
      const { client } = fixture;
      const material = await runtimeSessionMaterial(
        client,
        createAgentSharedMaterial(),
        new RecordedContents(),
        await client.sessions.snapshot({ sessionId: started.sessionId }),
      );
      const view = projectAgentSessionSnapshot(material.snapshot);
      expect(view.annotationCount).toBe("3");
      expect(
        view.messages.find((message) => message.evidence?.id === item.id)?.evidence,
      ).toMatchObject({
        historyId: started.historyId,
        evidenceDigest: item.evidenceDigest,
      });
    } finally {
      await first.close();
    }
  }, 30_000);

  it("retains the delegated author and original redacted evidence after a component closes", async () => {
    const { client } = fixture;
    const { installed, asset, started, item, request, context } = await feedbackSample();
    const storage = new MemoryMutationStorage();
    const author = await openComponentRealm(fixture, asset, context, {
      mutationStorage: storage,
      fetch: async (url, init) => {
        const response = await fetch(url, init);
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "feedback.record") {
          return response;
        }
        const body = await response.json();
        expect(body).toHaveProperty("result.value.id", expect.any(String));
        throw new Error("lost the delegated reply after commit");
      },
    });
    const window = { sessionId: started.sessionId };
    const watch = await client.sessions.watch({ ...window, previews: false });
    const events = watch.events[Symbol.asyncIterator]();
    const command = author.client.feedback.record(request);
    try {
      await expect(command).rejects.toSatisfy(mutationSettlementIsUnknown);
      const change = await within(
        (async () => {
          for (;;) {
            const event = await events.next();
            if (event.done || event.value.reset) throw new Error("Missing feedback change");
            const { change } = event.value;
            if (change?.info.annotationCount === "1") return change;
          }
        })(),
        "the annotation count advancing independently",
      );
      expect(change.items ?? []).toEqual([]);
    } finally {
      await events.return?.();
      await author.close();
    }
    const trace = await client.trajectory.list({
      ...sessionKey(started),
      kind: "item",
      itemId: item.id,
    });
    const [note] = trace.items[0]!.annotations;
    const { kind, id, source } = author.delegated.actor;
    expect(note?.author).toEqual({ kind, id, source });
    await expect(
      client.feedback.record({ ...request, supersedesId: note!.id }),
    ).rejects.toMatchObject({ data: { code: "source_changed" } });
    const other = await client.sessions.create({ workspaceId: fixture.workspaceId });
    const unrelated = await openComponentRealm(
      fixture,
      asset,
      {
        scope: "session",
        sessionId: other.card.session.id,
        historyId: other.card.session.historyId,
      },
      { mutationStorage: storage },
    );
    try {
      expect(unrelated.delegated.scope).not.toBe(author.delegated.scope);
      expect(unrelated.client.runtime.pendingCommands()).toEqual([]);
      await expect(
        unrelated.client.commands.get({ key: command.idempotencyKey }),
      ).resolves.toMatchObject({ state: "absent" });
    } finally {
      await unrelated.close();
    }
    const before = await client.sessions.snapshot(window);
    const page = await client.items.list({ ...runKey(started), kind: ["assistant"] });
    expect(page.items).toContainEqual(item);
    const disabled = await client.plugins.setEnabled({
      ...installationTarget(installed),
      enabled: false,
    });
    const host = reopenHost(storage);
    try {
      expect(await client.sessions.snapshot(window)).toEqual(before);
      expect(await client.items.list({ ...runKey(started), kind: ["assistant"] })).toEqual(page);
      expect(await client.items.get({ ...sessionKey(started), itemId: item.id })).toEqual(item);
      expect(
        await client.trajectory.list({
          ...sessionKey(started),
          kind: "item",
          itemId: item.id,
        }),
      ).toEqual(trace);
      const pending = host.componentCommands.pending();
      expect(pending).toHaveLength(1);
      const original = pending[0]!;
      expect(original).toMatchObject({
        method: "feedback.record",
        idempotencyKey: command.idempotencyKey,
        namespace: author.delegated.scope,
      });
      await expect(
        host.commands.get({ component: original.component, key: original.idempotencyKey }),
      ).rejects.toMatchObject({ data: { code: "lookup_forbidden" } });
      const { evidence, acknowledge } = await original.check();
      expect(evidence).toMatchObject({
        state: "accepted",
        outcome: "done",
        body: { state: "redacted" },
        receipt: { scope: author.delegated.scope, key: command.idempotencyKey },
      });
      expect(evidence).not.toHaveProperty("decision");
      expect(JSON.stringify(evidence)).not.toContain(note!.id);
      expect(acknowledge).toBeDefined();
      acknowledge!();
      expect(host.componentCommands.pending()).toEqual([]);
    } finally {
      await host.close();
      await client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
  }, 30000);

  it("finds a lost reply again after the plugin was updated", async () => {
    const shipped = join(fixture.shippedPluginsDirectory, "usagereports");
    const [earlier, current] = ["earlier-reports", "current-reports"].map((name) =>
      join(fixture.root, name),
    ) as [string, string];
    await cp(shipped, earlier, { recursive: true });
    await cp(shipped, current, { recursive: true });
    const manifest = join(earlier, "plugin.json");
    await writeFile(
      manifest,
      JSON.stringify({ ...JSON.parse(await readFile(manifest, "utf8")), version: "1.0.0" }),
    );
    const { plugins } = fixture.client;
    const installed = await installTestPackage(fixture.client, earlier);
    await plugins.setEnabled({ ...installationTarget(installed), enabled: true });
    const owner = await fixture.getInstallation(installed.id);
    const component = owner.release.components.find(({ id }) => id === "usage-reports")!;
    const storage = new MemoryMutationStorage();
    let response: unknown;
    const methods: string[] = [];
    let drop = false;
    const author = await openComponentRealm(
      fixture,
      { ...releaseID(owner), componentId: component.id, path: component.entry },
      { scope: "client", clientId: crypto.randomUUID() },
      {
        mutationStorage: storage,
        fetch: async (url, init) => {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          if (method) methods.push(method);
          if (drop && method !== "plugins.call") throw new Error("component offline");
          const reply = await fetch(url, init);
          if (drop) {
            response = await reply.json();
            throw new Error("lost browser response after dispatch");
          }
          return reply;
        },
      },
    );
    const capture = () =>
      author.client.plugins.invoke({
        source: operationBinding(owner, component)!,
        target: { scope: "installation", reference: owner.id },
        operation: REPORTS.capture,
        input: { period: "weekly" },
      });
    methods.length = 0;
    await expect(capture()).resolves.toMatchObject({
      output: { period: "weekly", id: expect.any(String) },
    });
    expect(methods).toEqual(["plugins.call"]);
    expect(storage.size).toBe(0);
    drop = true;
    const command = capture();
    try {
      await expect(command).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(response).toMatchObject({ result: { state: "done" } });
      expect(methods.filter((method) => method === "plugins.call")).toHaveLength(2);
    } finally {
      await author.close();
    }
    const watching = await watchCatalog(fixture.client, {
      topics: [{ name: "contribution", source: operationBinding(owner, component)! }],
    });
    const staged = await plugins.stage({
      installationId: owner.id,
      version: owner.version,
      source: await uploadTestPackage(fixture.client, current),
    });
    if (!staged.staged) throw new Error("the current release was not staged");
    const checks: string[] = [];
    const host = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        localToken: fixture.localToken,
        fetch: (url, init) => {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          if (method) checks.push(method);
          return fetch(url, init);
        },
      }),
      { capabilities: () => fixture.discovery, mutationStorage: storage },
    );
    let inactive: PluginInstallation;
    try {
      const [entry] = host.componentCommands.pending();
      expect(entry).toMatchObject({
        idempotencyKey: command.idempotencyKey,
        namespace: author.delegated.scope,
        operation: REPORTS.capture,
      });
      const replacement = await plugins.select({
        installationId: owner.id,
        version: staged.version,
        release: staged.staged.digest,
      });
      expect(replacement.selected.digest).not.toBe(owner.selected.digest);
      await expect(within(watching.events.next(), "old release withdrawal")).rejects.toMatchObject({
        data: { code: "forbidden" },
        reconnect: false,
      });
      await expect(host.commands.get({ key: entry!.idempotencyKey })).resolves.toMatchObject({
        state: "absent",
      });
      const { evidence, acknowledge } = await entry!.check();
      expect(evidence).toMatchObject({
        state: "accepted",
        outcome: "done",
        body: { state: "redacted", refs: [] },
        receipt: {
          scope: author.delegated.scope,
          key: command.idempotencyKey,
          refs: [],
          source: operationBinding(owner, component),
        },
      });
      expect(evidence).not.toHaveProperty("decision");
      acknowledge!();
      expect(host.componentCommands.pending()).toEqual([]);
      expect(checks).toEqual(["commands.get", "commands.get"]);
      inactive = await plugins.setEnabled({
        ...installationTarget(replacement),
        enabled: false,
      });
    } finally {
      await watching.close();
      await host.close();
    }
    expect(await plugins.retention({ installationId: inactive.id }).autoPagingToArray()).toEqual(
      [],
    );
    // Disablement closes admission. Clean shutdown also waits for backend exit.
    await fixture.client.close();
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess();
    expect(await fixture.getInstallation(inactive.id)).toMatchObject({
      enabled: false,
      version: inactive.version,
      selected: { digest: inactive.selected.digest },
    });
    await fixture.client.plugins.uninstall({
      installationId: inactive.id,
      version: inactive.version,
    });
    expect((await fixture.client.plugins.list({ installationId: inactive.id })).items).toEqual([]);
  }, 30_000);

  it("withdraws a component Use whose grant never reached the page", async () => {
    const panel = await fixture.packageNamed("flame.schedules");
    const component = panel.release.components.find(({ id }) => id === "schedules")!;
    const asset = { ...releaseID(panel), componentId: component.id, path: component.entry };
    const context = { scope: "client", clientId: crypto.randomUUID() } as const;
    let losing = false;
    let lost: Use | undefined;
    const host = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (!losing || new Headers(init?.headers).get(HTTP_HEADERS.method) !== "host.acquire") {
        return response;
      }
      losing = false;
      lost = ((await response.json()) as { result: { value: Use } }).result.value;
      throw new Error("lost Use after host admission");
    });
    try {
      const live = await openComponentRealm(fixture, asset, context, { host });
      const uses = async () => {
        const retained = await fixture.client.plugins
          .retention({ realmId: live.session.id })
          .autoPagingToArray();
        return retained.flatMap(({ useId }) => useId ?? []);
      };
      try {
        losing = true;
        await expect(live.acquireChild(live.use, asset, context)).rejects.toThrow(
          "lost Use after host admission",
        );
        await live.flush();
        expect(lost?.acquired.owner.useId).toBe(live.use);
        expect(await uses()).toEqual([live.use]);
        const child = await live.acquireChild(live.use, asset, context);
        expect(child.use).not.toBe(lost?.acquired.id);
        expect((await uses()).toSorted()).toEqual([live.use, child.use].toSorted());
        await child.close();
      } finally {
        await live.close();
      }
    } finally {
      await host.close();
    }
  }, 30000);

  it("recovers a lost browser realm acknowledgement through its original operation", async () => {
    const { events } = await watchCatalog(fixture.client, { topics: [{ name: "components" }] });
    const opening = {
      resumeToken: crypto.randomUUID() + crypto.randomUUID(),
    };
    const requestKeys: (string | null)[] = [];
    let original: RealmOpened | undefined;
    const idempotencyKey = crypto.randomUUID();
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      const headers = new Headers(init?.headers);
      if (headers.get(HTTP_HEADERS.method) !== "host.openRealm") return response;
      requestKeys.push(rpcCommandKey(init?.body));
      if (requestKeys.length > 1) return response;
      original = ((await response.json()) as { result: { value: RealmOpened } }).result.value;
      throw new Error("injected loss after the browser realm opened");
    });
    try {
      await expect(client.host.openRealm(opening, { idempotencyKey })).rejects.toSatisfy(
        mutationSettlementIsUnknown,
      );
      await nextInvalidation(events, "components");
      expect(typeof original?.realm.id).toBe("string");
      const recovered = await client.host.openRealm(opening, { idempotencyKey });
      expect(recovered).toEqual(original);
      expect(requestKeys).toEqual([idempotencyKey, idempotencyKey]);
      expect(client.runtime.pendingCommands()).toEqual([]);
      const lookup = await client.commands.get({ key: idempotencyKey });
      expect(lookup).toMatchObject({
        state: "accepted",
        body: { state: "redacted", refs: [{ id: recovered.realm.id }] },
      });
      expect(lookup).not.toHaveProperty("decision");
      expect(JSON.stringify(lookup)).not.toContain(recovered.credential);
      await expect(
        client.host.openRealm(
          { resumeToken: crypto.randomUUID() + crypto.randomUUID() },
          { idempotencyKey },
        ),
      ).rejects.toMatchObject({ data: { code: "key_conflict" } });
      const response = await fixture.postRPC("host.openRealm", opening);
      await expect(response.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
      await expect(client.queryJSON("host.openRealm", opening)).rejects.toThrow(
        "exact JSON delivery requires a unary query result",
      );
    } finally {
      await client.close();
      if (original) {
        const request = { realmId: original.realm.id };
        const options = { credential: original.credential, idempotencyKey: crypto.randomUUID() };
        const sealed = await fixture.client.host.seal(request, options);
        await nextInvalidation(events, "components");
        expect(sealed).toEqual({ ...request, outstanding: 0 });
        await expect(fixture.client.host.seal(request, options)).resolves.toEqual(sealed);
      }
    }
  });

  it("retires an original plugin command from the CLI without creating another identity", async () => {
    const request = { key: crypto.randomUUID() };
    const retirementKey = crypto.randomUUID();
    const { code, stderr, stdout } = await fixture.startCLI([
      "commands",
      "retire",
      "--request",
      JSON.stringify(request),
      "--command-id",
      retirementKey,
    ]).done;
    expect(code, stderr).toBe(0);
    expect(stderr.trim()).toBe("command-id: " + retirementKey);
    expect(JSON.parse(stdout)).toMatchObject({ ...request, prior: "absent" });
    await expect(fixture.client.commands.get(request)).resolves.toMatchObject({
      ...request,
      state: "retired",
      retirement: { ...request, prior: "absent" },
    });
  });

  it("stops with a window that never said goodbye and settles what it owed", async () => {
    const usage = await fixture.packageNamed("flame.usage");
    const entry = usage.release.components.find(({ id }) => id === "usage")!;
    const window = await openComponentRealm(
      fixture,
      {
        installationId: usage.id,
        release: usage.selected.digest,
        componentId: entry.id,
        path: entry.entry,
      },
      { scope: "installation", installationId: usage.id },
    );
    const owed = () =>
      fixture.client.plugins.retention({ realmId: window.session.id }).autoPagingToArray();
    await window.vanish();
    expect(await owed()).not.toEqual([]);
    await fixture.client.close();
    await fixture.stopRuntimeProcess();
    await fixture.startRuntimeProcess();
    expect(await owed()).toEqual([]);
  }, 30_000);

  it("rejects host invalidation outside the backend grant before reserving a command key", async () => {
    const send = async (
      method: "host.invalidate" | "sessions.create",
      params: object,
      key?: string,
    ) => {
      const response = await fixture.postRPC(
        method,
        params,
        key === undefined ? {} : { commandKey: key },
      );
      expect(response.status).toBe(200);
      return response.json();
    };

    const key = crypto.randomUUID();
    const filewatch = await fixture.packageNamed("flame.filewatch");
    const change = {
      source: filewatch.release.contributions.find((row) => row.id === "filewatch-operations")!
        .source,
    };
    const notice = await send("host.invalidate", change, key);
    const title = "Session with an unclaimed key";
    await expect(
      send("sessions.create", { workspaceId: fixture.workspaceId, title }, key),
    ).resolves.toMatchObject({
      result: { state: "done", receipt: { key }, value: { card: { session: { title } } } },
    });
    expect(notice).toMatchObject({ error: { data: { code: "audience_forbidden" } } });
    await expect(send("host.invalidate", change)).resolves.toMatchObject({
      error: { data: { code: "invalid_params" } },
    });
  });
});

describe("Plugin installations with outstanding window executions", () => {
  const fixture = useRuntimeFixture({ packages: ["usage"] });

  it("retains a closed window across SIGKILL until each original execution delivers its own late proof", async () => {
    const bundled = await fixture.packageNamed("flame.usage");
    const entry = bundled.release.components.find(({ id }) => id === "usage")!;
    const asset = (installationId: string) => ({
      installationId,
      release: bundled.selected.digest,
      componentId: entry.id,
      path: entry.entry,
    });
    const capture = (installationId: string) => ({
      scope: "installation" as const,
      installationId,
    });
    const read = (installationId: string) =>
      readComponentModule(fixture, asset(installationId), capture(installationId));
    const expected = await read(bundled.id);
    expect(expected.length).toBeGreaterThan(0);
    const source = join(fixture.root, "independent-usage");
    await cp(join(fixture.shippedPluginsDirectory, "usage"), source, { recursive: true });
    const upload = await fixture.startCLI(["plugins", "upload", source]).done;
    expect(upload.code, upload.stderr).toBe(0);
    const uploaded = JSON.parse(upload.stdout) as PackageSource;
    expect(uploaded).toMatchObject({
      kind: "upload",
      sha256: expect.stringMatching(/^[a-f0-9]{64}$/),
    });
    const target = await fixture.client.plugins.install({ source: uploaded });
    const installation = await fixture.getInstallation(target.id);
    expect(installation.id).not.toBe(bundled.id);
    expect(installation.source).not.toEqual(bundled.source);
    expect(installation.selected).toEqual(bundled.selected);
    expect(target.selected.digest).toBe(bundled.selected.digest);
    const independent = await fixture.client.plugins.setEnabled({
      ...installationTarget(installation),
      enabled: true,
    });
    await expect(read(installation.id)).resolves.toEqual(expected);
    const original = await fixture.client.plugins.setEnabled({
      ...installationTarget(bundled),
      enabled: false,
    });
    await expect(read(installation.id)).resolves.toEqual(expected);
    const window = await openComponentRealm(
      fixture,
      asset(installation.id),
      capture(installation.id),
    );
    const { session, configurations } = window;
    const poll = (input: object) =>
      fetch(new URL(session.controlEndpoint, fixture.baseUrl), {
        method: "POST",
        headers: {
          Authorization: `Bearer ${window.credential}`,
          "Content-Type": "application/json",
        },
        body: JSON.stringify({ protocol: session.protocol, method: "poll", input }),
        redirect: "error",
      });
    const malformed = await poll({ after: 1 });
    expect(malformed.status).toBe(400);
    expect(await malformed.json()).toEqual({ code: "invalid_plan", message: expect.any(String) });
    const active = await poll({});
    expect(active.status).toBe(200);
    expect(await active.json()).toMatchObject({ realm: session.id });
    expect(configurations).toContainEqual({
      componentId: entry.id,
      export: entry.export,
      moduleProfile: hostModuleProfile,
      sharedModules: expect.arrayContaining(["@flame/component-sdk"]),
    });
    const retention = (realmId = session.id) =>
      fixture.client.plugins
        .retention({ realmId, installationId: installation.id })
        .autoPagingToArray();
    const execution = {
      realmId: session.id,
      executionId: window.executionId,
      releases: expect.arrayContaining([
        { installationId: installation.id, release: installation.selected.digest },
      ]),
    };
    function obligations(status: string) {
      const entry = { ...execution, status };
      return expect.arrayContaining([entry, { ...entry, useId: window.use }]);
    }
    expect(await retention()).toEqual(obligations("active"));
    await expect(
      window.client.bindings.point({
        owner: releaseID(bundled),
        pointId: "panels",
        target: { scope: "installation", reference: bundled.id },
        attributes: {},
      }),
    ).rejects.toMatchObject({ data: { code: "audience_forbidden" } });
    // A background component can unmount before the document loses its proof channel.
    const background = await openComponentRealm(
      fixture,
      asset(installation.id),
      capture(installation.id),
    );
    await background.releaseUse();
    await background.vanish();
    const pendingExecution = {
      ...execution,
      realmId: background.session.id,
      executionId: background.executionId,
    };
    expect(await retention(background.session.id)).toEqual([
      { ...pendingExecution, status: "closing" },
    ]);
    expect(await retention()).toEqual(obligations("active"));
    // A page the browser takes away says so, and leaves nothing for later windows to wait on.
    const reloaded = await openComponentRealm(
      fixture,
      asset(installation.id),
      capture(installation.id),
    );
    const { id: realmId } = reloaded.session;
    expect(await retention(realmId)).toHaveLength(2);
    await expect(reloaded.unload()).resolves.toEqual({ realmId, outstanding: 0 });
    expect(await retention(realmId)).toEqual([]);
    await window.vanish();
    expect(await retention()).toEqual(obligations("closing"));
    await fixture.client.close();
    await fixture.killRuntimeProcess();
    await fixture.startRuntimeProcess();
    expect(await retention()).toEqual(obligations("unconfirmed"));
    expect(await retention(background.session.id)).toEqual([
      { ...pendingExecution, status: "unconfirmed" },
    ]);
    const expired = await poll({});
    expect(expired.status).toBe(401);
    expect(await expired.json()).toEqual({
      code: "permission_denied",
      message: expect.any(String),
    });
    await expect(
      fixture.client.host.seal(
        { realmId: session.id },
        {
          credential: window.credential,
          idempotencyKey: crypto.randomUUID(),
        },
      ),
    ).rejects.toMatchObject({ data: { code: "realm_invalid" } });
    const readiness = await fetch(`${fixture.baseUrl}/health/ready`);
    expect(await readiness.json()).toMatchObject({ ready: true, state: "ready" });
    const restored = await fixture.client.plugins.list().autoPagingToArray();
    expect(restored.find(({ id }) => id === installation.id)?.presentation).toBe("admitted");
    expect(restored.find(({ id }) => id === bundled.id)?.enabled).toBe(false);
    await expect(read(installation.id)).resolves.toEqual(expected);
    const disabled = await fixture.client.plugins.setEnabled({
      ...installationTarget(independent),
      enabled: false,
    });
    await expect(
      fixture.client.plugins.uninstall({
        installationId: installation.id,
        version: disabled.version,
      }),
    ).rejects.toMatchObject({ data: { code: "plugin_in_use" } });
    await fixture.client.plugins.setEnabled({ ...installationTarget(original), enabled: true });
    await expect(read(bundled.id)).resolves.toEqual(expected);
    expect(await retention()).toEqual(obligations("unconfirmed"));
    await background.finishClose();
    expect(await retention(background.session.id)).toEqual([]);
    expect(await retention()).toEqual(obligations("unconfirmed"));
    await window.finishClose();
    expect(await retention()).toEqual([]);
    await fixture.client.plugins.uninstall({
      installationId: installation.id,
      version: disabled.version,
    });
  }, 60_000);
});
