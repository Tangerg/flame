import { parseJSON, stringifyJSON } from "@frame/sdk/json";
import {
  createFlameClient,
  createHttpTransport,
  type FlameClient,
  mutationSettlementIsUnknown,
  type MutationJournalCleanupError,
  type PluginCommandChange,
  type PluginCommandBinding,
} from "@flame/runtime-client";
import {
  HTTP_HEADERS,
  type CallPluginRequest,
  type CallPluginResponse,
} from "@flame/runtime-client/wire";
import { describe, expect, it } from "vitest";
import { PendingPluginCommands } from "@/features/plugins/adapters/pendingPluginCommands";
import { operationBinding } from "@/features/plugins/adapters/packages";
import { faultUnaryResponse } from "./transportFaults";
import { within } from "./observation";
import { METHODS } from "../../../../../plugins/memory/component/methods";
import { CAPABILITY_JSON } from "../../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";

const memorySubmissions = [
  {
    name: "an authored intent",
    submit(client, binding, input) {
      return client.plugins.command(
        "memory-authoring",
        { contract: CAPABILITY_JSON, method: METHODS.add, input },
        async () => binding,
        (value) => value,
      );
    },
  },
  {
    name: "a caller-chosen key",
    async submit(client, binding, input) {
      const response = await client.plugins.call(
        { route: { ...binding, contract: CAPABILITY_JSON, method: METHODS.add }, input },
        { idempotencyKey: "same-memory-command" },
      );
      if (!response.output) throw new Error("Runtime did not return the Memory");
      return parseJSON(response.output);
    },
  },
] satisfies {
  name: string;
  submit(client: FlameClient, binding: PluginCommandBinding, input: string): Promise<unknown>;
}[];

describe("SDK mutation journal Runtime ownership", () => {
  const packages = ["memory"];
  const original = useRuntimeFixture("journal-original", { packages });
  const replacement = useRuntimeFixture("journal-replacement", { packages });

  function memoryBinding(runtime: typeof original): PluginCommandBinding {
    const installation = runtime.initialManagedInstallation("memory");
    const component = installation.selected.components.find(({ id }) => id === "memory")!;
    const { installationId, digest, contribution } = operationBinding(installation, component)!;
    return {
      installationId,
      digest,
      contribution,
      target: { scope: "installation", reference: installationId },
    };
  }

  it.each(memorySubmissions)(
    "scopes $name to the store that admitted it",
    async ({ name, submit }) => {
      const namespace = original.negotiated?.limits.idempotency.namespace;
      const replacementNamespace = replacement.negotiated?.limits.idempotency.namespace;
      expect(namespace).toEqual(expect.any(String));
      expect(replacementNamespace).toEqual(expect.any(String));
      expect(replacementNamespace).not.toBe(namespace);

      const storage = new MemoryMutationStorage();
      const committed: { key: string; output: unknown }[] = [];
      const open = (runtime: typeof original, fetcher?: typeof fetch) =>
        createFlameClient(createHttpTransport({ baseUrl: runtime.baseUrl, fetch: fetcher }), {
          capabilities: () => runtime.negotiated,
          mutationStorage: storage,
        });
      const author = open(original, async (url, options) => {
        const response = await fetch(url, options);
        const { result } = (await response.clone().json()) as { result?: CallPluginResponse };
        const key = new Headers(options?.headers).get(HTTP_HEADERS.idempotencyKey);
        if (!key || !result?.output) return response;
        committed.push({ key, output: parseJSON(result.output) });
        await response.arrayBuffer();
        throw new TypeError("connection lost after the original Memory was saved");
      });
      const replaced = open(replacement);
      const reattached = open(original);
      try {
        const originalBinding = memoryBinding(original);
        const replacementBinding = memoryBinding(replacement);
        const content = `Independent Memory receipts for ${name}.`;
        const input = stringifyJSON({
          scope: "user",
          cwd: "",
          content,
        });
        await expect(submit(author, originalBinding, input)).rejects.toMatchObject({
          name: "RpcConnectionError",
        });
        await author.close();
        const [receipt] = committed;
        if (!receipt) throw new Error("Runtime did not save the original Memory");
        for (const reply of committed) expect(reply).toEqual(receipt);
        expect(storage.size).toBe(1);

        const second = await submit(replaced, replacementBinding, input);
        expect(second).toMatchObject({ item: { content } });
        expect(second).not.toEqual(receipt.output);
        expect(replaced.plugins.commands()).toEqual([]);
        expect(storage.size).toBe(1);

        const commands = reattached.plugins.commands();
        expect(commands).toHaveLength(1);
        const [command] = commands;
        if (command?.state !== "recoverable")
          throw new Error("the original Memory receipt was lost");
        expect(command.idempotencyKey).toBe(receipt.key);
        await expect(command.recover((value) => value)).resolves.toEqual(receipt.output);
        expect(storage.size).toBe(0);
      } finally {
        await Promise.all([author.close(), replaced.close(), reattached.close()]);
      }
    },
  );

  it("preserves caller-chosen keys for commands with identical input", async () => {
    const namespace = original.negotiated.limits.idempotency.namespace;
    const request: CallPluginRequest = {
      route: { ...memoryBinding(original), contract: CAPABILITY_JSON, method: METHODS.add },
      input: stringifyJSON({
        scope: "project",
        cwd: original.root,
        content: "Same input, distinct commands",
      }),
    };
    const firstKey = crypto.randomUUID();
    const secondKey = crypto.randomUUID();
    const lost = faultUnaryResponse("plugins.call", "afterCommit");
    const storage = new MemoryMutationStorage();
    let blockCleanup = false;
    let cleanupFailure: MutationJournalCleanupError | undefined;
    const options = {
      capabilities: () => original.negotiated,
      mutationStorage: {
        get: (key: string) => storage.get(key),
        set: (key: string, value: unknown) => storage.set(key, value),
        keys: () => storage.keys(),
        remove: (key: string) => {
          if (blockCleanup) throw new Error("injected failure to release the confirmed entry");
          storage.remove(key);
        },
      },
    };
    const author = createFlameClient(
      createHttpTransport({
        baseUrl: original.baseUrl,
        fetch: async (url, init) => {
          if (lost.attempts() > 0) throw new Error("injected disconnect before receipt recovery");
          return lost.fetch(url, init);
        },
      }),
      options,
    );
    const lookupStarted = Promise.withResolvers<void>();
    const releaseLookup = Promise.withResolvers<void>();
    const signal = new AbortController().signal;
    let holdLookup = false;
    let retirements = 0;
    const cold = createFlameClient(
      createHttpTransport({
        baseUrl: original.baseUrl,
        fetch: async (url, init) => {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          if (method === "plugins.retireCommand") retirements++;
          if (holdLookup && method === "plugins.getCommand") {
            lookupStarted.resolve();
            await releaseLookup.promise;
          }
          return fetch(url, init);
        },
      }),
      {
        ...options,
        onMutationJournalCleanupFailure: (failure) => {
          cleanupFailure = failure;
        },
      },
    );
    const resolutions: PluginCommandChange[] = [];
    const stop = cold.plugins.subscribeCommands((change) => {
      if (change.type === "resolved") resolutions.push(change);
    });

    try {
      await expect(author.plugins.call(request, { idempotencyKey: firstKey })).rejects.toSatisfy(
        mutationSettlementIsUnknown,
      );
      await author.close();
      const first = await cold.plugins.getCommand({ namespace, key: firstKey });
      await expect(
        cold.plugins.call(request, { idempotencyKey: secondKey }),
      ).resolves.toMatchObject({
        output: expect.any(String),
      });
      await expect(cold.plugins.getCommand({ namespace, key: secondKey })).resolves.toEqual(first);
      const fresh = cold.plugins.call(request);
      if (!("idempotencyKey" in fresh)) throw new Error("expected the new plugin command handle");
      await expect(fresh).resolves.toMatchObject({ output: expect.any(String) });
      expect(fresh.idempotencyKey).not.toBe(firstKey);
      await expect(
        cold.plugins.getCommand({ namespace, key: fresh.idempotencyKey }),
      ).resolves.toEqual(first);
      expect(cold.plugins.commands()).toMatchObject([
        { idempotencyKey: firstKey, state: "recoverable", binding: request.route },
      ]);
      const pending = new PendingPluginCommands(signal, cold.plugins, (run) => run(signal));
      holdLookup = true;
      const checking = pending.observe(firstKey, "recover");
      await within(lookupStarted.promise, "the original plugin receipt lookup");
      expect(cold.plugins.commands()).toMatchObject([
        { idempotencyKey: firstKey, state: "active", binding: request.route },
      ]);
      expect(cold.plugins.commands()[0]).not.toHaveProperty("recover");
      expect(cold.plugins.commands()[0]).not.toHaveProperty("retire");
      await pending.observe(firstKey, "retire");
      expect(pending.snapshot()?.observation).toMatchObject({ type: "checking", key: firstKey });
      blockCleanup = true;
      releaseLookup.resolve();
      await within(checking, "the original plugin command confirming");
      expect(pending.snapshot()?.observation).toMatchObject({
        type: "confirmed",
        key: firstKey,
        output: expect.any(String),
      });
      expect(cold.plugins.commands()).toMatchObject([
        { idempotencyKey: firstKey, state: "active" },
      ]);
      expect(resolutions).toEqual([
        { type: "resolved", idempotencyKey: firstKey, resolution: { type: "confirmed" } },
      ]);
      if (!cleanupFailure)
        throw new Error("confirmation did not report the journal cleanup failure");
      blockCleanup = false;
      cleanupFailure.retryCleanup();
      expect(cold.plugins.commands()).toEqual([]);
      expect(resolutions).toHaveLength(1);
      await pending.observe(firstKey, "retire");
      expect(retirements).toBe(0);
    } finally {
      stop();
      releaseLookup.resolve();
      await Promise.all([author.close(), cold.close()]);
    }
  });

  it("keeps plugin preparation in the Runtime store that started it", async () => {
    const storage = new MemoryMutationStorage();
    let selected = original;
    let deliveries = 0;
    const client = createFlameClient(
      createHttpTransport({
        baseUrl: original.baseUrl,
        fetch: (url, options) => {
          deliveries++;
          return fetch(url, options);
        },
      }),
      { capabilities: () => selected.negotiated, mutationStorage: storage },
    );
    try {
      const input = stringifyJSON({
        scope: "user",
        cwd: "",
        content: "Prepared for the original store.",
      });
      const prepared = client.plugins.command(
        "memory-preparation",
        { contract: CAPABILITY_JSON, method: METHODS.add, input },
        async () => {
          const binding = memoryBinding(original);
          selected = replacement;
          return binding;
        },
        (value) => value,
      );
      await expect(prepared).rejects.toMatchObject({ name: "MutationJournalOwnershipError" });
      expect(deliveries).toBe(0);
      expect(storage.size).toBe(0);
    } finally {
      await client.close();
    }
  });
});
