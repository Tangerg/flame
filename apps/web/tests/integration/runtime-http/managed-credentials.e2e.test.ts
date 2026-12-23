import { readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { releaseID } from "@/features/plugins/adapters/packages";
import { useRuntimeFixture } from "./fixture";
import { providerTarget } from "./observation";

describe("Runtime managed credentials", () => {
  const fixture = useRuntimeFixture("managed-credentials", { packages: ["providers", "mcp"] });

  it("keeps references bound to one source, recipient and purpose across restarts", async () => {
    const readProvider = async () =>
      (await fixture.client.providers.list({ provider: "openai-compatible" })).items[0]!;
    const { profile, baseUrl, id: provider } = await readProvider();
    if (!profile) throw new Error("provider profile unavailable");
    const { source } = profile;
    const { installationId, release, contributionId } = source;
    const connector = releaseID(await fixture.packageNamed("flame.mcp"));
    const evidence = join(fixture.root, "managed-launch.json");
    const process = await fixture.stdio([
      fixture.mcpFixturePath,
      "--record-launch=" + evidence,
      "",
      "with spaces",
    ]);
    const server = "managed-process";
    const url = "https://example.invalid/mcp";
    const key = crypto.randomUUID();
    const value = crypto.randomUUID();
    const grants = [
      {
        id: "provider-key",
        value: key,
        recipient: { installationId, release, contributionId, provider, baseUrl },
      },
      {
        id: "previous-release",
        value: key,
        recipient: { installationId, release: "0".repeat(64), contributionId, provider, baseUrl },
      },
      {
        id: "mcp-key",
        value,
        recipient: {
          ...connector,
          server,
          executableId: process.executable.id,
          executableVersion: process.executable.version,
          args: process.args,
          variable: "NEW_NAME",
        },
      },
      {
        id: "mcp-header",
        value,
        recipient: { ...connector, server: "managed-http", url, header: "X-Private" },
      },
    ];
    const config = join(fixture.runtimeStore, "managed-secrets.json");
    const restart = async (entries: typeof grants) => {
      await fixture.stopRuntimeProcess();
      await writeFile(config, JSON.stringify(entries), { mode: 0o600 });
      await fixture.startRuntimeProcess();
    };
    await restart(grants);
    const reference = (secretId: string) => ({ op: "reference" as const, secretId });
    const target = await providerTarget(fixture.client, provider);
    const invalid = { data: { code: "secret_invalid" } };
    await expect(
      fixture.client.providers.update({ ...target, credential: reference("previous-release") }),
    ).rejects.toMatchObject(invalid);
    await expect(
      fixture.client.providers.update({ ...target, credential: reference("mcp-key") }),
    ).rejects.toMatchObject(invalid);
    await expect(
      fixture.client.providers.update({
        ...target,
        baseUrl: "https://example.invalid",
        credential: reference("provider-key"),
      }),
    ).rejects.toMatchObject(invalid);
    const saved = await fixture.client.providers.update({
      ...target,
      credential: reference("provider-key"),
    });
    expect(saved).toMatchObject({ configured: true, credentialSource: "managed" });
    expect(JSON.stringify(saved)).not.toContain(key);
    expect(JSON.stringify(saved)).not.toContain("provider-key");

    const common = { enabled: false, handshakeMs: 8000 };
    const connection = { ...process, env: { NEW_NAME: reference("mcp-key") } };
    const draft = { ...common, name: server, connection };
    await expect(
      fixture.client.mcp.test({
        draft: { ...draft, connection: { ...connection, args: [...connection.args, "extra"] } },
      }),
    ).rejects.toMatchObject({ data: { code: "test_forbidden" } });
    await expect(
      fixture.client.mcp.create({
        ...draft,
        connection: { ...process, env: { new_name: reference("mcp-key") } },
      }),
    ).rejects.toMatchObject(invalid);
    const created = await fixture.client.mcp.create(draft);
    expect(JSON.stringify(created)).not.toContain(value);
    expect(JSON.stringify(created)).not.toContain("mcp-key");
    const http = {
      ...common,
      name: "managed-http",
      connection: {
        transport: "http" as const,
        url,
        headers: { "x-private": reference("mcp-header") },
      },
    };
    const stored = await fixture.client.mcp.create(http);
    await expect(
      fixture.client.mcp.update({
        serverId: stored.id,
        version: stored.version,
        connection: { ...http.connection, url: url + "/different" },
      }),
    ).rejects.toMatchObject(invalid);
    await expect(
      fixture.client.mcp.update({
        serverId: stored.id,
        version: stored.version,
        connection: { ...http.connection, authorization: reference("mcp-header") },
      }),
    ).rejects.toMatchObject(invalid);

    const request = { serverId: created.id, version: created.version };
    await restart(grants);
    expect(await readProvider()).toMatchObject({ credentialSource: "managed", configured: true });
    await expect(
      fixture.client.providers.test(await providerTarget(fixture.client, provider)),
    ).resolves.toMatchObject({ state: "reachable" });
    await expect(fixture.client.mcp.test(request)).resolves.toMatchObject({ state: "reachable" });
    expect(JSON.parse(await readFile(evidence, "utf8"))).toMatchObject({
      value,
      args: ["", "with spaces"],
    });
    await restart([]);
    expect(await readProvider()).toMatchObject({ credentialSource: "managed", configured: false });
    await expect(fixture.client.mcp.test(request)).rejects.toMatchObject({
      data: { code: "test_forbidden" },
    });
    await expect(
      fixture.client.providers.update({
        ...(await providerTarget(fixture.client, provider)),
        credential: { op: "clear" },
      }),
    ).resolves.toMatchObject({ credentialSource: "env" });
    await fixture.client.mcp.delete(request);
  }, 60000);
});
