import {
  addInstalledMemory,
  captureMemoryBinding,
  deleteInstalledMemory,
  readInstalledMemory,
} from "./memoryOperations";
import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it, onTestFinished } from "vitest";
import { componentExport, hostModuleProfile } from "@flame/component-sdk/runtime-profile";
import { defineUnit, FrameError, Service } from "@frame/sdk";
import { connectRealm } from "@frame/sdk/browser";
import { mutationSettlementIsUnknown, RpcError } from "@flame/runtime-client";
import { HTTP_HEADERS, type PluginBrowserSession } from "@flame/runtime-client/wire";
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
    for (const role of ["files", "worktrees"]) {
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
      "plugins", "retire-command", "--request", JSON.stringify(request),
    ]).done;
    expect(code, stderr).toBe(0);
    expect(stderr).toBe("");
    await expect(fixture.client.plugins.getCommand(request)).rejects.toMatchObject({
      data: { type: "plugin_command_retired" },
    });
  });

  it("admits plugins after SIGKILL while a vanished window still holds a component", async () => {
    const installation = (await fixture.client.plugins.list()).data.find(
      (item) => item.selected.name === "flame.trajectory",
    )!;
    const entry = installation.selected.components.find((value) => value.id === "trajectory")!;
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
    const restored = (await fixture.client.plugins.list()).data.find(
      (item) => item.id === installation.id,
    );
    expect(restored?.presentation).toBe("admitted");
  }, 60_000);

  it("reads the shipped Memory backend page and resumes private facts after withdrawal", async () => {
    const installation = fixture.initialManagedInstallation("memory");
    const binding = await captureMemoryBinding(fixture.client);
    const release = { installationId: installation.id, digest: installation.selected.digest };
    const component = installation.selected.components[0]!;
    const resourceRequest = { ...release, componentId: component.id, path: component.entry };
    const workspace = { path: fixture.root };
    const created = await addInstalledMemory(fixture.client, binding, {
      scope: "project",
      cwd: workspace.path,
      content: "Memory page canonical ownership fixture",
    });
    try {
      const readMemory = () =>
        readInstalledMemory(fixture.client, binding, "project", workspace.path);
      expect(await readMemory()).toContainEqual(created);
      expect(component.scope).toBe("client");
      expect(
        Buffer.from((await fixture.client.plugins.readResource(resourceRequest)).body, "base64"),
      ).toEqual(await readFile(join(fixture.shippedPluginsDirectory, "memory", component.entry)));
      await fixture.client.plugins.setEnablement({
        installationId: installation.id,
        enabled: false,
      });
      try {
        await expect(fixture.client.plugins.readResource(resourceRequest)).rejects.toMatchObject({
          code: -32042,
        });
        await expect(readMemory()).rejects.toMatchObject({ data: { type: "plugin_disabled" } });
      } finally {
        await fixture.client.plugins.setEnablement({
          installationId: installation.id,
          enabled: true,
        });
      }

      expect(await readMemory()).toContainEqual(created);
    } finally {
      await deleteInstalledMemory(fixture.client, binding, created.id, created.revision);
    }
  }, 30_000);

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
