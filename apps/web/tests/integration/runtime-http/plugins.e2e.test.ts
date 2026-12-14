import { cp, readFile } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it, onTestFinished } from "vitest";
import { componentExport, hostModuleProfile } from "@flame/component-sdk/runtime-profile";
import { defineUnit, FrameError, Lifetime, Service } from "@frame/sdk";
import { connectRealm } from "@frame/sdk/browser";
import {
  mutationSettlementIsUnknown,
  RpcError,
  type PluginCommandChange,
  type PluginRecoveryResolution,
} from "@flame/runtime-client";
import { HTTP_HEADERS, type PluginBrowserSession } from "@flame/runtime-client/wire";
import { trackComponentWork } from "@/features/plugins/adapters/componentLifetime";
import { METHODS } from "../../../../../plugins/deliverables/contracts/methods";
import { bindDeliverableOperations } from "../../../../../plugins/deliverables/component/operations";
import type { Revision } from "../../../../../plugins/deliverables/component/types";
import { faultUnaryResponse } from "./transportFaults";
import { operationBinding } from "@/features/plugins/adapters/packages";
import { useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: plugins", () => {
  const fixture = useRuntimeFixture("plugins", { packages: "all" });

  it("admits the shipped portable package through the shared client and revokes its reads", async () => {
    await expect(fixture.client.plugins.install({ source: "relative/package" })).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "invalid_params",
    );
    const { data: packages } = await fixture.client.plugins.list();
    const workspaceViews = packages
      .filter((item) => item.enabled)
      .flatMap((item) => item.selected.components)
      .filter((entry) => entry.placement === "workspaceView" && entry.scope === "workspace");
    for (const role of ["files", "worktrees", "diff"]) {
      expect(workspaceViews.filter((view) => view.material === role)).toHaveLength(1);
    }
    const defaultTrajectory = packages.find((item) => item.selected.name === "flame.trajectory")!;
    await fixture.client.plugins.setEnablement({
      installationId: defaultTrajectory.id,
      enabled: false,
    });
    const target = await fixture.client.plugins.install({
      source: join(fixture.shippedPluginsDirectory, "trajectory"),
    });
    const reader = fixture.createSharedClient();
    try {
      const installed = await fixture.getInstallation(target.installationId);
      expect(installed.selected.digest).toBe(target.digest);
      expect(installed.enabled).toBe(false);
      expect(installed.selected.diagnostics).toEqual([]);
      expect(installed.selected.themes).toHaveLength(1);
      expect(installed.selected.skills).toHaveLength(1);
      await fixture.client.plugins.setEnablement({ installationId: installed.id, enabled: true });
      const component = installed.selected.components.find((value) => value.id === "trajectory")!;
      expect(component).toMatchObject({
        scope: "session",
        placement: "workspaceView",
        material: "trajectory",
      });
      const effect = installed.selected.components.find(
        (value) => value.placement === "clientEffect",
      )!;
      expect(effect).toMatchObject({
        id: "session-transfers",
        scope: "client",
        export: "SessionTransfers",
      });
      const resourceRequest = { ...target, componentId: component.id, path: component.entry };
      const resource = await fixture.client.plugins.readResource(resourceRequest);
      expect(Buffer.from(resource.body, "base64")).toEqual(
        await readFile(join(fixture.shippedPluginsDirectory, "trajectory", component.entry)),
      );
      await expect(
        fixture.client.plugins.readResource({
          ...target,
          componentId: effect.id,
          path: effect.entry,
        }),
      ).resolves.toEqual(resource);
      const session = await fixture.client.sessions.create({
        workspace: { path: fixture.root },
        title: "Package evidence",
      });
      const query = { sessionId: session.id, includeDescendants: true, limit: 1 };
      const trajectory = await reader.sessions.trajectory(query);
      expect(trajectory.data).toEqual([]);
      const skills = await fixture.client.workspace({ path: fixture.root }).skills.listDiscovered();
      expect(skills.skills).toContainEqual(
        expect.objectContaining({
          name: "inspect-history",
          scope: "installation",
          installation: expect.objectContaining({
            installationId: installed.id,
            digest: target.digest,
          }),
        }),
      );
      await fixture.client.plugins.setEnablement({ installationId: installed.id, enabled: false });
      await expect(fixture.client.plugins.readResource(resourceRequest)).rejects.toMatchObject({
        code: -32042,
      });
      expect(await reader.sessions.trajectory(query)).toEqual(trajectory);
      const revokedSkills = await fixture.client
        .workspace({ path: fixture.root })
        .skills.listDiscovered();
      expect(
        revokedSkills.skills.some((skill) => skill.installation?.installationId === installed.id),
      ).toBe(false);
    } finally {
      await reader.close();
      await fixture.client.plugins.uninstall(target.installationId);
      await fixture.client.plugins.setEnablement({
        installationId: defaultTrajectory.id,
        enabled: true,
      });
    }
  }, 30_000);

  it("reads only the exact enabled installed locale catalog without executable contributions", async () => {
    const installation = (await fixture.client.plugins.list()).data.find(
      (value) => value.selected.name === "flame.locale.ja",
    );
    if (!installation) throw new Error("the shipped Japanese locale is unavailable");
    expect(installation.selected.locales).toEqual([{ tag: "ja", title: "日本語" }]);
    expect(installation.selected.components).toEqual([]);
    expect(installation.selected.servers).toEqual([]);
    expect(installation.selected.contributions).toEqual([]);
    const request = {
      installationId: installation.id,
      digest: installation.selected.digest,
      tag: "ja",
    };
    const messages = JSON.parse(
      await readFile(
        join(fixture.shippedPluginsDirectory, "locale-ja", "io.github.tangerg.flame/messages.json"),
        "utf8",
      ),
    );
    await expect(fixture.client.plugins.readLocale(request)).resolves.toEqual({ messages });
    await expect(
      fixture.client.plugins.readLocale({ ...request, digest: "f".repeat(64) }),
    ).rejects.toMatchObject({
      data: { type: "plugin_stale" },
    });
    await expect(
      fixture.client.plugins.readLocale({ ...request, tag: "ko" }),
    ).rejects.toMatchObject({
      data: { type: "plugin_not_found" },
    });
    await fixture.client.plugins.setEnablement({ installationId: installation.id, enabled: false });
    try {
      await expect(fixture.client.plugins.readLocale(request)).rejects.toMatchObject({
        data: { type: "plugin_disabled" },
      });
    } finally {
      await fixture.client.plugins.setEnablement({
        installationId: installation.id,
        enabled: true,
      });
    }
    await expect(fixture.client.plugins.readLocale(request)).resolves.toEqual({ messages });
  }, 30_000);

  it("recovers a lost browser realm acknowledgement through its original operation", async () => {
    const opening = {
      operationId: crypto.randomUUID(),
      resumeToken: crypto.randomUUID() + crypto.randomUUID(),
    };
    const requestKeys: (string | null)[] = [];
    let original: PluginBrowserSession | undefined;
    const client = fixture.createRuntimeClient(async (url, init) => {
      const response = await fetch(url, init);
      const headers = new Headers(init?.headers);
      if (headers.get(HTTP_HEADERS.method) !== "plugins.openBrowserRealm") return response;
      requestKeys.push(headers.get(HTTP_HEADERS.idempotencyKey));
      if (requestKeys.length > 1) return response;
      original = ((await response.json()) as { result: PluginBrowserSession }).result;
      throw new Error("injected loss after the browser realm opened");
    });
    try {
      await expect(client.plugins.openBrowserRealm(opening)).rejects.toSatisfy(
        mutationSettlementIsUnknown,
      );
      expect(typeof original?.realm).toBe("string");
      const recovered = await client.plugins.openBrowserRealm(opening);
      expect(recovered.realm).toEqual(original?.realm);
      expect(requestKeys).toEqual([null, null]);
      expect(client.runtime.pendingCommands()).toEqual([]);
      const response = await fixture.postRPC("plugins.openBrowserRealm", opening, {
        [HTTP_HEADERS.idempotencyKey]: crypto.randomUUID(),
      });
      await expect(response.json()).resolves.toMatchObject({
        error: { data: { problem: { type: "invalid_params" } } },
      });
      await expect(client.queryJSON("plugins.openBrowserRealm", opening)).rejects.toThrow(
        "exact JSON delivery requires a unary query result",
      );
      await client.plugins.closeBrowserRealm({ credential: recovered.credential });
      await client.plugins.closeBrowserRealm({ credential: recovered.credential });
    } finally {
      await client.close();
      if (original)
        await fixture.client.plugins.closeBrowserRealm({ credential: original.credential });
    }
  });

  it("retires an original plugin command from the CLI without creating another identity", async () => {
    const request = {
      namespace: fixture.negotiated.limits.idempotency.namespace,
      key: crypto.randomUUID(),
    };
    const { code, stderr } = await fixture.startCLI([
      "plugins",
      "retire-command",
      "--request",
      JSON.stringify(request),
    ]).done;
    expect(code, stderr).toBe(0);
    expect(stderr).toBe("");
    await expect(fixture.client.plugins.getCommand(request)).rejects.toMatchObject({
      data: { type: "plugin_command_retired" },
    });
  });

  it("delivers the committed revision to the original matching view after recovery", async () => {
    const installed = (await fixture.client.plugins.list()).data.find(
      ({ selected }) => selected.name === "flame.deliverables",
    );
    if (!installed?.enabled) throw new Error("the distribution did not enable Deliverables");
    const component = installed.selected.components.find(({ id }) => id === "deliverables")!;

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
    const bundled = (await fixture.client.plugins.list()).data.find(
      (item) => item.selected.name === "flame.usage",
    )!;
    const entry = bundled.selected.components.find(({ id }) => id === "usage")!;
    const read = (installationId: string) =>
      fixture.client.plugins.readResource({
        installationId,
        digest: bundled.selected.digest,
        componentId: entry.id,
        path: entry.entry,
      });
    const expected = await read(bundled.id);
    expect(expected.body).not.toBe("");
    const source = join(fixture.root, "independent-usage");
    await cp(join(fixture.shippedPluginsDirectory, "usage"), source, { recursive: true });
    const target = await fixture.client.plugins.install({ source });
    const installation = await fixture.getInstallation(target.installationId);
    expect(installation.id).not.toBe(bundled.id);
    expect(installation.source).not.toBe(bundled.source);
    expect(installation.selected).toEqual(bundled.selected);
    expect(target.digest).toBe(bundled.selected.digest);
    await fixture.client.plugins.setEnablement({ installationId: installation.id, enabled: true });
    await expect(read(installation.id)).resolves.toEqual(expected);
    await fixture.client.plugins.setEnablement({ installationId: bundled.id, enabled: false });
    await expect(read(installation.id)).resolves.toEqual(expected);
    const session = await fixture.client.plugins.openBrowserRealm({
      operationId: crypto.randomUUID(),
      resumeToken: crypto.randomUUID() + crypto.randomUUID(),
    });
    const window = new AbortController();
    const contract = new Service(session.componentContract);
    const configurations: unknown[] = [];
    const realm = connectRealm({
      authority: session.authority,
      realm: session.realm,
      proofCapacity: session.proofCapacity,
      transport: {
        endpoint: new URL(session.controlEndpoint, fixture.baseUrl).href,
        credential: session.credential,
        maximumMessageBytes: session.maximumMessageBytes,
        fetch: (input, init) =>
          fetch(input, {
            ...init,
            signal: init?.signal ? AbortSignal.any([window.signal, init.signal]) : window.signal,
          }),
      },
      modules: { maximumBytes: session.maximumMessageBytes },
      preparationCapacity: session.preparationCapacity,
      onError: (error) => {
        if (!window.signal.aborted) throw error;
      },
      load: ({ unit }) => {
        configurations.push(JSON.parse(unit.configurationJson));
        return defineUnit({
          id: unit.source.unitId,
          imports: {},
          exports: { [componentExport]: contract },
          setup: () => ({ [componentExport]: () => null }),
        });
      },
      remote: () => {
        throw new FrameError("contract_mismatch", "components declare no portable imports");
      },
    });
    onTestFinished(async () => {
      if (!window.signal.aborted) await realm.close();
    });
    const grant = await fixture.client.plugins.acquireComponent({
      installationId: installation.id,
      digest: installation.selected.digest,
      componentId: entry.id,
      operationId: crypto.randomUUID(),
      realm: session.realm,
    });
    await realm.accept(grant);
    expect(configurations).toContainEqual({
      componentId: entry.id,
      export: entry.export,
      moduleProfile: hostModuleProfile,
      sharedModules: expect.arrayContaining(["@flame/component-sdk"]),
    });
    const execution = {
      realm: session.realm,
      executionId: grant.execution.id,
      releases: expect.arrayContaining([
        { installationId: installation.id, digest: installation.selected.digest },
      ]),
    };
    const obligations = [execution, { ...execution, useId: grant.id }];
    expect((await fixture.client.plugins.listBrowserRetention()).data).toEqual(
      expect.arrayContaining(obligations),
    );
    // A closed or reloaded window sends no exit proof for the component it held.
    window.abort();
    realm.disconnect();
    await expect(realm.close()).rejects.toThrow();

    await fixture.client.close();
    await fixture.killRuntimeProcess();
    await fixture.startRuntimeProcess();

    expect((await fixture.client.plugins.listBrowserRetention()).data).toEqual(
      expect.arrayContaining(obligations),
    );
    const readiness = await fetch(`${fixture.baseUrl}/v2/health/ready`);
    expect(await readiness.json()).toMatchObject({ checks: { plugins: "ok" } });
    const restored = (await fixture.client.plugins.list()).data;
    expect(restored.find(({ id }) => id === installation.id)?.presentation).toBe("admitted");
    expect(restored.find(({ id }) => id === bundled.id)?.enabled).toBe(false);
    await expect(read(installation.id)).resolves.toEqual(expected);
    await fixture.client.plugins.uninstall(installation.id);
    await fixture.client.plugins.setEnablement({ installationId: bundled.id, enabled: true });
  }, 60_000);

  it("does not reserve an idempotency key for a change notice", async () => {
    const send = async (method: string, params: object, key?: string) => {
      const response = await fetch(`${fixture.baseUrl}/v2/rpc`, {
        method: "POST",
        headers: {
          Accept: "application/json",
          "Content-Type": "application/json",
          ...(key === undefined ? {} : { "Idempotency-Key": key }),
        },
        body: JSON.stringify({ jsonrpc: "2.0", id: method, method, params }),
      });
      expect(response.status).toBe(200);
      return response.json();
    };

    const key = "transient-plugin-change";
    const change = { contribution: "filewatch-operations" };
    const notice = await send("plugins.notifyChange", change, key);
    const title = "Session with an unclaimed key";
    await expect(
      send("sessions.create", { workspace: { path: fixture.root }, title }, key),
    ).resolves.toMatchObject({ result: { title } });
    expect(notice).toMatchObject({ error: { data: { problem: { type: "invalid_params" } } } });
    await expect(send("plugins.notifyChange", change)).resolves.toMatchObject({
      error: { data: { problem: { type: "plugin_unavailable" } } },
    });
  });
});
