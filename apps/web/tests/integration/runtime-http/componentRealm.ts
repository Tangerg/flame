import { expect } from "vitest";
import { componentRuntime } from "@flame/runtime-client";
import { componentExport } from "@flame/component-sdk/runtime-profile";
import { defineUnit, FrameError, Service } from "@frame/sdk";
import { connectRealm } from "@frame/runtime/browser";
import { releaseComponent } from "@/features/plugins/adapters/componentLifetime";
import type {
  AcquireComponentRequest,
  ComponentContext,
  PluginAssetRequest,
  Use,
} from "@flame/runtime-client/wire";
import type { useRuntimeFixture } from "./fixture";

type Fixture = ReturnType<typeof useRuntimeFixture>;

export async function openComponentRealm(
  fixture: Fixture,
  asset: PluginAssetRequest,
  context: ComponentContext,
  options?: Parameters<Fixture["openBrowserClient"]>[3] & { host?: Fixture["client"] },
) {
  const resumeToken = crypto.randomUUID() + crypto.randomUUID();
  const { realm: session, credential } = await fixture.client.host.openRealm(
    { resumeToken },
    { idempotencyKey: crypto.randomUUID() },
  );
  const lifetime = new AbortController();
  const contract = new Service(session.componentContract);
  const configurations: unknown[] = [];
  const sealKey = crypto.randomUUID();
  let controlCredential = credential;
  const delegate = (use: string) => fixture.createRuntimeClient(undefined, { credential, use });
  const realm = connectRealm({
    transport: {
      endpoint: new URL(session.controlEndpoint, fixture.baseUrl).href,
      credential,
      maximumMessageBytes: session.maximumMessageBytes,
      fetch: (input, init) =>
        fetch(input, {
          ...init,
          redirect: "error",
          signal: init?.signal ? AbortSignal.any([lifetime.signal, init.signal]) : lifetime.signal,
        }),
    },
    modules: { maximumBytes: session.maximumMessageBytes },
    preparationCapacity: session.preparationCapacity,
    onError: (error) => {
      if (!lifetime.signal.aborted) throw error;
    },
    seal: async () => {
      await fixture.client.host.seal(
        { realmId: session.id },
        { credential: controlCredential, idempotencyKey: sealKey },
      );
    },
    resume: async () => {
      const resumed = await fixture.client.host.openRealm(
        { resumeToken, resumeRealmId: session.id },
        { idempotencyKey: crypto.randomUUID() },
      );
      controlCredential = resumed.credential;
      return {
        endpoint: new URL(resumed.realm.controlEndpoint, fixture.baseUrl).href,
        credential: controlCredential,
        maximumMessageBytes: resumed.realm.maximumMessageBytes,
      };
    },
    load: async ({ unit, executionId }) => {
      const configuration = JSON.parse(unit.configurationJson);
      if (
        !configuration ||
        typeof configuration !== "object" ||
        !("componentId" in configuration) ||
        typeof configuration.componentId !== "string"
      ) {
        throw new Error("Missing planned component identity");
      }
      configurations.push(configuration);
      const loader = delegate(`plan.${executionId}`);
      try {
        const module = await loader.plugins.asset({
          installationId: unit.source.installationId,
          release: unit.source.release,
          componentId: configuration.componentId,
          path: unit.module.path,
        });
        expect(module).toMatchObject({ purpose: "module", sha256: unit.module.digest });
        expect((await loader.content.read(module)).length).toBeGreaterThan(0);
        await expect(fixture.client.content.read(module)).rejects.toMatchObject({ status: 410 });
      } finally {
        await loader.close();
      }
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
  const host = options?.host ?? fixture.client;
  const acquire = async (request: Omit<AcquireComponentRequest, "command">) => {
    let admitted!: Use;
    const use = await realm.acquireFrom(async (command, signal) => {
      admitted = await host.host.acquire(
        { ...request, command },
        { credential, idempotencyKey: crypto.randomUUID(), signal },
      );
      return admitted.acquired;
    }, lifetime.signal);
    return { ...admitted, use, release: () => releaseComponent(use, () => realm.flush()) };
  };
  const { installationId, release, componentId } = asset;
  try {
    const opened = await acquire({
      realmId: session.id,
      installationId,
      release,
      componentId,
      context,
    });
    const { acquired } = opened;
    expect(opened.context).toEqual(context);
    const client = await fixture.openBrowserClient(
      { credential, use: acquired.id },
      asset,
      undefined,
      options,
    );
    const access = componentRuntime(client, opened.context);
    const disconnect = async () => {
      lifetime.abort();
      await client.close();
    };
    const delegated = await client.runtime.describe();
    expect(client.componentMethods).toEqual(delegated.methods);
    expect(delegated.scope).not.toEqual(fixture.discovery.scope);
    expect(delegated.actor).toMatchObject({
      kind: "component",
      id: componentId,
      source: { installationId, release, contributionId: componentId },
    });
    expect(delegated.methods).not.toContain("plugins.install");
    expect(delegated.methods).not.toContain("host.acquire");
    return {
      client,
      access,
      delegated,
      use: acquired.id,
      executionId: acquired.owner.executionId,
      session,
      configurations,
      credential,
      releaseUse: opened.release,
      flush: () => realm.flush(),
      async acquireChild(
        parentUseId: string,
        asset: PluginAssetRequest,
        context: ComponentContext,
      ) {
        const { installationId, release, componentId } = asset;
        const child = await acquire({
          realmId: session.id,
          installationId,
          release,
          componentId,
          context,
          parentUseId,
        });
        const { id } = child.acquired;
        try {
          const client = await fixture.openBrowserClient({ credential, use: id }, asset);
          return {
            use: id,
            client,
            context: child.context,
            access: componentRuntime(client, child.context),
            async close() {
              try {
                await child.release();
              } finally {
                await client.close();
              }
            },
          };
        } catch (error) {
          await child.release();
          throw error;
        }
      },
      async close() {
        try {
          await opened.release();
        } finally {
          await client.close();
          await realm.close();
        }
      },
      async vanish() {
        await disconnect();
        await expect(realm.close()).rejects.toThrow();
      },
      // The browser ends every connection of a page it takes away, except the goodbye.
      async unload() {
        await disconnect();
        return fixture.client.host.seal(
          { realmId: session.id, documentDestroyed: true },
          { credential, idempotencyKey: crypto.randomUUID() },
        );
      },
      finishClose: () => realm.close(),
    };
  } catch (error) {
    await realm.close();
    throw error;
  }
}

export async function readComponentModule(
  fixture: Fixture,
  asset: PluginAssetRequest,
  context: ComponentContext,
) {
  const opened = await openComponentRealm(fixture, asset, context);
  try {
    const content = await opened.client.plugins.asset(asset);
    expect(content.purpose).toBe("module");
    return await opened.client.content.read(content);
  } finally {
    await opened.close();
  }
}
