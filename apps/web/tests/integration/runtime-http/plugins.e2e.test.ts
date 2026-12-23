import { MemoryMutationStorage } from "./mutationStorage";
import { installTestPackage } from "./transfer";
import {
  watchCatalog,
  catalogBeforeSessionChange,
  nextInvalidation,
  within,
  sessionKey,
  runKey,
  awaitRun,
} from "./observation";

import { readComponentModule, openComponentRealm } from "./componentRealm";
import { execFile } from "node:child_process";
import { cp, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { promisify } from "node:util";
import { describe, expect, it } from "vitest";
import { hostModuleProfile } from "@flame/component-sdk/runtime-profile";
import { Lifetime } from "@frame/sdk";
import {
  RpcStreamError,
  createFlameClient,
  createHttpTransport,
  mutationSettlementIsUnknown,
  type PluginCommandChange,
  type PluginRecoveryResolution,
} from "@flame/runtime-client";
import {
  HTTP_HEADERS,
  type RealmOpened,
  type TopicName,
  type Use,
  type PackageSource,
} from "@flame/runtime-client/wire";
import { trackComponentWork } from "@/features/plugins/adapters/componentLifetime";
import { METHODS } from "../../../../../plugins/deliverables/contracts/methods";
import { METHODS as REPORTS } from "../../../../../plugins/usagereports/contracts/methods";
import { bindDeliverableOperations } from "../../../../../plugins/deliverables/component/operations";
import type { Revision } from "../../../../../plugins/deliverables/component/types";
import { faultUnaryResponse } from "./transportFaults";
import {
  operationBinding,
  installationTarget,
  releaseID,
} from "@/features/plugins/adapters/packages";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: selection changes", () => {
  const fixture = useRuntimeFixture("role-changes", {
    packages: ["skills", "hooks", "feedback", "providers", "goals", "plans", "code-mode"],
  });

  it.each([
    [
      "flame.skill-learning.v2",
      ["bindings", "skills", "tools"],
      ["list_skills", "load_skill", "read_skill_resource"],
    ],
    ["flame.goal-workflow.v2", ["bindings", "tools"], ["create_goal"]],
    [
      "flame.plan-workflow.v1",
      ["bindings", "tools"],
      ["enter_plan_mode", "exit_plan_mode", "set_plan"],
    ],
    ["flame.code-mode.v1", ["bindings", "tools"], ["run_script"]],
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
      if (!initial?.selected) throw new Error("missing selected role " + role);
      const { card, preferences } = await sessions.create({ workspaceId: fixture.workspaceId });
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
          version: preferences.version,
          favorite: true,
        });
        const observed = await catalogBeforeSessionChange(events, card.session.id);
        expect(observed.toSorted()).toEqual(expected.toSorted());
        expect(await published()).toEqual(before.filter((name) => !removed.includes(name)));
      } finally {
        await close();
        await bindings.choose({ role, version: cleared.version, selected: initial.selected });
      }
    },
  );
});

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: plugins", () => {
  const fixture = useRuntimeFixture("plugins", { packages: "all" });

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
    const { source, operations } = installed.release.contributions.find(
      ({ id }) => id === "schedules-provider",
    )!;
    const operation = "flame.schedules/delete.v3";
    const { budget } = operations.find((entry) => entry.name === operation)!;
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

  it("discloses native sandbox signatures without granting host execution", async () => {
    const sandbox = await fixture.packageNamed("flame.sandbox");
    const { source } = sandbox.release.contributions.find(
      (entry) => entry.id === "sandbox-operations",
    )!;
    const doc = await fixture.client.plugins.contract({ source });
    expect(doc.source).toEqual(source);
    const execute = doc.signatures!.find(
      (entry) => entry.operation.name === "flame.sandbox/execute.v1",
    )!;
    expect(execute).toMatchObject({
      source,
      operation: { audience: "host", callable: false, kind: "command" },
      input: expect.any(Object),
      output: expect.any(Object),
    });
    const limits = doc.signatures!.find(
      (entry) => entry.operation.name === "flame.sandbox/limits.v2",
    )!;
    expect(limits.operation).toMatchObject({
      audience: "professional",
      callable: true,
      kind: "query",
    });
    await expect(
      fixture.client.plugins.invoke({
        source,
        operation: execute.operation.name,
        target: { scope: "installation", reference: sandbox.id },
        input: { script: "true" },
      }),
    ).rejects.toMatchObject({ data: { code: "audience_forbidden" } });
    await expect(
      fixture.client.plugins.contract({ source: { ...source, contractDigest: source.release } }),
    ).rejects.toMatchObject({ data: { code: "source_changed" } });
  });

  it("terminates a contribution watch when its source loses eligibility", async () => {
    const provider = await fixture.packageNamed("flame.deliverables");
    const source = provider.release.contributions.find((c) => c.id === "research-artifact")!.source;
    const request = { topics: [{ name: "contribution" as const, source }] };
    const { events } = await watchCatalog(fixture.client, request);
    const disabled = await fixture.client.plugins.setEnabled({
      ...installationTarget(provider),
      enabled: false,
    });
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
    } finally {
      await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
  });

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
    if (!entry?.trusted) throw new Error("no trusted trajectory release");
    const { catalogId, entryId, sha256 } = entry;
    const target = await fixture.client.plugins.install({
      source: { kind: "catalog", catalogId, entryId, sha256 },
    });
    const reader = fixture.createRuntimeClient();
    try {
      const installed = await fixture.getInstallation(target.id);
      expect(installed.selected.digest).toBe(target.selected.digest);
      expect(installed.enabled).toBe(false);
      expect(installed.release.diagnostics).toEqual([]);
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
    expect(installation.release.servers).toEqual([]);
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

  it("retains the delegated author and original redacted evidence after a component closes", async () => {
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
    if (!item.evidenceDigest || !role?.selected)
      throw new Error("Missing evidence or selected source");
    const target = {
      ...sessionKey(started),
      target: { type: "Item", id: item.id },
      digest: item.evidenceDigest,
      source: role.selected,
    };
    const request = { ...target, payload: { rating: "positive", text: "retained by source" } };
    const storage = new MemoryMutationStorage();
    const context = { scope: "session" as const, ...sessionKey(started) };
    const author = await openComponentRealm(fixture, asset, context, {
      mutationStorage: storage,
      fetch: async (url, init) => {
        const response = await fetch(url, init);
        if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "feedback.record")
          return response;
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
            if (event.value.change?.invalidate?.includes("feedback")) return event.value.change;
          }
        })(),
        "the annotation count advancing independently",
      );
      expect(change.info?.annotationCount).toBe("1");
      expect(change.invalidate).toEqual(["feedback"]);
      expect(change.items ?? []).toEqual([]);
      expect(change.invalidItems ?? []).toEqual([]);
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
    expect(note?.author).toEqual(author.delegated.actor);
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

  it("settles a vanished component's command from its disabled backend after it exited before replying", async () => {
    const packageRoot = join(fixture.root, "withdrawn-reports");
    const original = join(fixture.shippedPluginsDirectory, "usagereports");
    await cp(original, packageRoot, {
      recursive: true,
      filter: (path) => path !== join(original, "backend"),
    });
    const repository = join(import.meta.dirname, "../../../../..");
    await promisify(execFile)(process.execPath, [
      join(repository, "sdk/typescript/backend/testing/build.mjs"),
      join(packageRoot, "backend"),
      join(repository, "runtime/internal/testsupport/testdata/usage-reply-loss.ts"),
    ]);
    const { plugins } = fixture.client;
    const installed = await installTestPackage(fixture.client, packageRoot);
    await plugins.setEnabled({ ...installationTarget(installed), enabled: true });
    const owner = await fixture.getInstallation(installed.id);
    const component = owner.release.components.find(({ id }) => id === "usage-reports")!;
    const storage = new MemoryMutationStorage();
    let response: unknown;
    const author = await openComponentRealm(
      fixture,
      { ...releaseID(owner), componentId: component.id, path: component.entry },
      { scope: "client", clientId: crypto.randomUUID() },
      {
        mutationStorage: storage,
        fetch: async (url, init) => {
          const reply = await fetch(url, init);
          if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "plugins.call")
            response = await reply.clone().json();
          return reply;
        },
      },
    );
    const command = author.client.plugins.invoke({
      source: operationBinding(owner, component)!,
      target: { scope: "installation", reference: owner.id },
      operation: REPORTS.capture,
      input: { period: "daily" },
    });
    try {
      await expect(command).rejects.toSatisfy(mutationSettlementIsUnknown);
      expect(response).toMatchObject({ result: { state: "unconfirmed" } });
    } finally {
      await author.close();
    }
    const disabled = await plugins.setEnabled({ ...installationTarget(owner), enabled: false });
    const host = reopenHost(storage);
    try {
      const [entry] = host.componentCommands.pending();
      expect(entry).toMatchObject({
        idempotencyKey: command.idempotencyKey,
        namespace: author.delegated.scope,
        operation: REPORTS.capture,
      });
      await expect(host.commands.get({ key: entry!.idempotencyKey })).resolves.toMatchObject({
        state: "absent",
      });
      const { evidence, acknowledge } = await entry!.check();
      expect(evidence).toMatchObject({
        state: "accepted",
        outcome: "done",
        body: { state: "redacted", refs: [] },
        receipt: { scope: author.delegated.scope, refs: [], source: { installationId: owner.id } },
      });
      expect(evidence).not.toHaveProperty("decision");
      acknowledge!();
      expect(host.componentCommands.pending()).toEqual([]);
      await plugins.uninstall({ installationId: disabled.id, version: disabled.version });
    } finally {
      await host.close();
    }
  }, 30_000);

  it("reattaches the accepted component Use when its first grant response is lost", async () => {
    const panel = await fixture.packageNamed("flame.schedules");
    const component = panel.release.components.find(({ id }) => id === "schedules")!;
    const keys: (string | null)[] = [];
    let accepted: string | undefined;
    const host = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) !== "host.acquire") return response;
      keys.push(rpcCommandKey(init?.body));
      if (keys.length !== 1) return response;
      accepted = ((await response.json()) as { result: { value: Use } }).result.value.grant.id;
      throw new Error("lost grant after host admission");
    });
    try {
      const live = await openComponentRealm(
        fixture,
        { ...releaseID(panel), componentId: component.id, path: component.entry },
        { scope: "client", clientId: crypto.randomUUID() },
        { host },
      );
      try {
        expect(keys).toEqual([expect.any(String), keys[0]]);
        expect(live.use).toBe(accepted);
        const evidence = await host.commands.get({ key: keys[0]! });
        expect(evidence).toMatchObject({
          state: "accepted",
          body: { state: "redacted", refs: [{ type: "Use", id: accepted }] },
        });
        expect(evidence).not.toHaveProperty("decision");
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
        expect(sealed).toMatchObject({ ...request, sealed: true, outstanding: 0 });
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

  it("reports a provider refusal with the same source and outcome on delivery and lookup", async () => {
    const installed = await fixture.packageNamed("flame.deliverables");
    if (!installed?.enabled) throw new Error("the distribution did not enable Deliverables");
    const component = installed.release.components.find(({ id }) => id === "deliverables")!;
    let reply: unknown;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      if (new Headers(init?.headers).get(HTTP_HEADERS.method) === "plugins.call")
        reply = await response.clone().json();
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
      if (original?.state !== "recoverable")
        throw new Error("the original create was not retained");

      const decoderFailure = new Error("the recovering caller cannot read the result");
      await expect(
        original.recover(() => {
          throw decoderFailure;
        }),
      ).rejects.toBe(decoderFailure);
      const [resolution] = settlements;
      expect(settlements).toHaveLength(1);
      if (resolution?.type !== "confirmed")
        throw new Error("the originating view did not receive confirmation");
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

  it("keeps the independent release held by a vanished window across SIGKILL", async () => {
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
    const { session, grant, configurations } = window;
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
      executionId: grant.execution.id,
      releases: expect.arrayContaining([
        { installationId: installation.id, release: installation.selected.digest },
      ]),
    };
    function obligations(status: string) {
      const entry = { ...execution, status };
      return expect.arrayContaining([entry, { ...entry, useId: grant.id }]);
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
      executionId: background.grant.execution.id,
    };
    expect(await retention(background.session.id)).toEqual([
      { ...pendingExecution, status: "closing" },
    ]);
    expect(await retention()).toEqual(obligations("active"));
    await window.vanish();
    expect(await retention()).toEqual(obligations("closing"));
    await fixture.client.close();
    await fixture.killRuntimeProcess();
    await fixture.startRuntimeProcess();
    expect(await retention()).toEqual(obligations("unconfirmed"));
    expect(await retention(background.session.id)).toEqual([
      { ...pendingExecution, status: "unconfirmed" },
    ]);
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
  }, 60_000);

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
