import { beforeAll, describe, expect, it } from "vitest";
import {
  RpcError,
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
} from "@flame/runtime-client";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { ProviderCredentialsDraft } from "../../../../../plugins/providers/component/draft";
import { ProviderSettings } from "../../../../../plugins/providers/component/settings";
import { readModelCatalog } from "@/features/providers/adapters/runtimeDataProviders";
import { readFile } from "node:fs/promises";
import { installationTarget } from "@/features/plugins/adapters/packages";
import { createProviderGate, type ModelCatalogFault } from "./fakeProvider";
import {
  awaitRun,
  within,
  providerTarget,
  watchCatalog,
  nextSingleSessionChange,
  catalogBeforeSessionChange,
} from "./observation";
import { useRuntimeFixture } from "./fixture";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: providers", () => {
  let catalogReads = 0;
  let holdProbe:
    { entered: PromiseWithResolvers<void>; gate: PromiseWithResolvers<void> } | undefined;
  let catalogFailure: ModelCatalogFault | undefined;
  const fixture = useRuntimeFixture("providers", {
    packages: ["providers"],
    modelCatalogFault: async () => {
      catalogReads++;
      if (holdProbe) {
        holdProbe.entered.resolve();
        await holdProbe.gate.promise;
      }
      return catalogFailure;
    },
  });

  beforeAll(async () => {
    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, "anthropic")),
      credential: { op: "set", value: "catalog-test-key" },
    });
  });

  it("keeps a retired key closed when its original probe arrives late", async () => {
    const key = crypto.randomUUID();
    const target = await providerTarget(fixture.client, "openai-compatible");
    const before = catalogReads;
    const retirement = await fixture.postRPC(
      "commands.retire",
      { key },
      { commandKey: crypto.randomUUID() },
    );
    expect(await retirement.json()).toMatchObject({
      result: { state: "done", value: { key, prior: "absent" } },
    });
    const late = await fixture.postRPC("providers.test", target, { commandKey: key });
    expect(await late.json()).toMatchObject({
      error: { data: { code: "command_retired", recorded: true } },
    });
    expect(catalogReads).toBe(before);
    await expect(fixture.client.commands.get({ key })).resolves.toMatchObject({ state: "retired" });
  });

  it.each(["zero", "bounded"])(
    "preserves admission for %s wait and concurrent provider probes",
    async (budget) => {
      const key = crypto.randomUUID();
      const target = await providerTarget(fixture.client, "openai-compatible");
      const before = catalogReads;
      const probe = (waitMs: number) =>
        fixture
          .postRPC("providers.test", { ...target, _command: { key, waitMs } })
          .then((response) => response.json());
      const gate = Promise.withResolvers<void>();
      const entered = Promise.withResolvers<void>();
      holdProbe = { entered, gate };
      try {
        const original = probe(budget === "zero" ? 0 : fixture.discovery.limits.waitMs);
        await within(entered.promise, "provider entered the admitted probe");
        if (budget === "zero") {
          expect(
            await within(original, "probe acceptance without the provider response"),
          ).toMatchObject({
            result: { state: "pending", receipt: { method: "providers.test", key } },
          });
        }
        const pending = await fixture.client.commands.get({ key });
        const receipt = pending.receipt;
        expect(receipt).toMatchObject({ method: "providers.test", key });
        if (budget === "zero") expect(await original).toHaveProperty("result.receipt", receipt);
        expect(await within(probe(0), "pending same-key request")).toMatchObject({
          result: { state: "pending", receipt },
        });
        expect(pending).toMatchObject({
          state: "accepted",
          outcome: "pending",
          receipt,
        });
        gate.resolve();
        const completed = await fixture.client.commands.get({
          key,
          waitMs: Math.min(5000, fixture.discovery.limits.waitMs),
        });
        expect(completed).toMatchObject({
          state: "accepted",
          outcome: "done",
          receipt,
          decision: { state: "done", value: { state: "reachable" } },
        });
        if (budget === "bounded")
          expect(await original).toMatchObject({ result: completed.decision });
        expect(await probe(0)).toMatchObject({ result: completed.decision });
        expect(catalogReads - before).toBe(1);
      } finally {
        gate.resolve();
        holdProbe = undefined;
      }
    },
    30000,
  );

  it("rejects mixed credential instructions and unknown handles before changing a provider", async () => {
    const target = await providerTarget(fixture.client, "openai-compatible");
    for (const credential of [
      { op: "reference", value: "not-a-handle" },
      { op: "reference", secretId: "other", value: "mixed" },
      { op: "set", secretId: "other", value: "mixed" },
      { op: "clear", secretId: "unused" },
    ]) {
      const response = await fixture.postRPC(
        "providers.update",
        { ...target, credential },
        { commandKey: crypto.randomUUID() },
      );
      expect(await response.json()).toMatchObject({ error: { data: { code: "invalid_params" } } });
    }
    await expect(
      fixture.client.providers.update({
        ...target,
        credential: { op: "reference", secretId: "undeclared" },
      }),
    ).rejects.toMatchObject({ data: { code: "secret_invalid" } });
    expect(await providerTarget(fixture.client, "openai-compatible")).toEqual(target);
  });

  it("retains saved configuration and isolates catalog failures across provider selections", async () => {
    const { providers, bindings, models } = fixture.client;
    const provider = "openai-compatible";
    const role = "flame.model-provider.v1/" + provider;
    const [choice] = await bindings.roles({ role }).autoPagingToArray();
    if (!choice?.resolved) throw new Error("missing model adapter");
    const read = async () => (await providers.list({ provider })).items[0]!;
    const original = await read();
    expect(original.configured).toBe(true);
    const cleared = await bindings.choose({ role, version: choice.version, selected: null });
    try {
      const unavailable = await read();
      expect(unavailable).toMatchObject({
        id: provider,
        profile: null,
        baseUrl: original.baseUrl,
        credential: original.credential,
        configured: false,
        enabled: original.enabled,
      });
      expect(unavailable.version).not.toBe(original.version);
      await expect(models.list({ provider })).rejects.toMatchObject({
        data: { code: "catalog_unavailable" },
      });
      await expect(models.list({ provider: "missing-provider" })).rejects.toMatchObject({
        data: { code: "invalid_params" },
      });
      const other = (await providers.list({ provider: "anthropic" })).items[0]!;
      expect(other.profile).not.toBeNull();
      await expect(models.list({ provider: other.id })).resolves.toMatchObject({
        items: expect.arrayContaining([expect.objectContaining({ provider: other.id })]),
      });
    } finally {
      await bindings.choose({ role, version: cleared.version, selected: choice.resolved });
    }
    await expect(read()).resolves.toEqual(original);
  });

  it("distinguishes rejected configuration from an admitted probe and preserves both across recovery", async () => {
    const { providers, plugins, models, commands, sessions } = fixture.client;
    const provider = "openai-compatible";
    const model = { provider, model: "e2e-model" };
    const adapter = await fixture.packageNamed("flame.providers");
    const disabled = await plugins.setEnabled({ ...installationTarget(adapter), enabled: false });
    const fresh = await providerTarget(fixture.client, provider);
    const role = await models.role({ role: "utility" });
    const scenarios = [
      { method: "providers.update", input: { ...fresh, enabled: true }, key: crypto.randomUUID() },
      { method: "models.setRole", input: { ...role, model }, key: crypto.randomUUID() },
      { method: "providers.test", input: fresh, key: crypto.randomUUID() },
    ] as const;
    const catalogProblem = { code: "catalog_unavailable", recovery: "wait" };
    const check = async () => {
      for (const { method, input, key } of scenarios) {
        const response = await fixture.postRPC(method, {
          ...input,
          _command: { key, waitMs: fixture.discovery.limits.waitMs },
        });
        const reply: unknown = await response.json();
        const original = await commands.get({ key });
        if (method === "providers.test") {
          const decision = { state: "failed", failure: catalogProblem, receipt: { method, key } };
          expect(reply).toMatchObject({ result: decision });
          expect(original).toMatchObject({ state: "accepted", outcome: "failed", decision });
        } else {
          const refusal = { ...catalogProblem, recorded: true };
          expect(reply).toMatchObject({ error: { data: refusal } });
          expect(original).toMatchObject({ state: "rejected", rejection: refusal });
        }
      }
    };
    try {
      await check();
      const schema = JSON.parse(
        await readFile(
          new URL("../../../../../runtime/contract/openrpc.json", import.meta.url),
          "utf8",
        ),
      ) as { methods: { name: string; errors?: { message: string }[] }[] };
      for (const { method } of scenarios)
        expect(schema.methods.find((entry) => entry.name === method)?.errors).toContainEqual(
          expect.objectContaining({
            message: catalogProblem.code,
            "x-flame-recovery": catalogProblem.recovery,
          }),
        );
    } finally {
      await plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
    await check();
    const { events } = await watchCatalog(fixture.client, {
      topics: [{ name: "models" }, { name: "settings" }, { name: "sessions" }],
    });
    const changedCatalogs = async () => {
      const marker = await sessions.create({ workspaceId: fixture.workspaceId });
      return catalogBeforeSessionChange(events, marker.card.session.id);
    };
    await providers.update({ ...(await providerTarget(fixture.client, provider)), enabled: true });
    expect(await changedCatalogs()).toEqual(["models"]);
    const selected = await models.setRole({ ...role, model });
    try {
      expect(await changedCatalogs()).toEqual(["models"]);
      await expect(
        providers.test(await providerTarget(fixture.client, provider)),
      ).resolves.toMatchObject({ state: "reachable" });
    } finally {
      await models.setRole({ ...role, version: selected.version });
    }
  }, 30_000);

  it("keeps catalog validation separate from authentication probe outcomes", async () => {
    const { models, providers, commands } = fixture.client;
    const provider = "openai-compatible";
    try {
      catalogFailure = "invalid";
      await expect(models.list({ provider })).rejects.toMatchObject({
        data: { code: "catalog_unavailable" },
      });
      catalogFailure = 401;
      const target = await providerTarget(fixture.client, provider);
      for (const request of [target, { ...target, model: "e2e-model" }]) {
        const probe = providers.test(request);
        await expect(probe).resolves.toMatchObject({ state: "invalidCredentials" });
        await expect(commands.get({ key: probe.idempotencyKey })).resolves.toMatchObject({
          state: "accepted",
          decision: { state: "done", value: { state: "invalidCredentials" } },
        });
      }
    } finally {
      catalogFailure = undefined;
    }
  });

  it("pins the catalog filters and replays a probe without contacting the provider twice", async () => {
    const { providers, models } = fixture.client;
    const first = await providers.list({ enabled: true, limit: 1 });
    expect(first.next).toBeTruthy();
    expect(first.items).toHaveLength(1);
    await expect(providers.list({ enabled: false, cursor: first.next })).rejects.toMatchObject({
      data: { code: "cursor_invalid" },
    });
    const rows = await providers.list({ enabled: true, limit: 2 }).autoPagingToArray();
    expect(new Set(rows.map((p) => p.id)).size).toBe(rows.length);
    const selected = rows.find((p) => p.id === "openai-compatible");
    if (!selected) throw new Error("missing configured provider");
    const requested = { provider: selected.id, version: selected.version };
    const before = catalogReads;
    const operation = providers.test(requested);
    const receipt = await operation;
    expect(receipt).toMatchObject({
      state: "reachable",
      target: { type: "provider", id: selected.id },
      checkedAt: expect.any(String),
    });
    await expect(operation.retry()).resolves.toEqual(receipt);
    expect(catalogReads - before).toBe(1);
    const entries = await models
      .list({ provider: "anthropic", capability: "reasoning", search: "opus", limit: 1 })
      .autoPagingToArray();
    expect(entries.length).toBeGreaterThan(1);
    for (const m of entries) {
      expect(m.capabilities.reasoning).toBe(true);
      expect(m.model + " " + m.name).toMatch(/opus/i);
    }
  }, 30_000);

  it("keeps working models selectable when another configured catalog fails, then recovers on refresh", async ({
    signal,
  }) => {
    const client = fixture.client;
    const compatible = "openai-compatible";
    catalogFailure = 404;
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
          profile: expect.objectContaining({ endpoint: "required" }),
        }),
      ]),
    });
    await expect(fixture.client.models.list({ provider: providerId })).resolves.toMatchObject({
      items: [expect.objectContaining({ model: "e2e-model", provider: providerId })],
    });
    await expect(
      fixture.client.providers.test(await providerTarget(fixture.client, providerId)),
    ).resolves.toMatchObject({
      state: "reachable",
    });

    const updated = await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, providerId)),
      credential: { op: "set", value: "alpha-credential-omega" },
    });
    expect(updated).toMatchObject({
      id: providerId,
      credential: { configured: true },
      credentialSource: "stored",
    });
    expect(JSON.stringify(updated)).not.toContain("alpha-credential-omega");
    await expect(
      fixture.client.providers.test(await providerTarget(fixture.client, providerId)),
    ).resolves.toMatchObject({
      state: "reachable",
    });

    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, providerId)),
      baseUrl: null,
      credential: { op: "clear" },
    });
    try {
      await expect(
        fixture.client.providers.test(await providerTarget(fixture.client, providerId)),
      ).resolves.toMatchObject({
        state: "notConfigured",
      });
      await expect(fixture.client.models.list({ provider: providerId })).rejects.toMatchObject({
        data: { code: "invalid_params" },
      });
    } finally {
      await fixture.client.providers.update({
        ...(await providerTarget(fixture.client, providerId)),
        baseUrl: fixture.providerBaseUrl,
      });
    }
    await expect(
      fixture.client.providers.test(await providerTarget(fixture.client, providerId)),
    ).resolves.toMatchObject({
      state: "reachable",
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
      (error: unknown) => error instanceof RpcError && error.data.code === "version_conflict",
    );
    await expect(models.role({ role: "utility" })).resolves.toEqual(selected);
    await expect(models.setRole({ ...embedding, model: choice })).rejects.toSatisfy(
      (error: unknown) => error instanceof RpcError && error.data.code === "model_unavailable",
    );
    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, "openai")),
      credential: { op: "set", value: "embedding-test-key" },
      baseUrl: fixture.providerBaseUrl,
    });
    const vectorModel = { provider: "openai", model: "e2e-embedding" };
    const vector = await models.setRole({ ...embedding, model: vectorModel });
    expect(vector).toEqual({ role: "embedding", version: expect.any(String), model: vectorModel });
    expect(vector.version).not.toBe(embedding.version);
    await expect(models.role({ role: "embedding" })).resolves.toEqual(vector);

    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, "openai")),
      credential: { op: "clear" },
    });
    await expect(models.role({ role: "embedding" })).resolves.toEqual(vector);
    const providersAfterClear = await fixture.client.providers.list();
    expect(
      providersAfterClear.items.find((provider) => provider.id === "openai")?.credential,
    ).toEqual({ configured: false });
    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, "openai")),
      credential: { op: "set", value: "embedding-test-key" },
      baseUrl: fixture.providerBaseUrl,
    });

    for (const current of [selected, vector]) {
      const cleared = await models.setRole({ ...current, model: null });
      expect(cleared).toEqual({ role: current.role, version: expect.any(String), model: null });
      expect(cleared.version).not.toBe(current.version);
      await expect(models.role({ role: current.role })).resolves.toEqual(cleared);
    }
  }, 30_000);

  it("carries catalog reasoning capabilities and an exact effort into provider execution", async () => {
    const anthropicModels = await fixture.client.models
      .list({ provider: "anthropic" })
      .autoPagingToArray();
    expect(anthropicModels).toContainEqual(
      expect.objectContaining({
        model: "claude-opus-5-5",
        provider: "anthropic",
        capabilities: expect.objectContaining({
          reasoning: true,
          efforts: ["low", "medium", "high", "xhigh", "max"],
          defaultEffort: "medium",
          input: expect.arrayContaining(["text", "image"]),
          output: expect.arrayContaining(["text"]),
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
      const { events } = await watchCatalog(fixture.client, {
        topics: [{ name: "settings", sessionId }],
      });
      const configured = await fixture.client.sessions.setDefaults({
        sessionId,
        version: session.defaults.version,
        model,
        maxModelCalls: 3,
      });
      expect(configured).toEqual({ version: expect.any(String), model, maxModelCalls: 3 });
      await nextSingleSessionChange(events, "settings", sessionId);
      expect(configured.version).not.toBe(session.defaults.version);
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(asSessionId(session.card.session.id)),
        input: [{ kind: "text", text: "E2E_REASONING_SELECTION reach the provider." }],
        options: { model: { ...model, reasoningEffort: "high" } },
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
        (error: unknown) => error instanceof RpcError && error.data.code === "version_conflict",
      );
      gate.release.resolve();
      await expect(awaitRun(fixture.client, started)).resolves.toMatchObject({
        status: "finished",
        outcome: { kind: "completed" },
      });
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
          runId: asRunId(started.runId),
        }),
      ).resolves.toMatchObject({
        run: {
          model: { provider: "openai-compatible", model: "e2e-model", reasoningEffort: "high" },
          status: "finished",
        },
        options: { maxModelCalls: 3 },
        localCallsUsed: 1,
      });
    } finally {
      gate.release.resolve();
      fixture.providerGate = undefined;
    }
  }, 30_000);

  it("uses the model captured by a new session across turns and keeps one-off overrides local", async () => {
    const model = { provider: "openai-compatible", model: "e2e-model", reasoningEffort: "medium" };
    const opening = { workspaceId: fixture.workspaceId, model };
    const created = await fixture.client.sessions.create(opening);
    expect(created.defaults.model).toEqual(model);

    const first = await fixture.client.runs.start({
      target: { kind: "new", opening },
      input: [{ kind: "text", text: "First turn in the new session." }],
    });
    const sessionId = asSessionId(first.sessionId);
    await expect(awaitRun(fixture.client, first)).resolves.toMatchObject({
      outcome: { kind: "completed" },
      model,
    });
    const { defaults } = await fixture.client.sessions.get(sessionId);
    expect(defaults.model).toEqual(model);
    const changed = await fixture.client.sessions.setDefaults({
      sessionId,
      version: defaults.version,
      model: { ...model, reasoningEffort: "high" },
    });
    const next = async (override?: typeof model) => {
      const started = await fixture.client.runs.start({
        target: await fixture.startTarget(sessionId),
        input: [{ kind: "text", text: "Continue the session." }],
        ...(override ? { options: { model: override } } : {}),
      });
      return awaitRun(fixture.client, started);
    };
    await expect(next(model)).resolves.toMatchObject({ outcome: { kind: "completed" }, model });
    await expect(next()).resolves.toMatchObject({
      outcome: { kind: "completed" },
      model: changed.model,
    });
    await expect(fixture.client.sessions.get(sessionId)).resolves.toMatchObject({
      defaults: changed,
    });
  });

  it("keeps later edits and the latest provider read while an earlier save is pending", async () => {
    const providerId = "openai";
    const initialAddress = fixture.providerBaseUrl;
    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, providerId)),
      baseUrl: initialAddress,
      credential: { op: "clear" },
    });
    const readProvider = async () => {
      const [provider] = (await fixture.client.providers.list({ provider: providerId })).items;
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
        localToken: fixture.localToken,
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
      { capabilities: () => fixture.discovery },
    );
    const lifetime = new AbortController();
    const context = {
      runtime: client,
      runtimeIdentity: client,
      component: {
        installationId: "providers",
        release: "settings-test",
        componentId: "providers",
      },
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
        ...(await providerTarget(fixture.client, providerId)),
        baseUrl: concurrentAddress,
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
        ...(await providerTarget(fixture.client, providerId)),
        baseUrl: initialAddress,
      });
    }
  }, 30_000);
});
