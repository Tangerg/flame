import { installationTarget } from "@/features/plugins/adapters/packages";
import { describe, expect, it } from "vitest";
import {
  createFlameClient,
  type FlameClient,
  createHttpTransport,
  mutationSettlementIsUnknown,
} from "@flame/runtime-client";
import {
  HTTP_HEADERS,
  type CallPluginRequest,
  type PluginOutput,
} from "@flame/runtime-client/wire";
import { METHODS } from "../../../../../plugins/memory/component/methods";
import { bindMemoryOperations } from "../../../../../plugins/memory/component/memoryOperations";
import type {
  AddV3Output,
  MethodInputs,
} from "../../../../../plugins/memory/package/io.github.tangerg.flame/contracts/methods.generated";
import { operationBinding } from "@/features/plugins/adapters/packages";
import { rpcCommandKey, useRuntimeFixture } from "./fixture";
import { MemoryMutationStorage } from "./mutationStorage";
import { nextInvalidation, watchCatalog, within } from "./observation";
import { faultUnaryResponse } from "./transportFaults";

describe("Memory commands over Runtime HTTP", () => {
  const fixture = useRuntimeFixture("memory", { packages: ["memory", "providers"] });

  async function openMemory() {
    const installation = await fixture.packageNamed("flame.memory");
    const component = installation.release.components.find(({ id }) => id === "memory")!;
    expect(component.scope).toBe("client");
    const source = operationBinding(installation, component)!;
    return {
      source,
      bindView(runtime: FlameClient, signal: AbortSignal) {
        return bindMemoryOperations({
          binding: source,
          runtime,
          signal,
          track: (operation) => operation(signal),
        });
      },
    };
  }

  it("recovers the original saved Memory after the authoring client closes", async () => {
    const { bindView } = await openMemory();
    const storage = new MemoryMutationStorage();
    const originalLifetime = new AbortController();
    const replacementLifetime = new AbortController();
    const committed = Promise.withResolvers<{ key: string; result: AddV3Output }>();
    const withdrawReply = Promise.withResolvers<void>();
    const delivered: string[] = [];
    const openClient = (signal: AbortSignal) => {
      const runtime = createFlameClient(
        createHttpTransport({
          baseUrl: fixture.baseUrl,
          localToken: fixture.localToken,
          fetch: async (url, init) => {
            const headers = new Headers(init?.headers);
            if (headers.get(HTTP_HEADERS.method) !== "plugins.call") return fetch(url, init);
            const { params } = JSON.parse(String(init?.body)) as { params: CallPluginRequest };
            if (params.operation !== METHODS.add) return fetch(url, init);
            const key = rpcCommandKey(init?.body)!;
            delivered.push(key);
            const response = await fetch(url, init);
            if (delivered.length !== 1) return response;
            const reply = (await response.clone().json()) as {
              result?: { value: PluginOutput };
            };
            if (!reply.result?.value?.output) {
              committed.reject(
                new Error(`Runtime did not save the original Memory: ${JSON.stringify(reply)}`),
              );
              return response;
            }
            committed.resolve({
              key,
              result: reply.result.value.output as AddV3Output,
            });
            await withdrawReply.promise;
            throw new TypeError("injected loss of the original Memory response");
          },
        }),
        { capabilities: () => fixture.discovery, mutationStorage: storage },
      );
      return { runtime, memory: bindView(runtime, signal) };
    };
    const first = openClient(originalLifetime.signal);
    let second: ReturnType<typeof openClient> | undefined;
    let outstanding: Promise<unknown> | undefined;
    try {
      const input = {
        scope: "user" as const,
        cwd: "",
        content: "Keep the captured Memory receipt.",
      };
      const writing = first.memory.submit(METHODS.add, input);
      if (!writing) throw new Error("the original Memory was not submitted");
      outstanding = writing.catch((error: unknown) => error);
      const original = await within(committed.promise, "the original Memory write");
      originalLifetime.abort();
      withdrawReply.resolve();
      expect(mutationSettlementIsUnknown(await outstanding)).toBe(true);
      await first.runtime.close();

      second = openClient(replacementLifetime.signal);
      const pending = second.memory.originalCommand();
      if (pending?.state !== "recoverable")
        throw new Error("the replacement client lost the original command");
      expect(pending).toMatchObject({ method: METHODS.add, idempotencyKey: original.key });
      const retained = await second.runtime.commands.get({ key: original.key });
      const binding = second.runtime.plugins.commands()[0]!.binding;
      expect(retained).toMatchObject({
        state: "accepted",
        receipt: {
          scope: fixture.discovery.scope,
          key: original.key,
          source: binding.source,
          operation: binding.operation,
        },
      });
      expect(retained.receipt).not.toHaveProperty("input");
      expect(second.memory.submit(METHODS.add, input)).toBeUndefined();
      expect(delivered).toEqual([original.key]);
      await expect(pending.recover()).resolves.toEqual(original.result);
      expect(second.memory.originalCommand()).toBeUndefined();
      expect(storage.size).toBe(0);
      expect(delivered).toEqual([original.key]);

      const saved = await second.memory.query(METHODS.list, {
        scope: input.scope,
        cwd: "",
        cursor: "",
      });
      expect(saved.rows).toEqual([original.result.item]);
      const { id, revision } = original.result.item;
      await expect(
        second.memory.submit(METHODS.delete, { id, expectedRevision: revision }),
      ).resolves.toEqual({});
    } finally {
      originalLifetime.abort();
      replacementLifetime.abort();
      withdrawReply.resolve();
      await outstanding;
      await first.runtime.close();
      await second?.runtime.close();
    }
  }, 30_000);

  it("keeps scoped facts and their revisions through duplicate saves, lost replies and withdrawal", async () => {
    const lifetime = new AbortController();
    const { source, bindView } = await openMemory();
    const view = bindView(fixture.client, lifetime.signal);
    const cwd = fixture.root;
    const project = { scope: "project" as const, cwd, content: "Project fact" };
    const read = async (scope: "project" | "user") => {
      const page = await view.query(METHODS.list, {
        scope,
        cwd: scope === "project" ? cwd : "",
        cursor: "",
      });
      expect(page.nextCursor).toBe("");
      return page.rows;
    };
    const observe = () =>
      watchCatalog(fixture.client, {
        topics: [{ name: "contribution", source }, { name: "sessions" }],
      });
    let { events } = await observe();
    const changed = () => nextInvalidation(events, "contribution");
    async function recover<M extends typeof METHODS.update | typeof METHODS.delete>(
      method: M,
      input: MethodInputs[M],
    ) {
      const fault = faultUnaryResponse("plugins.call", "afterCommit");
      const client = fixture.createRuntimeClient(fault.fetch);
      try {
        const memory = bindView(client, lifetime.signal);
        await expect(memory.submit(method, input)).rejects.toSatisfy(mutationSettlementIsUnknown);
        expect(fault.attempts()).toBe(1);
        const pending = memory.originalCommand();
        if (pending?.state !== "recoverable" || pending.method !== method)
          throw new Error("Memory lost the original command");
        const receipt = await pending.recover();
        expect(fault.attempts()).toBe(1);
        expect(memory.originalCommand()).toBeUndefined();
        await changed();
        return receipt;
      } finally {
        await client.close();
      }
    }
    try {
      const added = await view.submit(METHODS.add, project);
      if (!added?.changed) throw new Error("the project fact was not saved");
      const { item } = added;
      expect(item).toMatchObject({
        scope: project.scope,
        content: project.content,
        origin: "user",
        status: "active",
        pinned: false,
      });
      await changed();
      await expect(view.submit(METHODS.add, project)).resolves.toEqual({ changed: false, item });
      await changed();
      const marker = await fixture.client.sessions.create({
        workspaceId: await fixture.resolveWorkspaceId(cwd),
        title: "After duplicate save",
      });
      expect(await within(events.next(), "change after duplicate save")).toMatchObject({
        done: false,
        value: {
          invalidate: {
            topic: { name: "sessions" },
            ref: { type: "Session", id: marker.card.session.id },
          },
        },
      });

      const user = await view.submit(METHODS.add, { scope: "user", cwd: "", content: "User fact" });
      if (!user?.changed) throw new Error("the user fact was not saved");
      expect(user.item).toMatchObject({ scope: "user", origin: "user", status: "active" });
      await changed();
      expect(await read("user")).toEqual([user.item]);
      expect(await read("project")).toEqual([item]);

      const edit = {
        id: item.id,
        expectedRevision: item.revision,
        content: "Corrected fact",
        pinned: true,
      };
      const receipt = await recover(METHODS.update, edit);
      const [updated] = await read("project");
      if (!updated) throw new Error("lost the corrected fact");
      expect(updated).toEqual(receipt);
      expect(updated).toMatchObject({ id: item.id, content: edit.content, pinned: true });
      await expect(
        view.submit(METHODS.delete, { id: item.id, expectedRevision: item.revision }),
      ).rejects.toMatchObject({ code: "revision_conflict" });
      await changed();
      expect(await read("project")).toEqual([updated]);
      const target = { id: item.id, expectedRevision: updated.revision };
      await expect(
        view.submit(METHODS.review, { ...target, decision: "approve" }),
      ).rejects.toMatchObject({ code: "not_pending" });
      // The plugin decided this command. Its invalidation carries no success
      // claim and precedes the loss of observation rights below.
      await changed();
      expect(await read("project")).toEqual([updated]);

      const disabled = await fixture.client.plugins.setEnabled({
        ...installationTarget(await fixture.getInstallation(source.installationId)),
        enabled: false,
      });
      try {
        await expect(read("project")).rejects.toMatchObject({
          data: { code: "plugin_unavailable" },
        });
        await expect(within(events.next(), "withdrawn memory source")).rejects.toMatchObject({
          data: { code: "forbidden" },
          reconnect: false,
        });
      } finally {
        await fixture.client.plugins.setEnabled({ ...installationTarget(disabled), enabled: true });
      }
      ({ events } = await observe());
      expect(await read("project")).toEqual([updated]);
      await expect(recover(METHODS.delete, target)).resolves.toEqual({});
      await expect(
        view.submit(METHODS.delete, { id: user.item.id, expectedRevision: user.item.revision }),
      ).resolves.toEqual({});
      await changed();
      expect(await read("project")).toEqual([]);
      expect(await read("user")).toEqual([]);
    } finally {
      lifetime.abort();
    }
  }, 30_000);
});
