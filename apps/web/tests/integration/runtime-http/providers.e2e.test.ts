import { beforeAll, describe, expect, it } from "vitest";
import {
  RpcError,
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
} from "@flame/runtime-client";
import { HTTP_HEADERS, type RunEvent } from "@flame/runtime-client/wire";
import { ProviderCredentialsDraft } from "../../../../../plugins/providers/component/draft";
import { ProviderSettings } from "../../../../../plugins/providers/component/settings";
import { readModelCatalog } from "@/features/providers/adapters/runtimeDataProviders";
import { createProviderGate } from "./fakeProvider";
import { collectRunEvents, originalOpeningEvents, within } from "./observation";
import { useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: providers", () => {
  let catalogFailure: AbortSignal | undefined;
  const fixture = useRuntimeFixture("providers", {
    packages: ["providers"],
    modelCatalogUnavailable: () => catalogFailure?.aborted === false,
  });

  beforeAll(async () => {
    await fixture.client.providers.update({
      provider: "anthropic",
      apiKey: { type: "set", value: "catalog-test-key" },
    });
  });

  it("keeps working models selectable when another configured catalog fails, then recovers on refresh", async ({
    signal,
  }) => {
    const client = fixture.client;
    const compatible = "openai-compatible";
    catalogFailure = signal;
    try {
      const partial = await readModelCatalog(client, signal);
      expect(partial.models.some((model) => model.provider === "anthropic")).toBe(true);
      expect(partial.failures.map(({ provider }) => provider)).toEqual([compatible]);
    } finally {
      catalogFailure = undefined;
    }
    const recovered = await readModelCatalog(client, signal);
    expect(recovered.failures).toEqual([]);
    expect(recovered.models).toContainEqual(
      expect.objectContaining({ provider: compatible, id: "e2e-model" }),
    );
  });

  it("applies provider credentials and model roles through the live resolvers", async () => {
    const providerId = "openai-compatible";
    await expect(fixture.client.providers.list()).resolves.toMatchObject({
      items: expect.arrayContaining([
        expect.objectContaining({
          id: providerId,
          requiresBaseUrl: true,
        }),
      ]),
    });
    await expect(fixture.client.models.list(providerId)).resolves.toMatchObject({
      items: [expect.objectContaining({ id: "e2e-model", provider: providerId })],
    });
    await expect(fixture.client.providers.test(providerId)).resolves.toEqual({
      outcome: "reachable",
    });

    const updated = await fixture.client.providers.update({
      provider: providerId,
      apiKey: { type: "set", value: "alpha-credential-omega" },
    });
    expect(updated).toMatchObject({
      id: providerId,
      credential: { masked: "al****ga", source: "stored" },
    });
    expect(updated.credential?.masked).not.toContain("alpha-credential-omega");
    await expect(fixture.client.providers.test(providerId)).resolves.toEqual({
      outcome: "reachable",
    });

    await fixture.client.providers.update({
      provider: providerId,
      baseUrl: { type: "clear" },
      apiKey: { type: "clear" },
    });
    try {
      await expect(fixture.client.providers.test(providerId)).resolves.toEqual({
        outcome: "notConfigured",
      });
      await expect(fixture.client.models.list(providerId)).rejects.toMatchObject({
        data: { type: "invalid_params" },
      });
    } finally {
      await fixture.client.providers.update({
        provider: providerId,
        baseUrl: { type: "set", value: fixture.providerBaseUrl },
      });
    }
    await expect(fixture.client.providers.test(providerId)).resolves.toEqual({
      outcome: "reachable",
    });

    const { models } = fixture.client;
    const utility = await models.role({ role: "utility" });
    const embedding = await models.role({ role: "embedding" });
    const choice = { provider: providerId, model: "e2e-model" };
    const selected = await models.setRole({ ...utility, model: choice });
    expect(selected).toEqual({ role: "utility", version: expect.any(String), model: choice });
    expect(selected.version).not.toBe(utility.version);
    await expect(models.role({ role: "utility" })).resolves.toEqual(selected);
    await expect(models.setRole({ ...utility, model: null })).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "version_conflict",
    );
    await expect(models.role({ role: "utility" })).resolves.toEqual(selected);
    await expect(models.setRole({ ...embedding, model: choice })).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.type === "model_unavailable",
    );
    await fixture.client.providers.update({
      provider: "openai",
      apiKey: { type: "set", value: "embedding-test-key" },
      baseUrl: { type: "set", value: fixture.providerBaseUrl },
    });
    const vectorModel = { provider: "openai", model: "e2e-embedding" };
    const vector = await models.setRole({ ...embedding, model: vectorModel });
    expect(vector).toEqual({ role: "embedding", version: expect.any(String), model: vectorModel });
    expect(vector.version).not.toBe(embedding.version);
    await expect(models.role({ role: "embedding" })).resolves.toEqual(vector);

    await fixture.client.providers.update({
      provider: "openai",
      apiKey: { type: "clear" },
    });
    await expect(models.role({ role: "embedding" })).resolves.toEqual(vector);
    const providersAfterClear = await fixture.client.providers.list();
    expect(
      providersAfterClear.items.find((provider) => provider.id === "openai")?.credential,
    ).toBeUndefined();
    await fixture.client.providers.update({
      provider: "openai",
      apiKey: { type: "set", value: "embedding-test-key" },
      baseUrl: { type: "set", value: fixture.providerBaseUrl },
    });

    for (const current of [selected, vector]) {
      const cleared = await models.setRole({ ...current, model: null });
      expect(cleared).toEqual({ role: current.role, version: expect.any(String), model: null });
      expect(cleared.version).not.toBe(current.version);
      await expect(models.role({ role: current.role })).resolves.toEqual(cleared);
    }
  }, 30_000);

  it("carries catalog reasoning capabilities and an exact effort into provider execution", async () => {
    const anthropicModels = await fixture.client.models.list("anthropic");
    expect(anthropicModels.items).toContainEqual(
      expect.objectContaining({
        id: "claude-opus-5-5",
        provider: "anthropic",
        capabilities: expect.objectContaining({
          reasoning: true,
          reasoningLevels: ["low", "medium", "high", "xhigh", "max"],
          reasoningDefaultLevel: "medium",
          inputModalities: expect.arrayContaining(["text", "image"]),
          outputModalities: expect.arrayContaining(["text"]),
        }),
      }),
    );

    const gate = createProviderGate("E2E_REASONING_SELECTION");
    fixture.providerGate = gate;
    try {
      const session = await fixture.client.sessions.create({
        workspaceId: fixture.workspaceId,
        title: "HTTP exact reasoning selection",
      });
      const sessionId = asSessionId(session.card.session.id);
      const model = {
        provider: "openai-compatible",
        model: "e2e-model",
        reasoningEffort: "medium",
      };
      const configured = await fixture.client.sessions.setDefaults({
        sessionId,
        version: session.defaults.version,
        model,
        maxModelCalls: 3,
      });
      expect(configured).toEqual({ version: expect.any(String), model, maxModelCalls: 3 });
      expect(configured.version).not.toBe(session.defaults.version);
      const started = await fixture.client.runs.start({
        sessionId: asSessionId(session.card.session.id),
        input: [{ type: "text", text: "E2E_REASONING_SELECTION reach the provider." }],
        provider: "openai-compatible",
        model: "e2e-model",
        reasoningEffort: "high",
      });
      await within(gate.arrived.promise, "the exact reasoning provider request");
      expect(gate.request?.reasoning_effort).toBe("high");
      const clearedLimit = await fixture.client.sessions.setDefaults({
        sessionId,
        version: configured.version,
        maxModelCalls: null,
      });
      expect(clearedLimit).toEqual({ version: expect.any(String), model });
      await expect(
        fixture.client.sessions.setDefaults({
          sessionId,
          version: configured.version,
          model: null,
        }),
      ).rejects.toSatisfy(
        (error: unknown) => error instanceof RpcError && error.data.type === "version_conflict",
      );
      gate.release.resolve();
      await expect(collectRunEvents(originalOpeningEvents(started))).resolves.toSatisfy(
        (events: RunEvent[]) => events.at(-1)?.event.type === "segment.finished",
      );
      await expect(fixture.client.sessions.get(sessionId)).resolves.toMatchObject({
        defaults: { ...clearedLimit, model },
        card: { session: { version: session.card.session.version } },
      });
      const cleared = await fixture.client.sessions.setDefaults({
        sessionId,
        version: clearedLimit.version,
        model: null,
      });
      expect(cleared).toEqual({ version: expect.any(String) });
      const refreshed = await fixture.client.sessions.get(sessionId);
      expect(refreshed.defaults).toEqual(cleared);
      expect(refreshed.defaults.model?.reasoningEffort).toBe(
        session.defaults.model?.reasoningEffort,
      );
      await expect(
        fixture.client.runs.get({
          sessionId: session.card.session.id,
          historyId: session.card.session.historyId,
          runId: asRunId(started.result.runId),
        }),
      ).resolves.toMatchObject({
        run: {
          model: { provider: "openai-compatible", model: "e2e-model", reasoningEffort: "high" },
          status: "finished",
        },
        options: { maxModelCalls: 3 },
        callsUsed: 1,
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("keeps later edits and the latest provider read while an earlier save is pending", async () => {
    const providerId = "openai";
    const initialAddress = fixture.providerBaseUrl;
    await fixture.client.providers.update({
      provider: providerId,
      baseUrl: { type: "set", value: initialAddress },
    });
    const readProvider = async () => {
      const provider = (await fixture.client.providers.list()).items.find(
        (candidate) => candidate.id === providerId,
      );
      if (!provider) throw new Error(`missing provider ${providerId}`);
      return provider;
    };
    const initial = await readProvider();
    const submittedAddress = new URL("/settings-save/v1", initialAddress).href;
    const concurrentAddress = new URL("/concurrent-settings-save/v1", initialAddress).href;
    const committed = Promise.withResolvers<void>();
    const release = Promise.withResolvers<void>();
    let held = false;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: fixture.baseUrl,
        fetch: async (input, init) => {
          const response = await globalThis.fetch(input, init);
          if (!held && new Headers(init?.headers).get(HTTP_HEADERS.method) === "providers.update") {
            held = true;
            committed.resolve();
            await release.promise;
          }
          return response;
        },
      }),
      { capabilities: () => fixture.negotiated },
    );
    const lifetime = new AbortController();
    const context = {
      runtime: client,
      component: { installationId: "providers", digest: "settings-test", componentId: "providers" },
      signal: lifetime.signal,
      track<P extends Promise<unknown>>(operation: (signal: AbortSignal) => P): P {
        lifetime.signal.throwIfAborted();
        return operation(lifetime.signal);
      },
    };
    const settings = new ProviderSettings({ ...context, runtimeIdentity: client });
    const submitted = ProviderCredentialsDraft.initial().withBaseURL(submittedAddress);
    const expectedRead = Promise.withResolvers<void>();
    const observedAddresses: string[] = [];
    const stopObserving = settings.subscribe(() => {
      const view = settings.getSnapshot().providers;
      const address = view.data?.find((provider) => provider.id === providerId)?.baseUrl;
      if (address !== undefined) observedAddresses.push(address);
      if (view.phase === "ready" && address === concurrentAddress) expectedRead.resolve();
    });
    settings.edit(context, initial, submitted);
    const saving = settings.save(context, initial, submitted);
    try {
      await within(committed.promise, "provider update acknowledgement");
      const saved = await readProvider();
      expect(saved.baseUrl).toBe(submittedAddress);
      settings.edit(context, initial, submitted.withBaseURL(initialAddress));
      const concurrent = await fixture.client.providers.update({
        provider: providerId,
        baseUrl: { type: "set", value: concurrentAddress },
      });
      settings.refreshRead(context, "providers");
      await within(expectedRead.promise, "the newer provider setting");
      release.resolve();
      await expect(saving).resolves.toBe(true);
      expect(observedAddresses).toContain(concurrentAddress);
      expect(observedAddresses).not.toContain(submittedAddress);

      const later = settings.getSnapshot().drafts.get(providerId);
      expect(later?.baseURL(concurrent)).toBe(initialAddress);
      if (!later) throw new Error("expected the later address edit");
      expect(later.dirty(concurrent)).toBe(true);
      await expect(settings.save(context, concurrent, later)).resolves.toBe(true);
      expect((await readProvider()).baseUrl).toBe(initialAddress);
    } finally {
      release.resolve();
      await saving;
      stopObserving();
      lifetime.abort();
      await client.close();
      await fixture.client.providers.update({
        provider: providerId,
        baseUrl: { type: "set", value: initialAddress },
      });
    }
  }, 30_000);
});
