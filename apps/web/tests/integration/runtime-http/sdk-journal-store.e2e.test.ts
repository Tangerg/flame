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
  type PluginOutput,
} from "@flame/runtime-client/wire";
import { describe, expect, it, vi } from "vitest";
import { PendingPluginCommands } from "@/features/plugins/adapters/pendingPluginCommands";
import { operationBinding } from "@/features/plugins/adapters/packages";
import { faultUnaryResponse } from "./transportFaults";
import { within } from "./observation";
import { METHODS } from "../../../../../plugins/memory/component/methods";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";

const memorySubmissions = [
  {
    name: "an authored intent",
    submit(client, binding, input) {
      return client.plugins.command(
        "memory-authoring",
        { operation: METHODS.add, input },
        async () => binding,
        (value) => value,
      );
    },
  },
  {
    name: "a caller-chosen key",
    async submit(client, binding, input) {
      const response = await client.plugins.invoke(
        { ...binding, operation: METHODS.add, input },
        { idempotencyKey: "same-memory-command-bound-to-scope" },
      );
      if (!response.output) throw new Error("Runtime did not return the Memory");
      return response.output;
    },
  },
] satisfies {
  name: string;
  submit(client: FlameClient, binding: PluginCommandBinding, input: unknown): Promise<unknown>;
}[];

describe("SDK mutation journal Runtime ownership", () => {
  const packages = ["memory"];
  const original = useRuntimeFixture("journal-original", { packages });
  const replacement = useRuntimeFixture("journal-replacement", { packages });

  async function memoryBinding(runtime: typeof original): Promise<PluginCommandBinding> {
    const installation = await runtime.packageNamed("flame.memory");
    const component = installation.release.components.find(({ id }) => id === "memory")!;
    const source = operationBinding(installation, component)!;
    return { source, target: { scope: "installation", reference: source.installationId } };
  }

  it("delivers a zero-wait plugin command after durable dispatch and then retrieves the original result", async () => {
    const content = "Delivered separately from Memory invocation";
    const command = original.client.plugins.invoke(
      {
        ...(await memoryBinding(original)),
        operation: METHODS.add,
        input: { scope: "user", cwd: "", content },
      },
      { waitMs: 0 },
    );
    const key = command.idempotencyKey;
    await expect(command).rejects.toMatchObject({
      name: "MutationLookupError",
      evidence: {
        state: "pending",
        receipt: { key, method: "plugins.call", operation: METHODS.add },
      },
      cause: { state: "pending", receipt: { key, method: "plugins.call", operation: METHODS.add } },
    });
    const proof = await original.client.commands.get({
      key,
      waitMs: original.discovery.limits.waitMs,
    });
    expect(proof).toMatchObject({
      key,
      state: "accepted",
      outcome: "done",
      body: { state: "included" },
      decision: { state: "done", value: { output: { item: { content } } } },
    });
    const clock = vi
      .spyOn(Date, "now")
      .mockReturnValue(Date.now() + original.discovery.limits.receiptMs + 1);
    try {
      await expect(command.retry()).resolves.toEqual(proof.decision?.value);
    } finally {
      clock.mockRestore();
    }
    expect(original.client.plugins.commands()).toEqual([]);
  }, 30_000);

  it.each(memorySubmissions)(
    "scopes $name to the store that admitted it",
    async ({ name, submit }) => {
      const namespace = original.discovery?.scope;
      const replacementNamespace = replacement.discovery?.scope;
      expect(namespace).toEqual(expect.any(String));
      expect(replacementNamespace).toEqual(expect.any(String));
      expect(replacementNamespace).not.toBe(namespace);

      const storage = new MemoryMutationStorage();
      const committed: { key: string; output: unknown }[] = [];
      const open = (runtime: typeof original, fetcher?: typeof fetch) =>
        createFlameClient(
          createHttpTransport({
            baseUrl: runtime.baseUrl,
            localToken: runtime.localToken,
            fetch: fetcher,
          }),
          {
            capabilities: () => runtime.discovery,
            mutationStorage: storage,
          },
        );
      const author = open(original, async (url, options) => {
        const response = await fetch(url, options);
        const { result } = (await response.clone().json()) as {
          result?: { value: PluginOutput };
        };
        const key = rpcCommandKey(options?.body);
        if (!key || !result?.value?.output) return response;
        committed.push({ key, output: result.value.output });
        await response.arrayBuffer();
        throw new TypeError("connection lost after the original Memory was saved");
      });
      const replaced = open(replacement);
      const reattached = open(original);
      try {
        const originalBinding = await memoryBinding(original);
        const replacementBinding = await memoryBinding(replacement);
        const content = `Independent Memory receipts for ${name}.`;
        const input = {
          scope: "user",
          cwd: "",
          content,
        };
        await expect(submit(author, originalBinding, input)).rejects.toMatchObject({
          name: "RpcConnectionError",
        });
        await author.close();
        const [receipt] = committed;
        if (!receipt) throw new Error("Runtime did not save the original Memory");
        for (const reply of committed) {
          expect(reply).toEqual(receipt);
        }
        expect(storage.size).toBe(1);

        const second = await submit(replaced, replacementBinding, input);
        expect(second).toMatchObject({ item: { content } });
        expect(second).not.toEqual(receipt.output);
        expect(replaced.plugins.commands()).toEqual([]);
        expect(storage.size).toBe(1);

        const commands = reattached.plugins.commands();
        expect(commands).toHaveLength(1);
        const [command] = commands;
        if (command?.state !== "recoverable") {
          throw new Error("the original Memory receipt was lost");
        }
        expect(command.idempotencyKey).toBe(receipt.key);
        await expect(command.recover((value) => value)).resolves.toEqual(receipt.output);
        expect(storage.size).toBe(0);
      } finally {
        await Promise.all([author.close(), replaced.close(), reattached.close()]);
      }
    },
  );

  it("preserves caller-chosen keys for commands with identical input", async () => {
    const namespace = original.discovery.scope;
    const binding = { ...(await memoryBinding(original)), operation: METHODS.add };
    const request: CallPluginRequest = {
      ...binding,
      input: {
        scope: "project",
        cwd: original.root,
        content: "Same input, distinct commands",
      },
    };
    const firstKey = crypto.randomUUID();
    const secondKey = crypto.randomUUID();
    const lost = faultUnaryResponse("plugins.call", "afterCommit");
    const storage = new MemoryMutationStorage();
    let blockCleanup = false;
    let cleanupFailure: MutationJournalCleanupError | undefined;
    const options = {
      capabilities: () => original.discovery,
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
        localToken: original.localToken,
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
        localToken: original.localToken,
        fetch: async (url, init) => {
          const method = new Headers(init?.headers).get(HTTP_HEADERS.method);
          if (method === "commands.retire") retirements++;
          if (holdLookup && method === "commands.get") {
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
      await expect(author.plugins.invoke(request, { idempotencyKey: firstKey })).rejects.toSatisfy(
        mutationSettlementIsUnknown,
      );
      await author.close();
      const second = await cold.plugins.invoke(request, { idempotencyKey: secondKey });
      expect(second.output).toEqual(expect.any(Object));
      const fresh = cold.plugins.invoke(request);
      await expect(fresh).resolves.toMatchObject({ output: expect.any(Object) });
      expect(new Set([firstKey, secondKey, fresh.idempotencyKey]).size).toBe(3);
      for (const key of [firstKey, secondKey, fresh.idempotencyKey]) {
        const lookup = await cold.commands.get({ key });
        expect(lookup).toMatchObject({
          state: "accepted",
          receipt: {
            scope: namespace,
            key,
            method: "plugins.call",
            operation: binding.operation,
            source: binding.source,
          },
          decision: { state: "done", value: { output: expect.any(Object) } },
        });
      }
      expect(cold.plugins.commands()).toMatchObject([
        { idempotencyKey: firstKey, state: "recoverable", binding },
      ]);
      const pending = new PendingPluginCommands(
        signal,
        cold.plugins,
        cold.componentCommands,
        (run) => run(signal),
      );
      holdLookup = true;
      const checking = pending.observe(firstKey, "recover");
      await within(lookupStarted.promise, "the original plugin receipt lookup");
      expect(cold.plugins.commands()).toMatchObject([
        { idempotencyKey: firstKey, state: "active", binding },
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
      if (!cleanupFailure) {
        throw new Error("confirmation did not report the journal cleanup failure");
      }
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
        localToken: original.localToken,
        fetch: (url, options) => {
          deliveries++;
          return fetch(url, options);
        },
      }),
      { capabilities: () => selected.discovery, mutationStorage: storage },
    );
    try {
      const input = {
        scope: "user",
        cwd: "",
        content: "Prepared for the original store.",
      };
      const prepared = client.plugins.command(
        "memory-preparation",
        { operation: METHODS.add, input },
        async () => {
          const binding = await memoryBinding(original);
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
