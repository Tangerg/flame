import { expect } from "vitest";
import { componentRuntime } from "@flame/runtime-client";
import { componentExport } from "@flame/component-sdk/runtime-profile";
import { defineUnit, FrameError, Service } from "@frame/sdk";
import { connectRealm } from "@frame/runtime/browser";
import { acquireComponent, releaseComponent } from "@/features/plugins/adapters/componentLifetime";
import type { PluginAssetRequest, ComponentContext } from "@flame/runtime-client/wire";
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
    authority: session.authority,
    realm: session.id,
    proofCapacity: session.proofCapacity,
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
    load: async ({ unit, approvalToken }) => {
      const configuration = JSON.parse(unit.configurationJson);
      if (
        !configuration ||
        typeof configuration !== "object" ||
        !("componentId" in configuration) ||
        typeof configuration.componentId !== "string"
      )
        throw new Error("Missing planned component identity");
      configurations.push(configuration);
      const loader = delegate(`plan.${approvalToken}`);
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
  const { installationId, release, componentId } = asset;
  try {
    const request = { realmId: session.id, installationId, release, componentId, context };
    const admitted = await acquireComponent(
      () => options?.host ?? fixture.client,
      fixture.discovery.scope,
      request,
      credential,
      lifetime.signal,
    );
    const { grant } = admitted;
    expect(admitted).toMatchObject(request);
    const use = await realm.accept(grant);
    const client = await fixture.openBrowserClient(
      { credential, use: use.id },
      asset,
      undefined,
      options,
    );
    const access = componentRuntime(client, admitted.context);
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
    const releaseUse = () => releaseComponent(use, () => realm.flushProofs());
    return {
      client,
      access,
      delegated,
      use: use.id,
      session,
      configurations,
      grant,
      credential,
      releaseUse,
      async acquireChild(
        parentUseId: string,
        asset: PluginAssetRequest,
        context: ComponentContext,
      ) {
        const { installationId, release, componentId } = asset;
        const admitted = await acquireComponent(
          () => fixture.client,
          fixture.discovery.scope,
          { realmId: session.id, installationId, release, componentId, context, parentUseId },
          credential,
          lifetime.signal,
        );
        const child = await realm.accept(admitted.grant);
        const releaseChild = () => releaseComponent(child, () => realm.flushProofs());
        try {
          const client = await fixture.openBrowserClient({ credential, use: child.id }, asset);
          return {
            use: child.id,
            client,
            context: admitted.context,
            access: componentRuntime(client, admitted.context),
            async close() {
              try {
                await releaseChild();
              } finally {
                await client.close();
              }
            },
          };
        } catch (error) {
          await releaseChild();
          throw error;
        }
      },
      async close() {
        try {
          await releaseUse();
        } finally {
          await client.close();
          await realm.close();
        }
      },
      async vanish() {
        lifetime.abort();
        realm.disconnect();
        await client.close();
        await expect(realm.close()).rejects.toThrow();
      },
      async finishClose() {
        await realm.close();
        expect(realm.pendingProofs).toHaveLength(0);
      },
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
