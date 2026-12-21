import { installationTarget } from "@/features/plugins/adapters/packages";
import { execFile } from "node:child_process";
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join, resolve } from "node:path";
import { promisify } from "node:util";
import { describe, expect, it } from "vitest";
import { INSTALLATION_SCOPE } from "@flame/runtime-client";
import { RPC_HTTP } from "@flame/runtime-client/wire";
import { useRuntimeFixture } from "./fixture";
import { waitUntilReady, within } from "./observation";

const exec = promisify(execFile);

describe("Go Runtime ↔ HTTP ↔ TypeScript SDK: plugin streams", () => {
  const fixture = useRuntimeFixture("plugin-streams", { packages: [] });
  it("closes a plugin stream after its result or consumer failure", async () => {
    const packagePath = join(fixture.suiteRoot, "stream-probe-package");
    const extension = "io.github.tangerg.flame";
    await mkdir(join(packagePath, extension), { recursive: true });
    const executable = join(packagePath, "stream");
    const runtime = resolve(import.meta.dirname, "../../../../../runtime");
    await exec("go", ["build", "-o", executable, "./internal/bootstrap/testdata/stream-query"], {
      cwd: runtime,
    });
    const { stdout } = await exec(executable, ["describe"]);
    const contract = stdout.trim();
    const declaration = {
      protocol: "io.github.tangerg.flame/plugin/1",
      managedBackends: [{ id: "contributor", runtime: "native", entry: "stream" }],
      terminalViews: [
        {
          id: "records",
          title: "Records",
          contribution: "contributor",
          list: {
            method: "example.records/rows.v1",
            rows: "/page~1rows",
            key: "/row~1key",
            columns: [{ title: "Name", field: "/~0label" }],
            input: { "/filter~1name~0": { value: "selected" } },
            paging: { input: "/~1cursor", output: "/~0next" },
          },
        },
      ],
      contributions: [
        { id: "contributor", server: "contributor", contract: extension + "/stream.json" },
      ],
    };
    const manifest = {
      $schema: "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
      name: "example.stream-probe",
      version: "1.0.0",
      extensions: { [extension]: { declaration: extension + "/declaration.json" } },
    };
    await Promise.all([
      writeFile(join(packagePath, "plugin.json"), JSON.stringify(manifest)),
      writeFile(join(packagePath, extension, "declaration.json"), JSON.stringify(declaration)),
      writeFile(join(packagePath, extension, "stream.json"), contract),
    ]);
    await exec(
      "go",
      [
        "run",
        "./cmd/pluginpack",
        "-source",
        packagePath,
        "-archive",
        join(fixture.suiteRoot, "stream.zip"),
        "-os",
        process.platform,
        "-arch",
        process.arch === "x64" ? "amd64" : process.arch,
      ],
      { cwd: runtime },
    );
    const { value: archive } = await fixture.client.content.stage({
      purpose: "package",
      mediaType: "application/zip",
      name: "stream.zip",
      data: await readFile(join(fixture.suiteRoot, "stream.zip")),
    });
    const installation = await fixture.client.plugins.install({
      source: { kind: "upload", ref: archive.ref, sha256: archive.sha256 },
    });
    const reader = fixture.createRuntimeClient();
    try {
      await fixture.client.plugins.setEnabled({
        ...installationTarget(installation),
        enabled: true,
      });
      await waitUntilReady(fixture.baseUrl, () => fixture.processOutput);
      const released = (await fixture.getInstallation(installation.id)).release;
      expect(released.terminalViews).toMatchObject([
        {
          id: "records",
          list: {
            rows: "/page~1rows",
            key: "/row~1key",
            columns: [{ field: "/~0label" }],
            input: [{ path: "/filter~1name~0" }],
            paging: { input: "/~1cursor", output: "/~0next" },
          },
        },
      ]);
      const source = released.contributions.find((row) => row.id === "contributor")!.source;
      const request = {
        source,
        operation: "example.records/read.v1",
        target: { scope: INSTALLATION_SCOPE, reference: installation.id },
        input: {},
      };
      const accept = { Accept: `${RPC_HTTP.documentMediaType}, ${RPC_HTTP.streamMediaType}` };
      const nested = await fixture.postRPC(
        "plugins.stream",
        { route: request, input: request.input },
        accept,
      );
      await expect(nested.json()).resolves.toMatchObject({
        error: { data: { code: "invalid_params" } },
      });
      const invalidRoute = await fixture.postRPC(
        "plugins.stream",
        {
          ...request,
          target: { ...request.target, scope: "" },
        },
        accept,
      );
      await expect(invalidRoute.json()).resolves.toMatchObject({
        error: {
          data: {
            code: "invalid_params",
            field: "/target/scope",
          },
        },
      });
      const order: unknown[] = [];
      const release = Promise.withResolvers<void>();
      const firstArrived = Promise.withResolvers<void>();
      const outcome = reader.plugins
        .queryStream(
          request,
          async (chunk) => {
            order.push(chunk);
            if (chunk === "first") {
              firstArrived.resolve();
              await release.promise;
            }
          },
          (value) => value,
        )
        .then(
          (result) => ({ result }),
          (error: unknown) => {
            firstArrived.reject(error);
            return { error };
          },
        );
      try {
        await within(firstArrived.promise, "the installed plugin's first chunk");
        expect(order).toEqual(["first"]);
      } finally {
        release.resolve();
      }
      await expect(outcome).resolves.toEqual({ result: true });
      expect(order).toEqual(["first", "second"]);
      const refusal = new Error("consumer refused a benign stream chunk");
      const consumed: { chunk: unknown; signal: AbortSignal }[] = [];
      await expect(
        reader.plugins.queryStream(
          request,
          (chunk, signal) => {
            consumed.push({ chunk, signal });
            throw refusal;
          },
          (value) => value,
        ),
      ).rejects.toBe(refusal);
      expect(consumed).toMatchObject([{ chunk: "first", signal: { aborted: true } }]);
    } finally {
      await reader.close();
    }
  }, 30_000);
});
