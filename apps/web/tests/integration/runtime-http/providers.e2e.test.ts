import { beforeAll, describe, expect, it } from "vitest";
import {
  RpcError,
  asRunId,
  asSessionId,
  createFlameClient,
  createHttpTransport,
} from "@flame/runtime-client";
import type { WireMethodName } from "@flame/runtime-client/methods";
import { HTTP_HEADERS } from "@flame/runtime-client/wire";
import { ProviderEdit } from "../../../../../plugins/model-settings/component/edit";
import {
  previousTest,
  ProviderSettings,
  testOf,
} from "../../../../../plugins/model-settings/component/settings";
import {
  readRuntimeSessionSummaries,
  readRuntimeSessionSummary,
} from "@/features/agent/adapters/runtimeSessionSummary";
import { readModelCatalog } from "@/features/providers/adapters/runtimeDataProviders";
import { installationTarget } from "@/features/plugins/application/packages";
import { createProviderGate, type ModelCatalogResponse } from "./fakeProvider";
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
  let catalogResponse: ModelCatalogResponse | undefined;
  const fixture = useRuntimeFixture({
    packages: ["providers", "coding-plan", "model-settings"],
    modelCatalog: async () => {
      catalogReads++;
      if (holdProbe) {
        holdProbe.entered.resolve();
        await holdProbe.gate.promise;
      }
      return catalogResponse;
    },
  });

  beforeAll(async () => {
    await fixture.client.providers.update({
      ...(await providerTarget(fixture.client, "anthropic")),
      credential: { op: "set", value: "catalog-test-key" },
    });
  });

  async function setPlanKey(provider: string, value?: string) {
    const { client } = fixture;
    await client.providers.update({
      ...(await providerTarget(client, provider)),
      enabled: value !== undefined,
      credential: value === undefined ? { op: "clear" } : { op: "set", value },
    });
  }

  it("keeps the Kimi subscription separate from Moonshot in the shared model picker", async ({
    signal,
  }) => {
    const { client } = fixture;
    const provider = "kimi-code-cn";
    await setPlanKey(provider, "test-subscription-key");
    try {
      const data = await client.providers.list({}, signal).autoPagingToArray();
      expect(data.find((item) => item.id === provider)).toMatchObject({
        configured: true,
        profile: {
          interactiveOnly: true,
          endpoint: "fixed",
          endpointPolicy: { fixedUrl: "https://api.kimi.com/coding/v1" },
        },
      });
      expect(data.find((item) => item.id === "moonshot")?.configured).toBe(false);
      const { models } = await readModelCatalog(client, signal);
      const plan = models.filter((entry) => entry.provider === provider);
      expect(plan.map((entry) => entry.id).sort()).toEqual(["k3.1-pro", "k3.2-flash"]);
      for (const entry of plan) {
        expect(entry.reasoningLevels).toEqual(["low", "high", "max"]);
        expect(entry.toolUse).toBe(true);
      }
    } finally {
      await setPlanKey(provider);
    }
  });

  it("keeps Token Plan credentials on the purchased platform and reports unavailable verification", async ({
    signal,
  }) => {
    const { client } = fixture;
    const provider = "qwen-token-plan-cn";
    await setPlanKey(provider, "sk-sp-local-fixture");
    try {
      const data = await client.providers.list({}, signal).autoPagingToArray();
      const configured = data.filter((entry) => entry.configured).map((entry) => entry.id);
      expect(configured).toContain(provider);
      for (const other of ["alibaba-token-plan-cn", "qwen-token-plan-global", "alibaba"]) {
        expect(data.find((entry) => entry.id === other)?.configured).toBe(false);
      }
      await expect(
        client.providers.test(await providerTarget(client, provider), signal),
      ).resolves.toEqual({
        state: "unsupported",
      });
      const { models } = await readModelCatalog(client, signal);
      expect(models).toContainEqual(
        expect.objectContaining({ provider, id: "qwen3.8-flash", toolUse: true }),
      );
    } finally {
      await setPlanKey(provider);
    }
  });

  it("keeps coding subscriptions separate from ordinary API keys and other regions in the model picker", async ({
    signal,
  }) => {
    const { client } = fixture;
    const plans = [
      ["zhipu-coding-plan", "test-glm", "glm-5.4"],
      ["minimax-m-plan-cn", "sk-cp-test", "MiniMax-M4"],
      ["xiaomi-token-plan-sgp", "ttp-test", "mimo-v2.6-pro"],
      ["stepfun-step-plan-global", "test-step", "step-5"],
    ] as const;
    try {
      for (const [provider, value] of plans) {
        await setPlanKey(provider, value);
      }
      const data = await client.providers.list({}, signal).autoPagingToArray();
      for (const id of [
        "zhipu",
        "zai-coding-plan",
        "minimax",
        "minimax-m-plan-global",
        "xiaomi",
        "xiaomi-token-plan-cn",
        "xiaomi-token-plan-ams",
        "stepfun-step-plan-cn",
      ]) {
        expect(data.find((entry) => entry.id === id)?.configured).toBe(false);
      }
      const { models } = await readModelCatalog(client, signal);
      for (const [provider, , id] of plans) {
        const selected = models.find((model) => model.provider === provider && model.id === id);
        expect(selected).toMatchObject({ default: false, toolUse: true });
        expect(selected?.acceptsInput("image")).toBe(true);
      }
    } finally {
      for (const [provider] of plans) {
        await setPlanKey(provider);
      }
    }
  });

  it("keeps team, agent and legacy subscriptions isolated in the shared picker", async ({
    signal,
  }) => {
    const { client } = fixture;
    const plans = [
      ["baidu-token-plan-team", "team-key", "glm-5.3", "baidu-token-plan-personal"],
      ["jdcloud-token-plan-personal", "pk-test", "maas-token-latest", "jdcloud-token-plan-team"],
      ["byteplus-agent-plan", "agent-key", "dola-seed-2.1-turbo", "byteplus-coding-plan"],
      ["alibaba-coding-plan-global", "sk-sp-old", "qwen3.7-plus", "alibaba-token-plan-cn"],
      ["tencent-token-plan-enterprise-cn", "seat-key", "auto", "tencent-token-plan-cn"],
    ] as const;
    try {
      for (const [provider, value] of plans) {
        await setPlanKey(provider, value);
      }
      const data = await client.providers.list({}, signal).autoPagingToArray();
      const { models } = await readModelCatalog(client, signal);
      for (const [provider, , id, other] of plans) {
        expect(data.find((p) => p.id === provider)).toMatchObject({
          configured: true,
          profile: { interactiveOnly: true },
        });
        expect(data.find((p) => p.id === other)?.configured).toBe(false);
        expect(models).toContainEqual(expect.objectContaining({ provider, id, toolUse: true }));
      }
    } finally {
      for (const [provider] of plans) {
        await setPlanKey(provider);
      }
    }
  });

  it("rejects ordinary keys on the ChatGPT plan without contacting OpenAI", async ({ signal }) => {
    const { client } = fixture;
    const provider = "chatgpt";
    const data = await client.providers.list({}, signal).autoPagingToArray();
    expect(data.find((p) => p.id === provider)).toMatchObject({
      configured: false,
      profile: {
        interactiveOnly: true,
        endpoint: "fixed",
        endpointPolicy: { fixedUrl: "https://api.openai.com/v1" },
      },
    });
    await setPlanKey(provider, "sk-ordinary");
    try {
      await expect(
        client.providers.test(await providerTarget(client, provider), signal),
      ).resolves.toEqual({
        state: "invalidCredentials",
      });
    } finally {
      await setPlanKey(provider);
    }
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
        if (budget === "bounded") {
          expect(await original).toMatchObject({ result: completed.decision });
        }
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

  it("retains a saved connection while no plugin serves its provider", async () => {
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
        data: { code: "plugin_unavailable" },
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

  it("takes a command again that its missing plugin refused, and keeps the answer of an admitted probe", async () => {
    const { providers, plugins, models, commands, sessions } = fixture.client;
    const provider = "openai-compatible";
    const model = { provider, model: "e2e-model" };
    const adapter = await fixture.packageNamed("flame.providers");
    const disabled = await plugins.setEnabled({ ...installationTarget(adapter), enabled: false });
    const fresh = await providerTarget(fixture.client, provider);
    const role = await models.role({ role: "utility" });
    const command = (method: WireMethodName, input: object) => {
      const key = crypto.randomUUID();
      return async () => {
        const response = await fixture.postRPC(method, {
          ...input,
          _command: { key, waitMs: fixture.discovery.limits.waitMs },
        });
        return { reply: (await response.json()) as unknown, record: await commands.get({ key }) };
      };
    };
    const update = command("providers.update", { ...fresh, enabled: true });
    const select = command("models.setRole", { ...role, model });
    const probe = command("providers.test", fresh);
    const problem = { code: "plugin_unavailable", recovery: "wait" };
    const failed = { state: "failed", failure: problem, receipt: { method: "providers.test" } };
    const answered = {
      reply: { result: failed },
      record: { state: "accepted", outcome: "failed", decision: failed },
    };
    try {
      for (const refused of [update, select]) {
        await expect(refused()).resolves.toMatchObject({
          reply: { error: { data: { ...problem, recorded: false } } },
          record: { state: "absent" },
        });
      }
      await expect(probe()).resolves.toMatchObject(answered);
    } finally {
      await plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
    }
    await expect(probe()).resolves.toMatchObject(answered);
    const { events } = await watchCatalog(fixture.client, {
      topics: [{ name: "models" }, { name: "settings" }, { name: "sessions" }],
    });
    const changedCatalogs = async () => {
      const marker = await sessions.create({ workspaceId: fixture.workspaceId });
      return catalogBeforeSessionChange(events, marker.card.session.id);
    };
    await providers.update({ ...(await providerTarget(fixture.client, provider)), enabled: true });
    expect(await changedCatalogs()).toEqual(["models"]);
    const selected = await select();
    try {
      expect(selected).toMatchObject({
        reply: { result: { state: "done", value: { model } } },
        record: { state: "accepted", outcome: "done" },
      });
      expect(await changedCatalogs()).toEqual(["models"]);
      await expect(
        providers.test(await providerTarget(fixture.client, provider)),
      ).resolves.toMatchObject({ state: "reachable" });
    } finally {
      const { version } = await models.role({ role: "utility" });
      await models.setRole({ ...role, version });
    }
  }, 30_000);

  it("keeps catalog validation separate from authentication probe outcomes", async () => {
    const { models, providers, commands } = fixture.client;
    const provider = "openai-compatible";
    try {
      catalogResponse = ["invalid model\n"];
      await expect(models.list({ provider })).rejects.toMatchObject({
        data: { code: "catalog_unavailable" },
      });
      catalogResponse = 401;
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
      catalogResponse = undefined;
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
    expect(receipt).toEqual({ state: "reachable" });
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

  it("reads a full model picker with one discovery per maximum-sized page", async ({ signal }) => {
    const ids = Array.from(
      { length: fixture.discovery.limits.pageSize + 1 },
      (_, i) => `model-${String(i).padStart(4, "0")}`,
    );
    const before = catalogReads;
    catalogResponse = ids;
    try {
      const { models, failures } = await readModelCatalog(fixture.client, signal);
      expect(failures).toEqual([]);
      expect(models.filter((m) => m.provider === "openai-compatible").map((m) => m.id)).toEqual(
        ids,
      );
      expect(catalogReads - before).toBe(2);
    } finally {
      catalogResponse = undefined;
    }
  });

  it("keeps working models selectable when another configured catalog fails, then recovers on refresh", async ({
    signal,
  }) => {
    const client = fixture.client;
    const compatible = "openai-compatible";
    catalogResponse = 404;
    try {
      const partial = await readModelCatalog(client, signal);
      expect(partial.models.some((model) => model.provider === "anthropic")).toBe(true);
      expect(partial.failures.map(({ provider }) => provider)).toEqual([compatible]);
    } finally {
      catalogResponse = undefined;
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
      connectionSource: "saved",
    });
    expect(JSON.stringify(updated)).not.toContain("alpha-credential-omega");
    await expect(
      fixture.client.providers.test(await providerTarget(fixture.client, providerId)),
    ).resolves.toMatchObject({
      state: "reachable",
    });

    // What was saved goes, and the connection the Runtime was started with is back.
    await expect(
      fixture.client.providers.update({
        ...(await providerTarget(fixture.client, providerId)),
        baseUrl: null,
        credential: { op: "clear" },
      }),
    ).resolves.toMatchObject({
      connectionSource: "launch",
      baseUrl: fixture.providerBaseUrl,
      configured: true,
    });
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

  it("selects a named embedding deployment when the provider has no default", async () => {
    const { providers, models } = fixture.client;
    const provider = "azureopenai";
    const original = await models.role({ role: "embedding" });
    const connection = await providers.update({
      ...(await providerTarget(fixture.client, provider)),
      baseUrl: fixture.providerBaseUrl + "/openai/v1",
      credential: { op: "set", value: "embedding-test-key" },
    });
    try {
      expect(connection.profile?.embeddingCapable).toBe(true);
      expect(connection.profile?.defaultEmbeddingModel).toBeUndefined();
      const model = { provider, model: "team-embeddings" };
      const selected = await models.setRole({ ...original, model });
      try {
        expect(selected.model).toEqual(model);
        await expect(models.role({ role: "embedding" })).resolves.toEqual(selected);
      } finally {
        await models.setRole({ ...selected, model: original.model });
      }
    } finally {
      await providers.update({
        provider,
        version: connection.version,
        baseUrl: null,
        credential: { op: "clear" },
      });
    }
  });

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
        version: session.card.defaults.version,
        model,
        maxModelCalls: 3,
      });
      expect(configured).toEqual({ version: expect.any(String), model, maxModelCalls: 3 });
      await nextSingleSessionChange(events, "settings", sessionId);
      expect(configured.version).not.toBe(session.card.defaults.version);
      const listed = (await readRuntimeSessionSummaries(fixture.client)).find(
        ({ id }) => id === sessionId,
      );
      expect(listed?.defaults).toEqual(configured);
      expect(await readRuntimeSessionSummary(fixture.client, sessionId)).toEqual(listed);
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
        card: {
          defaults: { ...clearedLimit, model },
          session: { version: session.card.session.version },
        },
      });
      const cleared = await fixture.client.sessions.setDefaults({
        sessionId,
        version: clearedLimit.version,
        model: null,
      });
      expect(cleared).toEqual({ version: expect.any(String) });
      const refreshed = await fixture.client.sessions.get(sessionId);
      expect(refreshed.card.defaults).toEqual(cleared);
      const page = await fixture.client.sessions.list({ idPrefix: sessionId });
      expect(page.items).toEqual([refreshed.card]);
      expect(refreshed.card.defaults.model?.reasoningEffort).toBe(
        session.card.defaults.model?.reasoningEffort,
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
    expect(created.card.defaults.model).toEqual(model);

    const first = await fixture.client.runs.start({
      target: { kind: "new", opening },
      input: [{ kind: "text", text: "First turn in the new session." }],
    });
    const sessionId = asSessionId(first.sessionId);
    await expect(awaitRun(fixture.client, first)).resolves.toMatchObject({
      outcome: { kind: "completed" },
      model,
    });
    const {
      card: { defaults },
    } = await fixture.client.sessions.get(sessionId);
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
      card: { defaults: changed },
    });
  });

  it("keeps a newer provider when an earlier save is answered late, and tests what is saved on it", async () => {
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
    const settings = new ProviderSettings(context);
    const expectedRead = Promise.withResolvers<void>();
    const tested = Promise.withResolvers<string>();
    const observedAddresses: string[] = [];
    const stopObserving = settings.subscribe(() => {
      const { providers, outcomes } = settings.getSnapshot();
      const provider = providers.value?.find(({ id }) => id === providerId);
      if (provider?.baseUrl) observedAddresses.push(provider.baseUrl);
      if (!providers.loading && provider?.baseUrl === concurrentAddress) expectedRead.resolve();
      const outcome = provider && outcomes.get(testOf(provider));
      if (outcome) tested.resolve(outcome);
    });
    const saving = settings.save(context, new ProviderEdit(initial, { baseUrl: submittedAddress }));
    try {
      await within(committed.promise, "provider update acknowledgement");
      expect((await readProvider()).baseUrl).toBe(submittedAddress);
      const concurrent = await fixture.client.providers.update({
        ...(await providerTarget(fixture.client, providerId)),
        baseUrl: concurrentAddress,
      });
      settings.read(context, "providers");
      await within(expectedRead.promise, "the newer provider setting");
      release.resolve();
      await expect(saving).resolves.toBe(true);
      expect(observedAddresses).toContain(concurrentAddress);
      expect(observedAddresses).not.toContain(submittedAddress);

      await expect(settings.test(context, initial)).resolves.toBe(false);
      expect(previousTest(settings.getSnapshot().commands, concurrent)).toMatchObject({
        phase: "refused",
        subject: { provider: providerId, test: testOf(initial) },
      });
      expect(settings.getSnapshot().outcomes.has(testOf(concurrent))).toBe(false);

      const later = new ProviderEdit(concurrent, {
        baseUrl: initialAddress,
        apiKey: "catalog-test-key",
      });
      await expect(settings.save(context, later)).resolves.toBe(true);
      expect((await readProvider()).baseUrl).toBe(initialAddress);
      await expect(within(tested.promise, "the test of the saved connection")).resolves.toBe(
        "reachable",
      );
      expect(previousTest(settings.getSnapshot().commands, await readProvider())).toBeUndefined();
    } finally {
      release.resolve();
      await saving;
      stopObserving();
      lifetime.abort();
      await client.close();
      await fixture.client.providers.update({
        ...(await providerTarget(fixture.client, providerId)),
        baseUrl: initialAddress,
        credential: { op: "clear" },
      });
    }
  }, 30_000);
});
