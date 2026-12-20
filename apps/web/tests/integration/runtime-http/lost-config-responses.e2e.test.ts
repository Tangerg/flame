import { describe, expect, it } from "vitest";
import {
  deleteUserMCPServers,
  managedSkillTarget,
  nextInvalidation,
  nextUserMCPChange,
  readMCPServerTarget,
  watchCatalog,
  providerTarget,
} from "./observation";
import { managedSkillName, useRuntimeFixture } from "./fixture";
import { replayAfterCommitLoss } from "./transportFaults";

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: configuration commits after lost responses", () => {
  const fixture = useRuntimeFixture("lost-config-responses", {
    packages: ["mcp", "providers", "skills"],
  });

  it("reconciles provider and model-role commits after their responses are lost", async () => {
    const callAfterCommitLoss = replayAfterCommitLoss(fixture.createRuntimeClient);
    const originalUtility = await fixture.client.models.role({ role: "utility" });
    const originalEmbedding = await fixture.client.models.role({ role: "embedding" });
    const { events } = await watchCatalog(fixture.client, { topics: [{ name: "models" }] });

    try {
      const originalProvider = await providerTarget(fixture.client, "openai");
      const provider = await callAfterCommitLoss("providers.update", (faultClient) =>
        faultClient.providers.update({
          ...originalProvider,
          credential: { op: "set", value: "cutpoint-provider-secret" },
          baseUrl: fixture.providerBaseUrl,
        }),
      );
      expect(provider).toMatchObject({
        id: "openai",
        credential: { configured: true },
        credentialSource: "stored",
      });
      expect(JSON.stringify(provider)).not.toContain("cutpoint-provider-secret");
      await expect(nextInvalidation(events, "models")).resolves.toMatchObject({
        topic: { name: "models" },
      });
      await expect(fixture.client.providers.list()).resolves.toMatchObject({
        items: expect.arrayContaining([
          expect.objectContaining({
            id: "openai",
            credential: { configured: true },
            credentialSource: "stored",
            version: provider.version,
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
        await expect(nextInvalidation(events, "models")).resolves.toMatchObject({
          topic: { name: "models" },
        });
        await expect(fixture.client.models.role({ role: original.role })).resolves.toEqual(reply);
      }
    } finally {
      for (const original of [originalUtility, originalEmbedding]) {
        const { version } = await fixture.client.models.role({ role: original.role });
        await fixture.client.models.setRole({ ...original, version });
      }
      await fixture.client.providers.update({
        ...(await providerTarget(fixture.client, "openai")),
        credential: { op: "clear" },
        baseUrl: null,
      });
    }
  }, 30_000);

  it("reconciles MCP and managed-Skill moves after their responses are lost", async () => {
    const workspaceId = await fixture.resolveWorkspaceId(fixture.root);
    const retainedSkills = (await fixture.client.skills.discover({ workspaceId })).items.filter(
      (skill) => !(skill.scope === "user" && skill.name === managedSkillName),
    );
    const callAfterCommitLoss = replayAfterCommitLoss(fixture.createRuntimeClient);
    const server = "http-e2e-replay-cutpoint";
    const { events } = await watchCatalog(fixture.client, {
      topics: [{ name: "mcp" }, { name: "skills" }],
    });

    try {
      const connection = await fixture.stdio();
      const { id: serverId } = await callAfterCommitLoss("mcp.create", (faultClient) =>
        faultClient.mcp.create({
          connection,
          description: "MCP replay cutpoint",
          enabled: false,
          handshakeMs: 30000,
          name: server,
        }),
      );
      await expect(nextUserMCPChange(events, serverId)).resolves.toMatchObject({
        ref: { type: "Server", id: serverId },
      });
      expect(
        (await fixture.client.mcp.servers()).items.filter((entry) => entry.name === server),
      ).toHaveLength(1);

      const updateTarget = await readMCPServerTarget(fixture.client, server);
      await expect(
        callAfterCommitLoss("mcp.update", (faultClient) =>
          faultClient.mcp.update({
            ...updateTarget,
            description: "MCP replay cutpoint updated",
          }),
        ),
      ).resolves.toMatchObject({ id: serverId, description: "MCP replay cutpoint updated" });
      await expect(nextUserMCPChange(events, serverId)).resolves.toMatchObject({
        ref: { type: "Server", id: serverId },
      });
      expect(
        (await fixture.client.mcp.servers()).items.find((entry) => entry.name === server),
      ).toMatchObject({
        id: serverId,
        description: "MCP replay cutpoint updated",
        state: "disabled",
      });

      const deleteTarget = await readMCPServerTarget(fixture.client, server);
      await callAfterCommitLoss("mcp.delete", (faultClient) =>
        faultClient.mcp.delete(deleteTarget),
      );
      await expect(nextUserMCPChange(events, serverId)).resolves.toMatchObject({
        ref: { type: "Server", id: serverId },
      });
      expect(
        (await fixture.client.mcp.servers()).items.some((entry) => entry.name === server),
      ).toBe(false);

      const target = await managedSkillTarget(fixture.client, managedSkillName);
      const moved = await callAfterCommitLoss("skills.setState", (client) =>
        client.skills.setState({ ...target, state: "archived" }),
      );
      expect(moved).toMatchObject({
        id: target.skillId,
        state: "archived",
        provider: target.provider,
      });
      await expect(nextInvalidation(events, "skills")).resolves.toMatchObject({
        topic: { name: "skills" },
      });
      await expect(fixture.client.skills.library()).resolves.toMatchObject({
        items: [expect.objectContaining({ name: managedSkillName, state: "archived" })],
      });
      await expect(fixture.client.skills.discover({ workspaceId })).resolves.toMatchObject({
        items: retainedSkills,
      });

      await callAfterCommitLoss("skills.setState", (client) =>
        client.skills.setState({
          skillId: moved.id,
          version: moved.version,
          provider: moved.provider,
          state: "active",
        }),
      );
      await expect(nextInvalidation(events, "skills")).resolves.toMatchObject({
        topic: { name: "skills" },
      });
      await expect(fixture.client.skills.library()).resolves.toMatchObject({
        items: [expect.objectContaining({ name: managedSkillName, state: "active" })],
      });
    } finally {
      await deleteUserMCPServers(fixture.client, server);
      const managed = (await fixture.client.skills.library()).items.find(
        (skill) => skill.name === managedSkillName,
      );
      if (managed?.state === "archived") {
        await fixture.client.skills.setState({
          ...(await managedSkillTarget(fixture.client, managedSkillName)),
          state: "active",
        });
      }
    }
  }, 30_000);
});
