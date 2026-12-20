import { describe, expect, it } from "vitest";
import {
  deleteUserMCPServers,
  nextRuntimeEvent,
  nextUserMCPChange,
  readMCPDirectoryTarget,
  watchRuntimeEvents,
} from "./observation";
import { managedSkillName, useRuntimeFixture } from "./fixture";
import { replayAfterCommitLoss } from "./transportFaults";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: configuration commits after lost responses", () => {
  const fixture = useRuntimeFixture("lost-config-responses", {
    packages: ["mcp", "providers", "skills"],
  });

  it("reconciles provider and model-role commits after their responses are lost", async () => {
    const callAfterCommitLoss = replayAfterCommitLoss(
      fixture.createRuntimeClient,
      "runtime-http-model-config-cutpoint-e2e",
    );
    const originalUtility = await fixture.client.models.role({ role: "utility" });
    const originalEmbedding = await fixture.client.models.role({ role: "embedding" });
    const { events } = await watchRuntimeEvents(fixture.client, { topics: ["models.changed"] });

    try {
      const provider = await callAfterCommitLoss("providers.update", (faultClient) =>
        faultClient.providers.update({
          provider: "openai",
          apiKey: { type: "set", value: "cutpoint-provider-secret" },
          baseUrl: { type: "set", value: fixture.providerBaseUrl },
        }),
      );
      expect(provider).toMatchObject({ id: "openai", credential: { source: "stored" } });
      expect(provider.credential?.masked).not.toContain("cutpoint-provider-secret");
      await expect(nextRuntimeEvent(events, "models.changed")).resolves.toMatchObject({
        type: "models.changed",
      });
      await expect(fixture.client.providers.list()).resolves.toMatchObject({
        items: expect.arrayContaining([
          expect.objectContaining({
            id: "openai",
            credential: { masked: provider.credential?.masked, source: "stored" },
          }),
        ]),
      });

      for (const original of [originalUtility, originalEmbedding]) {
        const model = {
          provider: "openai",
          model: original.role === "utility" ? "e2e-model" : "e2e-embedding",
        };
        const reply = await callAfterCommitLoss("models.setRole", (faultClient) =>
          faultClient.models.setRole({ ...original, model }),
        );
        expect(reply).toEqual({ role: original.role, version: expect.any(String), model });
        expect(reply.version).not.toBe(original.version);
        await expect(nextRuntimeEvent(events, "models.changed")).resolves.toMatchObject({
          type: "models.changed",
        });
        await expect(fixture.client.models.role({ role: original.role })).resolves.toEqual(reply);
      }
    } finally {
      for (const original of [originalUtility, originalEmbedding]) {
        const { version } = await fixture.client.models.role({ role: original.role });
        await fixture.client.models.setRole({ ...original, version });
      }
      await fixture.client.providers.update({
        provider: "openai",
        apiKey: { type: "clear" },
        baseUrl: { type: "clear" },
      });
    }
  }, 30_000);

  it("reconciles MCP and managed-Skill moves after their responses are lost", async () => {
    const retainedSkills = (
      await fixture.client.workspace({ path: fixture.root }).skills.listDiscovered()
    ).skills.filter((skill) => !(skill.scope === "user" && skill.name === managedSkillName));
    const callAfterCommitLoss = replayAfterCommitLoss(
      fixture.createRuntimeClient,
      "runtime-http-resource-cutpoint-e2e",
    );
    const server = "http-e2e-replay-cutpoint";
    const serverId = { origin: { type: "user" as const }, name: server };
    const { events } = await watchRuntimeEvents(fixture.client, {
      topics: ["mcp.changed", "skills.changed"],
    });

    try {
      await expect(
        callAfterCommitLoss("mcp.create", (faultClient) =>
          faultClient.mcp.create({
            connection: { type: "stdio", command: "runtime-http-e2e-replay-cutpoint" },
            description: "MCP replay cutpoint",
            enabled: false,
            handshakeSeconds: 0,
            name: server,
          }),
        ),
      ).resolves.toBeUndefined();
      await expect(nextUserMCPChange(events, server)).resolves.toMatchObject({
        servers: expect.arrayContaining([serverId]),
      });
      expect(
        (await fixture.client.mcp.list()).items.filter((entry) => entry.id.name === server),
      ).toHaveLength(1);

      const updateTarget = await readMCPDirectoryTarget(fixture.client, server);
      await expect(
        callAfterCommitLoss("mcp.update", (faultClient) =>
          faultClient.mcp.update({
            ...updateTarget,
            description: "MCP replay cutpoint updated",
          }),
        ),
      ).resolves.toBeUndefined();
      await expect(nextUserMCPChange(events, server)).resolves.toMatchObject({
        servers: expect.arrayContaining([serverId]),
      });
      expect(
        (await fixture.client.mcp.list()).items.find((entry) => entry.id.name === server),
      ).toMatchObject({
        id: serverId,
        description: "MCP replay cutpoint updated",
        status: { type: "disabled" },
      });

      const deleteTarget = await readMCPDirectoryTarget(fixture.client, server);
      await callAfterCommitLoss("mcp.delete", (faultClient) =>
        faultClient.mcp.delete(deleteTarget),
      );
      await expect(nextUserMCPChange(events, server)).resolves.toMatchObject({
        servers: expect.arrayContaining([serverId]),
      });
      expect(
        (await fixture.client.mcp.list()).items.some((entry) => entry.id.name === server),
      ).toBe(false);

      await callAfterCommitLoss("skills.library.archive", (faultClient) =>
        faultClient.skills.archive(managedSkillName),
      );
      await expect(nextRuntimeEvent(events, "skills.changed")).resolves.toMatchObject({
        type: "skills.changed",
      });
      await expect(fixture.client.skills.listLibrary()).resolves.toMatchObject({
        items: [expect.objectContaining({ name: managedSkillName, lifecycle: "archived" })],
      });
      await expect(
        fixture.client.workspace({ path: fixture.root }).skills.listDiscovered(),
      ).resolves.toMatchObject({
        skills: retainedSkills,
      });

      await callAfterCommitLoss("skills.library.restore", (faultClient) =>
        faultClient.skills.restore(managedSkillName),
      );
      await expect(nextRuntimeEvent(events, "skills.changed")).resolves.toMatchObject({
        type: "skills.changed",
      });
      await expect(fixture.client.skills.listLibrary()).resolves.toMatchObject({
        items: [expect.objectContaining({ name: managedSkillName, lifecycle: "active" })],
      });
    } finally {
      await deleteUserMCPServers(fixture.client, server);
      const managed = (await fixture.client.skills.listLibrary()).items.find(
        (skill) => skill.name === managedSkillName,
      );
      if (managed?.lifecycle === "archived") {
        await fixture.client.skills.restore(managedSkillName).catch(() => undefined);
      }
    }
  }, 30_000);
});
