import mcpProtocol from "@flame/backend-sdk/mcp/protocol" with { type: "json" };
import protocol from "@flame/backend-sdk/protocol" with { type: "json" };
import { rolldown } from "rolldown";
import { buildBackend } from "@flame/backend-sdk/build";
import { createTranslator } from "@flame/component-sdk";
import { randomUUID } from "node:crypto";
import {
  mkdtemp,
  readFile,
  realpath,
  rm,
  watch,
  writeFile,
} from "node:fs/promises";
import { DatabaseSync } from "node:sqlite";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { afterAll, afterEach, beforeAll, beforeEach, expect, it } from "vitest";
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StdioClientTransport } from "@modelcontextprotocol/sdk/client/stdio.js";
import {
  Capability,
  declareMethod,
  PROTOCOL,
  decodeReply,
  digestJSON,
  parseJSON,
} from "@flame/backend-sdk/mcp";
import { z } from "zod";
import descriptor, { METHODS } from "../contracts/capability";
import { digest } from "./document";
import { inspectFile } from "./formats";
import { OfficePackage } from "./formats/archive";
import { LIMITS } from "../contracts/limits";
import { mergeSuggestion as adoptDocumentSuggestion } from "../component/docs-draft";
import { commentLocation, quoteOf } from "../component/comments";
import { DocumentNavigation } from "../component/documentNavigation";
import { en } from "../component/locales/en";
const bundlePreparationTimeoutMilliseconds = 60_000;
const requestTimeoutMilliseconds = 90_000;
const scenarioTimeoutMilliseconds = 90_000;
const maximumBackendDiagnosticCodeUnits = 16_000;
const toolReceiptMethodName = declareMethod(parseJSON(protocol.toolReceipt))
  .descriptor.name;
let compiled;
const cleanup = [];
beforeAll(async () => {
  compiled = await mkdtemp(
    join(await realpath(tmpdir()), "flame-deliverables-bundle-"),
  );
  await buildBackend({
    target: protocol.constants.nodeTarget,
    maximumFrameBytes: protocol.constants.maximumFrameBytes,
    input: fileURLToPath(new URL("./start.ts", import.meta.url)),
    directory: compiled,
    compiler: rolldown,
  });
}, bundlePreparationTimeoutMilliseconds);
afterEach(async () => {
  const failures = [];
  for (const close of cleanup.splice(0).reverse()) {
    try {
      await close();
    } catch (failure) {
      failures.push(failure);
    }
  }
  if (failures.length === 1) throw failures[0];
  if (failures.length > 1)
    throw new AggregateError(failures, "protocol fixture cleanup failed");
});
afterAll(async () => {
  if (compiled)
    await rm(compiled, {
      recursive: true,
      force: true,
    });
});
const response = z.record(z.string(), z.unknown());
const provenance = {
  sources: [
    {
      title: "Fixture evidence",
      uri: "https://example.invalid/source",
      note: "offline fixture; not fetched",
    },
  ],
  assumptions: ["Numbers are illustrative"],
  units: "USD",
  reproduction: "Authored from the retained create command.",
};
async function connect(dataDirectory, temporaryDirectory, environment = {}) {
  if (dataDirectory === undefined) {
    dataDirectory = await mkdtemp(
      join(await realpath(tmpdir()), "flame-deliverables-protocol-"),
    );
    const directory = dataDirectory;
    cleanup.push(() =>
      rm(directory, {
        recursive: true,
        force: true,
      }),
    );
  }
  const client = new Client({
    name: "deliverables-test",
    version: "1",
  });
  const transport = new StdioClientTransport({
    command: process.execPath,
    args: [join(compiled, "start.mjs")],
    env: {
      ...environment,
      PLUGIN_DATA: dataDirectory,
      PLUGIN_ROOT: compiled,
      ...(temporaryDirectory ? { TMPDIR: temporaryDirectory } : {}),
    },
    stderr: "pipe",
  });
  let stderr = "";
  transport.stderr?.on("data", (chunk) => {
    stderr = (stderr + chunk.toString()).slice(
      -maximumBackendDiagnosticCodeUnits,
    );
  });
  const ended = Promise.withResolvers();
  client.onclose = ended.resolve;
  const close = async () => {
    try {
      await client.close();
    } finally {
      // Stdio close can return after signalling; its event confirms exit before removing data.
      await ended.promise;
    }
  };
  cleanup.push(close);
  try {
    await client.connect(transport);
  } catch (cause) {
    throw new Error(`packaged backend failed: ${stderr}`, { cause });
  }
  const described = decodeReply(
    await client.request(
      {
        method: mcpProtocol.constants.describeMethod,
        params: { protocol: PROTOCOL },
      },
      response,
    ),
  );
  const methods = new Map(
    described.methods.map((method) => [method.name, declareMethod(method)]),
  );
  const capability = new Capability(
    described.capabilities.find((entry) => entry.name === "deliverables")
      .contract,
  );
  expect(capability.identity).toBe(new Capability(descriptor).identity);
  await client.request(
    {
      method: mcpProtocol.constants.setupMethod,
      params: {
        protocol: PROTOCOL,
        contributions: [
          {
            id: "deliverables",
            export: "deliverables",
            requires: [],
          },
        ],
      },
    },
    response,
  );
  await client.request(
    {
      method: mcpProtocol.constants.activateMethod,
      params: { protocol: PROTOCOL },
    },
    response,
  );
  const meta = (id, origin) => ({
    [mcpProtocol.constants.invocationMetadataKey]: {
      id,
      origin,
      target: {
        scope: "installation",
        reference: "deliverables.fixture",
      },
    },
  });
  async function invoke(
    name,
    input,
    id = randomUUID(),
    timeout = requestTimeoutMilliseconds,
  ) {
    const method = methods.get(name);
    const member =
      descriptor.methods.some((entry) => entry.name === name) ||
      name === mcpProtocol.constants.receiptMethod;
    return decodeReply(
      await client.request(
        {
          method: mcpProtocol.constants.invokeMethod,
          params: {
            protocol: PROTOCOL,
            method: name,
            contract: method.identity,
            input,
            ...(member
              ? {
                  export: "deliverables",
                  capability: capability.identity,
                }
              : {}),
            ...(method.descriptor.kind === "command" ? { commandId: id } : {}),
            _meta: meta(`caller.${id}`, "human"),
          },
        },
        response,
        { timeout },
      ),
    );
  }
  return {
    dataDirectory,
    close,
    async crash() {
      const pid = transport.pid;
      if (pid === null) throw new Error("packaged backend has already exited");
      process.kill(pid, "SIGKILL");
      await ended.promise;
    },
    invoke,
    tools: () => client.listTools(),
    tool: (name, input, id = randomUUID(), project) =>
      client.callTool(
        {
          name,
          arguments: input,
          _meta: {
            ...meta(id, "model"),
            [mcpProtocol.constants.toolContextMetadataKey]: {
              cwd: dataDirectory,
              ...(project ? { project } : {}),
            },
          },
        },
        undefined,
        { timeout: requestTimeoutMilliseconds },
      ),
  };
}
beforeEach(async (context) => {
  context.backend = await connect();
});
it.runIf(process.env.FLAME_DELIVERABLES_NATIVE_TESTS === "1")(
  "native renderer failures settle the original command before and after restart",
  async ({ backend: first }) => {
    const document = await first.invoke(METHODS.create, {
      title: "Renderer receipt",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Renderer receipt",
        blocks: [{ type: "paragraph", runs: [{ text: "Receipt fixture" }] }],
      }),
      provenance,
    });
    const input = { id: document.documentId, revision: document.id };
    await first.close();
    const tools = await mkdtemp(
      join(await realpath(tmpdir()), "flame-renderer-tools-"),
    );
    cleanup.push(() => rm(tools, { recursive: true, force: true }));
    const worker = join(tools, "pdfinfo");
    await writeFile(worker, "#!/bin/bash\nexit 7\n", { mode: 0o700 });
    const current = await connect(first.dataDirectory, undefined, {
      FLAME_DELIVERABLES_OFFICE: process.env.FLAME_DELIVERABLES_OFFICE,
      FLAME_DELIVERABLES_PDFINFO: worker,
      FLAME_DELIVERABLES_PDFTOPPM: worker,
      FLAME_DELIVERABLES_TOOL_ROOTS: JSON.stringify([
        ...JSON.parse(process.env.FLAME_DELIVERABLES_TOOL_ROOTS ?? "[]"),
        tools,
      ]),
    });
    const request = (id) => ({
      id,
      method: METHODS.render,
      inputDigest: digestJSON(input),
    });
    await expect(
      current.invoke(METHODS.render, input, "failed-render"),
    ).rejects.toMatchObject({
      code: "process_failed",
      message: expect.stringContaining("status 7"),
    });
    await writeFile(worker, '#!/bin/bash\nkill -TERM "$$"\n');
    await expect(
      current.invoke(METHODS.render, input, "signaled-render"),
    ).rejects.toMatchObject({
      code: "process_failed",
      message: expect.stringMatching(/SIGTERM|status 143$/u),
    });
    // A stopped worker uses no CPU and stays alive until the production deadline retires it.
    await writeFile(worker, '#!/bin/bash\nkill -STOP "$$"\n');
    await expect(
      current.invoke(
        METHODS.render,
        input,
        "timed-render",
        LIMITS.processMs + 30_000,
      ),
    ).rejects.toMatchObject({ code: "engine_timeout" });
    const receipt = await current.invoke(
      mcpProtocol.constants.receiptMethod,
      request("timed-render"),
    );
    expect(receipt).toMatchObject({
      found: true,
      reply: { failure: { code: "engine_timeout" } },
    });
    await current.close();
    const reopened = await connect(first.dataDirectory);
    expect(
      await reopened.invoke(
        mcpProtocol.constants.receiptMethod,
        request("timed-render"),
      ),
    ).toEqual(receipt);
    await expect(
      reopened.invoke(METHODS.render, input, "timed-render"),
    ).rejects.toMatchObject(receipt.reply.failure);
    expect(
      (await reopened.invoke(METHODS.read, { id: document.documentId }))
        .assessments,
    ).toEqual([]);
  },
  LIMITS.processMs + scenarioTimeoutMilliseconds,
);
it(
  "packaged creation, native edit, transfer and original receipt survive restart without content duplication",
  async ({ backend: first }) => {
    const input = {
      title: "Quarterly report",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Quarterly report",
        blocks: [
          {
            type: "paragraph",
            heading: 1,
            runs: [{ text: "Quarterly report" }],
          },
          {
            type: "paragraph",
            runs: [{ text: "Revenue is 100 USD." }],
          },
        ],
      }),
      provenance,
    };
    const original = "create-report";
    const created = await first.invoke(METHODS.create, input, original);
    expect(created.operation).toBe("create");
    const read = await first.invoke(METHODS.read, { id: created.documentId });
    const item = JSON.parse(read.inspectionJSON).items.find(
      (item) => item.text === "Revenue is 100 USD.",
    );
    expect(item).toBeDefined();
    const edit = {
      id: created.documentId,
      expectedRevision: created.id,
      operationsJSON: JSON.stringify({
        operations: [
          {
            type: "replaceText",
            id: item.id,
            expect: item.text,
            text: "Revenue is 112 USD.",
          },
        ],
      }),
    };
    const changed = await first.invoke(METHODS.edit, edit, "edit-report");
    expect(changed.parent).toBe(created.id);
    expect(changed.sha256).not.toBe(created.sha256);
    const describe = (revision) =>
      first.invoke(METHODS.describe, { id: created.documentId, revision });
    expect(await describe(created.id)).toEqual({
      title: "Quarterly report",
      format: "docx",
      preview: "Revenue is 100 USD.",
    });
    expect(await describe(changed.id)).toEqual({
      title: "Quarterly report",
      format: "docx",
      preview: "Revenue is 112 USD.",
    });
    await expect(
      first.invoke(METHODS.edit, edit, "stale-edit"),
    ).rejects.toMatchObject({ code: "revision_conflict" });
    const exported = await first.invoke(
      METHODS.export,
      {
        id: created.documentId,
        revision: changed.id,
        kind: "native",
      },
      "export-native",
    );
    const downloaded = await first.invoke(METHODS.download, {
      assetId: exported.id,
      offset: 0,
      length: LIMITS.chunkBytes,
    });
    expect(downloaded.done).toBe(true);
    const bytes = Buffer.from(downloaded.base64, "base64");
    expect(bytes.length).toBe(exported.size);
    expect(digest(bytes)).toBe(exported.sha256);
    expect(
      (await inspectFile("docx", bytes)).items.some(
        (item) => item.text === "Revenue is 112 USD.",
      ),
    ).toBe(true);
    const historical = await first.invoke(METHODS.read, {
      id: created.documentId,
      revision: created.id,
    });
    expect(historical.inspectionJSON).toContain("Revenue is 100 USD.");
    expect(historical.assessments).toEqual([]);
    await expect(
      first.invoke(
        METHODS.render,
        {
          id: created.documentId,
          revision: changed.id,
        },
        "unconfigured-render",
      ),
    ).rejects.toBeInstanceOf(Error);
    await first.close();
    const next = await connect(first.dataDirectory);
    expect(await next.invoke(METHODS.create, input, original)).toEqual(created);
    expect(
      await next.invoke(mcpProtocol.constants.receiptMethod, {
        id: "edit-report",
        method: METHODS.edit,
        inputDigest: digestJSON(edit),
      }),
    ).toEqual({
      found: true,
      reply: { value: changed },
    });
    expect(
      (await next.invoke(METHODS.read, { id: created.documentId })).revision.id,
    ).toBe(changed.id);
    const restore = {
      id: created.documentId,
      expectedRevision: changed.id,
      revision: created.id,
    };
    const restored = await next.invoke(
      METHODS.restore,
      restore,
      "restore-report",
    );
    expect(restored).toMatchObject({
      operation: "restore",
      parent: changed.id,
      restored: created.id,
      sha256: created.sha256,
    });
    await expect(
      next.invoke(METHODS.restore, restore, "stale-restore"),
    ).rejects.toMatchObject({ code: "revision_conflict" });
    await expect(
      next.invoke(
        METHODS.restore,
        { ...restore, expectedRevision: restored.id },
        "current-restore",
      ),
    ).rejects.toMatchObject({ code: "invalid_restore" });
    expect(
      (
        await next.invoke(METHODS.history, { id: created.documentId, limit: 8 })
      ).entries.map((entry) => entry.id),
    ).toEqual([restored.id, changed.id, created.id]);
    await next.invoke(
      METHODS.remove,
      {
        id: created.documentId,
        expectedRevision: restored.id,
      },
      "remove-report",
    );
    expect(await next.invoke(METHODS.create, input, original)).toEqual(created);
    expect(await next.invoke(METHODS.list, { limit: 10 })).toEqual({
      entries: [],
    });
    await expect(
      next.invoke(METHODS.download, {
        assetId: exported.id,
        offset: 0,
        length: 1,
      }),
    ).rejects.toMatchObject({ code: "asset_not_found" });
  },
  scenarioTimeoutMilliseconds,
);
it(
  "reopening the archive settles a command interrupted before publication",
  async ({ backend: first }) => {
    await first.close();
    const temporaryDirectory = await mkdtemp(
      join(first.dataDirectory, "format-"),
    );
    const old = await connect(first.dataDirectory, temporaryDirectory);
    const input = {
      title: "Interrupted report",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Interrupted report",
        blocks: [{ type: "paragraph", runs: [{ text: "Draft content." }] }],
      }),
      provenance,
    };
    const command = "interrupted-create";
    const changes = watch(temporaryDirectory, {
      signal: AbortSignal.timeout(requestTimeoutMilliseconds),
    });
    const started = changes.next();
    const pending = old
      .invoke(METHODS.create, input, command)
      .catch((error) => error);
    try {
      // The format workspace is created only after the command is admitted.
      expect((await started).done).toBe(false);
      await old.crash();
    } finally {
      await changes.return();
    }
    expect(await pending).toBeInstanceOf(Error);
    const database = new DatabaseSync(
      join(first.dataDirectory, "deliverables.db"),
      { readOnly: true },
    );
    try {
      expect(
        database.prepare("SELECT reply FROM commands WHERE id=?").get(command),
      ).toEqual({ reply: null });
    } finally {
      database.close();
    }
    const next = await connect(first.dataDirectory);
    const receipt = await next.invoke(mcpProtocol.constants.receiptMethod, {
      id: command,
      method: METHODS.create,
      inputDigest: digestJSON(input),
    });
    expect(receipt).toMatchObject({
      found: true,
      reply: { failure: { code: "interrupted" } },
    });
    await expect(
      next.invoke(METHODS.create, input, command),
    ).rejects.toMatchObject({ code: "interrupted" });
    expect(await next.invoke(METHODS.list, { limit: 8 })).toEqual({
      entries: [],
    });
    const retried = await next.invoke(METHODS.create, input);
    const after = await next.invoke(METHODS.list, { limit: 8 });
    expect(after.entries.map((entry) => entry.id)).toEqual([retried.documentId]);
  },
  scenarioTimeoutMilliseconds,
);
it(
  "model tools create editable workbook and chart slides in the calling Run's Project through the same owner and recover the exact tool outcome",
  async ({ backend }) => {
    const result = await backend.invoke(METHODS.catalog, {});
    const formats = JSON.parse(result.formatsJSON).formats;
    const project = { xlsx: "prj_payments", pptx: undefined };
    for (const format of ["xlsx", "pptx"]) {
      const input = {
        title: `Native ${format}`,
        format,
        content_json: formats.find((entry) => entry.format === format)
          .exampleJSON,
        provenance,
      };
      const id = `tool-${format}`;
      const output = await backend.tool("create", input, id, project[format]);
      expect(output.isError, JSON.stringify(output)).not.toBe(true);
      const native = output.structuredContent.value;
      expect(native.format).toBe(format);
      const read = await backend.invoke(METHODS.read, {
        id: native.documentId,
      });
      expect(read.revision.provenance).toEqual(provenance);
      expect(read.inspectionJSON).toContain(
        format === "xlsx" ? "formula" : "chart",
      );
      const receipt = await backend.invoke(toolReceiptMethodName, {
        id: `${protocol.constants.toolCommandPrefix}${id}`,
        method: "create",
        inputDigest: digestJSON(input),
      });
      expect(receipt.result).toBeDefined();
      expect(receipt.result.output).toEqual({
        content: output.content.map((part) => ({
          kind: "text",
          text: part.text,
        })),
        details: output.structuredContent,
      });
      expect(await backend.tool("create", input, id, project[format])).toEqual(
        output,
      );
    }
    const formatsIn = (entries) => entries.map((entry) => entry.format);
    const listed = await backend.tool(
      "list",
      { limit: LIMITS.pageSize },
      undefined,
      "prj_payments",
    );
    expect(formatsIn(listed.structuredContent.value.entries)).toEqual(["xlsx"]);
    const unscoped = await backend.invoke(METHODS.list, {
      limit: LIMITS.pageSize,
    });
    expect(formatsIn(unscoped.entries)).toEqual(["pptx", "xlsx"]);
  },
  scenarioTimeoutMilliseconds,
);
it(
  "verified chunked import preserves native bytes and rejects wrong hashes without consuming the upload",
  async ({ backend }) => {
    const content = JSON.stringify({
      title: "Import source",
      blocks: [
        {
          type: "paragraph",
          runs: [{ text: "Original bytes" }],
        },
      ],
    });
    const native = await backend.invoke(METHODS.create, {
      title: "Import source",
      format: "docx",
      contentJSON: content,
      provenance,
    });
    const chunk = await backend.invoke(METHODS.download, {
      assetId: native.id,
      offset: 0,
      length: LIMITS.chunkBytes,
    });
    const bytes = Buffer.from(chunk.base64, "base64");
    for (const valid of [false, true]) {
      const upload = await backend.invoke(METHODS.upload, {
        size: bytes.length,
        sha256: valid ? digest(bytes) : digest("other"),
      });
      const middle = Math.floor(bytes.length / 2);
      await backend.invoke(METHODS.append, {
        uploadId: upload.id,
        offset: 0,
        base64: bytes.subarray(0, middle).toString("base64"),
      });
      await backend.invoke(METHODS.append, {
        uploadId: upload.id,
        offset: middle,
        base64: bytes.subarray(middle).toString("base64"),
      });
      const request = {
        title: "Imported",
        format: "docx",
        uploadId: upload.id,
        provenance,
      };
      if (!valid) {
        await expect(
          backend.invoke(METHODS.import, request),
        ).rejects.toMatchObject({ code: "incomplete_upload" });
        expect(await backend.invoke(METHODS.uploads, {})).toContainEqual(
          expect.objectContaining({ id: upload.id }),
        );
        await backend.invoke(METHODS.discard, { uploadId: upload.id });
      } else {
        const imported = await backend.invoke(METHODS.import, request);
        expect(imported.sha256).toBe(native.sha256);
        expect(imported.operation).toBe("import");
        expect(await backend.invoke(METHODS.uploads, {})).toEqual([]);
      }
    }
  },
  scenarioTimeoutMilliseconds,
);
it(
  "describes an imported PDF by its archive title and format",
  async ({ backend }) => {
    const bytes = await readFile(
      new URL("./testdata/research-quote.pdf", import.meta.url),
    );
    const upload = await backend.invoke(METHODS.upload, {
      size: bytes.length,
      sha256: digest(bytes),
    });
    await backend.invoke(METHODS.append, {
      uploadId: upload.id,
      offset: 0,
      base64: bytes.toString("base64"),
    });
    const title = "Equipment quote";
    const revision = await backend.invoke(METHODS.import, {
      title,
      format: "pdf",
      uploadId: upload.id,
      provenance,
    });
    expect(
      await backend.invoke(METHODS.describe, {
        id: revision.documentId,
        revision: revision.id,
      }),
    ).toEqual({ title, format: "pdf" });
  },
  scenarioTimeoutMilliseconds,
);
it(
  "workbook creation preserves worksheet names or refuses the entire document",
  async ({ backend }) => {
    const create = (name) =>
      backend.invoke(METHODS.create, {
        title: "Monthly sales",
        format: "xlsx",
        contentJSON: JSON.stringify({
          title: "Monthly sales",
          sheets: [
            { name, cells: [] },
            { name: "Forecast", cells: [] },
          ],
        }),
        provenance,
      });
    const name = "📊".repeat(15) + "A";
    const created = await create(name);
    const layout = await backend.invoke(METHODS.sheets, {
      id: created.documentId,
      revision: created.id,
    });
    expect(JSON.parse(layout.layoutJSON).sheets[0].name).toBe(name);
    expect(
      await backend.invoke(METHODS.describe, {
        id: created.documentId,
        revision: created.id,
      }),
    ).toEqual({
      title: "Monthly sales",
      format: "xlsx",
      preview: `${name} · Forecast`,
    });
    await expect(create(name + "B")).rejects.toMatchObject({
      code: "invalid_native",
    });
    const listed = await backend.invoke(METHODS.list, { limit: 10 });
    expect(listed.entries.map((entry) => entry.id)).toEqual([
      created.documentId,
    ]);
  },
  scenarioTimeoutMilliseconds,
);
it(
  "live sheet edits keep independent concurrent cells, refuse stale and locked cells and project the native workbook",
  async ({ backend }) => {
    const created = await backend.invoke(METHODS.create, {
      title: "Regional revenue",
      format: "xlsx",
      contentJSON: JSON.stringify({
        title: "Regional revenue",
        sheets: [
          {
            name: "Revenue",
            cells: [
              { address: "A1", value: { type: "string", value: "Region" } },
              { address: "B1", value: { type: "string", value: "Revenue" } },
              { address: "A2", value: { type: "string", value: "North" } },
              { address: "B2", value: { type: "number", value: 100 } },
              { address: "A3", value: { type: "string", value: "South" } },
              { address: "B3", value: { type: "number", value: 200 } },
              {
                address: "B4",
                value: { type: "formula", value: "=SUM(B2:B3)" },
              },
              { address: "D1", value: { type: "string", value: "Note" } },
            ],
            merges: ["D1:E1"],
            freezeRows: 1,
          },
        ],
      }),
      provenance,
    });
    const id = created.documentId;
    const sheets = async (revision) =>
      JSON.parse(
        (await backend.invoke(METHODS.sheets, { id, revision })).layoutJSON,
      ).sheets;
    const edit = (expectedRevision, operations, command) =>
      backend.invoke(
        METHODS.edit,
        {
          id,
          expectedRevision,
          operationsJSON: JSON.stringify({ operations }),
        },
        command,
      );
    const [sheet] = await sheets(created.id);
    const cell = (view, ref) => view.cells.find((entry) => entry.ref === ref);
    expect(sheet).toMatchObject({
      name: "Revenue",
      rows: 4,
      columns: 5,
      frozen: { rows: 1, columns: 0 },
      locked: [{ range: "D1:E1", reason: "merge", anchor: "D1" }],
    });
    expect(cell(sheet, "B2")).toMatchObject({
      shown: { type: "number", value: 100 },
      input: { type: "number", value: 100 },
    });
    expect(cell(sheet, "B4").input).toEqual({
      type: "formula",
      value: "=SUM(B2:B3)",
    });
    const setCell = (view, ref, value) => ({
      type: "setCell",
      id: `${view.id}!${ref}`,
      expect: cell(view, ref)?.expect ?? "",
      value,
    });

    const byHuman = await edit(
      created.id,
      [setCell(sheet, "B2", { type: "number", value: 150 })],
      "human-cell",
    );
    const byAgent = await edit(
      byHuman.id,
      [
        setCell(sheet, "A3", { type: "string", value: "South (revised)" }),
        setCell(sheet, "C2", { type: "string", value: "checked" }),
      ],
      "agent-cells",
    );
    const [current] = await sheets(byAgent.id);
    expect(cell(current, "B2").shown).toEqual({ type: "number", value: 150 });
    expect(cell(current, "A3").shown).toEqual({
      type: "string",
      value: "South (revised)",
    });
    expect(cell(current, "C2").input).toEqual({
      type: "string",
      value: "checked",
    });
    expect(cell(current, "B4").shown).toEqual({ type: "blank" });
    await expect(
      edit(
        byAgent.id,
        [setCell(sheet, "B2", { type: "number", value: 999 })],
        "stale-cell",
      ),
    ).rejects.toMatchObject({ code: "invalid_native" });
    await expect(
      edit(
        byAgent.id,
        [setCell(current, "E1", { type: "string", value: "inside merge" })],
        "locked-cell",
      ),
    ).rejects.toMatchObject({ code: "invalid_native" });
    expect(await sheets()).toEqual([current]);

    const outline = await backend.tool("read_sheets", { id });
    expect(outline.isError, JSON.stringify(outline)).not.toBe(true);
    expect(JSON.parse(outline.content[0].text).value).toMatchObject({
      revision: byAgent.id,
      sheets: [{ id: sheet.id, name: "Revenue", cells: current.cells.length }],
    });
  },
  scenarioTimeoutMilliseconds,
);
it(
  "live document edits keep independent concurrent blocks, refuse stale and overlapping ones and project the native body",
  async ({ backend }) => {
    const created = await backend.invoke(METHODS.create, {
      title: "Launch brief",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Launch brief",
        blocks: [
          { type: "paragraph", heading: 1, runs: [{ text: "Launch brief" }] },
          {
            type: "paragraph",
            runs: [
              { text: "Ship the " },
              { text: "beta", bold: true },
              { text: " in March." },
            ],
          },
          {
            type: "table",
            headers: ["Owner", "Task"],
            rows: [["Ana", "Docs"]],
          },
          { type: "paragraph", runs: [{ text: "Risks remain." }] },
        ],
      }),
      provenance,
    });
    const id = created.documentId;
    const blocks = async (revision) =>
      JSON.parse(
        (await backend.invoke(METHODS.blocks, { id, revision })).layoutJSON,
      ).blocks;
    const edit = (expectedRevision, operations, command) =>
      backend.invoke(
        METHODS.edit,
        {
          id,
          expectedRevision,
          operationsJSON: JSON.stringify({ operations }),
        },
        command,
      );
    const text = (block) => block.runs.map((run) => run.text).join("");
    const paragraph = (view, value) =>
      view.find((block) => block.kind === "paragraph" && text(block) === value);
    const original = await blocks(created.id);
    const heading = paragraph(original, "Launch brief");
    const plan = paragraph(original, "Ship the beta in March.");
    const risks = paragraph(original, "Risks remain.");
    const table = original.find((block) => block.kind === "table");
    expect(heading.style).toBe("Heading1");
    expect(plan.runs.map((run) => [run.text, run.bold])).toEqual([
      ["Ship the ", false],
      ["beta", true],
      [" in March.", false],
    ]);
    expect(table.rows).toEqual([
      ["Owner", "Task"],
      ["Ana", "Docs"],
    ]);

    const month = plan.runs[2];
    const byHuman = await edit(
      created.id,
      [
        {
          type: "replaceText",
          id: month.id,
          expect: month.text,
          text: " in April.",
        },
        {
          type: "setParagraphStyle",
          id: risks.id,
          expect: risks.expect,
          style: "Heading2",
        },
      ],
      "human-blocks",
    );
    const byAgent = await edit(
      byHuman.id,
      [
        {
          type: "insertParagraph",
          after: table.id,
          expect: table.expect,
          text: "Owners confirm by Friday.",
        },
        { type: "insertParagraph", text: "Draft", style: "Heading3" },
      ],
      "agent-blocks",
    );
    const current = await blocks(byAgent.id);
    expect(
      current.map((block) =>
        block.kind === "paragraph" ? [block.style, text(block)] : block.kind,
      ),
    ).toEqual([
      ["Heading3", "Draft"],
      ["Heading1", "Launch brief"],
      [expect.any(String), "Ship the beta in April."],
      "table",
      [expect.any(String), "Owners confirm by Friday."],
      ["Heading2", "Risks remain."],
    ]);
    await expect(
      edit(
        byAgent.id,
        [{ type: "deleteBlock", id: plan.id, expect: plan.expect }],
        "stale-block",
      ),
    ).rejects.toMatchObject({ code: "invalid_native" });
    const revised = paragraph(current, "Ship the beta in April.");
    await expect(
      edit(
        byAgent.id,
        [
          { type: "deleteBlock", id: revised.id, expect: revised.expect },
          {
            type: "replaceText",
            id: revised.runs[0].id,
            expect: revised.runs[0].text,
            text: "Launch the ",
          },
        ],
        "overlapping-block",
      ),
    ).rejects.toMatchObject({ code: "invalid_native" });
    expect(await blocks()).toEqual(current);

    const outline = await backend.tool("read_blocks", { id });
    expect(outline.isError, JSON.stringify(outline)).not.toBe(true);
    expect(JSON.parse(outline.content[0].text).value).toMatchObject({
      revision: byAgent.id,
      blocks: current.length,
      tables: 1,
      headings: [
        { index: 0, style: "Heading3", text: "Draft" },
        { index: 1, style: "Heading1", text: "Launch brief" },
        { index: 5, style: "Heading2", text: "Risks remain." },
      ],
    });
  },
  scenarioTimeoutMilliseconds,
);
it(
  "live slide edits keep independent concurrent changes, refuse stale ones and leave valid native packages",
  async ({ backend }) => {
    const created = await backend.invoke(METHODS.create, {
      title: "Review deck",
      format: "pptx",
      contentJSON: JSON.stringify({
        title: "Review deck",
        slides: [
          {
            title: "Revenue",
            elements: [
              {
                type: "text",
                x: 0.5,
                y: 0.5,
                width: 6,
                height: 1,
                text: "Revenue grew",
              },
              {
                type: "shape",
                shape: "rect",
                x: 0.5,
                y: 2,
                width: 2,
                height: 1,
                fill: "245B78",
              },
              {
                type: "chart",
                chart: "bar",
                title: "Regional revenue",
                x: 4,
                y: 2,
                width: 6,
                height: 4,
                series: [
                  {
                    name: "Revenue (USD million)",
                    labels: ["Q1", "Q2"],
                    values: [100, 112],
                  },
                ],
              },
            ],
            notes: "Explain the growth",
          },
        ],
      }),
      provenance,
    });
    const id = created.documentId;
    expect(
      await backend.invoke(METHODS.describe, { id, revision: created.id }),
    ).toEqual({
      title: "Review deck",
      format: "pptx",
      preview: "Revenue grew",
    });
    const layout = async (revision) =>
      JSON.parse(
        (await backend.invoke(METHODS.slides, { id, revision })).layoutJSON,
      );
    const edit = (expectedRevision, operations, command) =>
      backend.invoke(
        METHODS.edit,
        {
          id,
          expectedRevision,
          operationsJSON: JSON.stringify({ operations }),
        },
        command,
      );
    const native = async (revision) => {
      const chunk = await backend.invoke(METHODS.download, {
        assetId: revision.native.id,
        offset: 0,
        length: LIMITS.chunkBytes,
      });
      expect(chunk.done).toBe(true);
      return OfficePackage.open("pptx", Buffer.from(chunk.base64, "base64"));
    };
    const [slide] = (await layout(created.id)).slides;
    const title = slide.elements.find((element) => element.kind === "text");
    const shape = slide.elements.find((element) => element.kind === "shape");
    const chart = slide.elements.find((element) => element.kind === "chart");
    expect(chart.chart).toEqual({
      type: "bar",
      workbook: "chart",
      legendPosition: "b",
      data: {
        categories: ["Q1", "Q2"],
        series: [{ name: "Revenue (USD million)", values: [100, 112] }],
      },
    });
    expect(slide.notes.map((run) => run.text)).toEqual(["Explain the growth"]);
    const suggestion = await backend.tool("suggest", {
      id,
      revision: created.id,
      note: "Review the chart title and speaker notes.",
      operations_json: JSON.stringify({
        operations: [
          { run: chart.text[0], text: "Regional revenue rose" },
          {
            run: slide.notes[0],
            text: "Explain the quarter-on-quarter growth",
          },
        ].map(({ run, text }) => ({
          type: "replaceText",
          id: run.id,
          expect: run.text,
          text,
        })),
      }),
    });
    expect(suggestion.isError, JSON.stringify(suggestion)).not.toBe(true);

    const moved = { ...shape.frame, x: shape.frame.x + 914400 };
    const human = [
      { type: "setFrame", id: shape.id, expect: shape.frame, frame: moved },
      {
        type: "setChartLegend",
        id: chart.id,
        expect: chart.chart.legendPosition,
        position: "r",
      },
    ];
    const byHuman = await edit(created.id, human, "human-move");
    const converted = {
      categories: ["Q1", "Q2"],
      series: [{ name: "Revenue (CNY 10k)", values: [720, 806.4] }],
    };
    const byAgent = await edit(
      byHuman.id,
      [
        {
          type: "replaceText",
          id: title.text[0].id,
          expect: "Revenue grew",
          text: "Revenue grew 12%",
        },
        {
          type: "replaceText",
          id: chart.text[0].id,
          expect: "Regional revenue",
          text: "Regional revenue rose",
        },
        {
          type: "setChartData",
          id: chart.id,
          expect: chart.chart.data,
          data: converted,
        },
      ],
      "agent-edit",
    );
    const [current] = (await layout(byAgent.id)).slides;
    const find = (target) =>
      current.elements.find((element) => element.id === target.id);
    expect(find(shape).frame).toEqual(moved);
    expect(find(title).text.map((run) => run.text)).toEqual([
      "Revenue grew 12%",
    ]);
    expect(find(chart).chart.data).toEqual(converted);
    expect(find(chart).chart.legendPosition).toBe("r");
    expect(find(chart).text.map((run) => run.text)).toEqual([
      "Regional revenue rose",
    ]);
    expect((await layout(created.id)).slides[0]).toEqual(slide);
    const deck = await native(byAgent);
    const workbooks = [...deck.parts.keys()].filter((part) =>
      part.startsWith("ppt/embeddings/"),
    );
    expect(workbooks).toHaveLength(1);
    const cells = (
      await inspectFile("xlsx", deck.parts.get(workbooks[0]))
    ).items.filter((item) => item.kind === "cell");
    for (const value of ['"Revenue (CNY 10k)"', "720", "806.4"])
      expect(cells.some((cell) => cell.text.includes(value))).toBe(true);
    expect(cells.some((cell) => cell.text.includes("112"))).toBe(false);
    await expect(edit(byAgent.id, human, "stale-move")).rejects.toMatchObject({
      code: "invalid_native",
    });
    await expect(
      edit(byAgent.id, [human[1]], "stale-legend"),
    ).rejects.toMatchObject({
      code: "invalid_native",
    });
    expect((await layout()).slides[0]).toEqual(current);

    const duplicated = await edit(
      byAgent.id,
      [{ type: "duplicateSlide", id: slide.id }],
      "duplicate",
    );
    const [original, copy] = (await layout(duplicated.id)).slides;
    expect(original.id).toBe(slide.id);
    expect(copy.id).not.toBe(slide.id);
    expect(copy.notes.map((run) => run.text)).toEqual(["Explain the growth"]);
    const copiedChart = copy.elements.find(
      (element) => element.kind === "chart",
    );
    const independent = await edit(
      duplicated.id,
      [
        {
          type: "setChartData",
          id: copiedChart.id,
          expect: converted,
          data: {
            categories: ["H1", "H2"],
            series: [{ name: "Copy", values: [1, null] }],
          },
        },
      ],
      "copy-chart",
    );
    const separated = await layout(independent.id);
    expect(
      separated.slides[0].elements.find((element) => element.kind === "chart")
        .chart.data,
    ).toEqual(converted);

    const before = await native(independent);
    const removed = await edit(
      independent.id,
      [{ type: "deleteSlide", id: slide.id }],
      "delete-original",
    );
    const remaining = await layout(removed.id);
    expect(remaining.slides.map((entry) => entry.id)).toEqual([copy.id]);
    const after = await native(removed);
    const gone = [...before.parts.keys()].filter(
      (part) => !after.parts.has(part),
    );
    expect(gone).toContain(slide.id);
    expect(
      gone.filter((part) => part.startsWith("ppt/charts/chart")),
    ).toHaveLength(1);
    expect(
      gone.filter((part) => part.startsWith("ppt/embeddings/")),
    ).toHaveLength(1);
    expect(
      gone.filter((part) => part.startsWith("ppt/notesSlides/notesSlide")),
    ).toHaveLength(1);
    await expect(
      edit(removed.id, [{ type: "deleteSlide", id: copy.id }], "delete-last"),
    ).rejects.toMatchObject({ code: "invalid_native" });

    const outline = await backend.tool("read_slides", { id });
    expect(outline.isError, JSON.stringify(outline)).not.toBe(true);
    expect(JSON.parse(outline.content[0].text).value).toMatchObject({
      revision: removed.id,
      slides: [{ id: copy.id, elements: copy.elements.length }],
    });

    const [blank] = remaining.layouts;
    const grown = await edit(
      removed.id,
      [{ type: "insertSlide", after: copy.id, layout: blank.id }],
      "insert-slide",
    );
    const inserted = (await layout(grown.id)).slides[1];
    expect(inserted.id).not.toBe(copy.id);
    const frame = { x: 914400, y: 914400, width: 3657600, height: 914400 };
    const labelled = await edit(
      grown.id,
      [
        { type: "addText", slide: inserted.id, frame, text: "Next steps" },
        {
          type: "addShape",
          slide: inserted.id,
          frame: { ...frame, y: 2743200 },
          shape: "roundRect",
          text: "Owner",
        },
      ],
      "add-elements",
    );
    expect(
      (await layout(labelled.id)).slides[1].elements.map((element) => [
        element.frame,
        element.text.map((run) => run.text),
      ]),
    ).toEqual([
      [frame, ["Next steps"]],
      [{ ...frame, y: 2743200 }, ["Owner"]],
    ]);
  },
  scenarioTimeoutMilliseconds,
);
it(
  "comment threads keep their anchor, record who answered and arrive in an archive written before them",
  async () => {
    const first = await connect();
    const paragraph = "Revenue is 100 USD. ".repeat(25).trimEnd() + "📊";
    const created = await first.invoke(
      METHODS.create,
      {
        title: "Notes",
        format: "docx",
        contentJSON: JSON.stringify({
          title: "Notes",
          blocks: [
            { type: "paragraph", runs: [{ text: paragraph }] },
            { type: "paragraph", runs: [{ text: paragraph }] },
          ],
        }),
        provenance,
      },
      "create-notes",
    );
    await first.close();
    const database = join(first.dataDirectory, "deliverables.db");
    const before = new DatabaseSync(database);
    before.exec("DROP TABLE threads");
    before.close();

    const next = await connect(first.dataDirectory);
    const id = created.documentId;
    expect((await next.invoke(METHODS.read, { id })).revision.id).toBe(
      created.id,
    );
    const block = JSON.parse(
      (await next.invoke(METHODS.blocks, { id })).layoutJSON,
    ).blocks.find((entry) =>
      entry.runs?.some((run) => run.text === paragraph),
    );
    const opened = await next.invoke(
      METHODS.comment,
      {
        id,
        revision: created.id,
        object: block.id,
        quote: quoteOf(block.runs[0].text),
        body: "Show this in 10k CNY.",
      },
      "comment",
    );
    const edited = await next.invoke(
      METHODS.edit,
      {
        id,
        expectedRevision: created.id,
        operationsJSON: JSON.stringify({
          operations: [
            { type: "deleteBlock", id: block.id, expect: block.expect },
          ],
        }),
      },
      "delete-block",
    );
    const afterDeletion = JSON.parse(
      (await next.invoke(METHODS.blocks, { id, revision: edited.id }))
        .layoutJSON,
    );
    expect(afterDeletion.blocks[0].id).toBe(block.id);
    expect(afterDeletion.blocks[0].runs[0].text).toBe(paragraph);
    const location = commentLocation(
      opened,
      edited,
      (object) =>
        afterDeletion.blocks.find((entry) => entry.id === object)?.runs[0].text,
      createTranslator({ en }, "en"),
    );
    const navigation = new DocumentNavigation(
      new AbortController().signal,
      async (documentId) =>
        (await next.invoke(METHODS.read, { id: documentId })).document.head,
      () => {},
    );
    navigation.open(location.target);
    const selected = navigation.snapshot().selection;
    expect(selected).toEqual({ id, revision: created.id, object: block.id });
    const source = await next.invoke(METHODS.blocks, {
      id: selected.id,
      revision: selected.revision,
    });
    expect(JSON.parse(source.layoutJSON).blocks).toHaveLength(2);
    const replied = await next.tool("reply", {
      id,
      thread: opened.id,
      body: "Removed the paragraph instead.",
      revision: edited.id,
    });
    expect(replied.isError, JSON.stringify(replied)).not.toBe(true);
    await next.invoke(METHODS.resolve, { id, thread: opened.id }, "resolve");
    await expect(
      next.invoke(METHODS.resolve, { id, thread: opened.id }, "resolve-again"),
    ).rejects.toMatchObject({ code: "thread_state" });
    expect(
      (await next.invoke(METHODS.threads, {
        id,
        status: "resolved",
        limit: 8,
      })).entries,
    ).toMatchObject([
      {
        status: "resolved",
        anchor: {
          revision: created.id,
          object: block.id,
          quote: paragraph,
        },
        messages: [
          { body: "Show this in 10k CNY.", author: { origin: "human" } },
          {
            body: "Removed the paragraph instead.",
            author: { origin: "model" },
            revision: edited.id,
          },
        ],
      },
    ]);
    const reopenedThread = await next.invoke(
      METHODS.reopen,
      { id, thread: opened.id },
      "reopen",
    );
    expect(reopenedThread).toMatchObject({ id: opened.id, status: "open" });
    expect(
      (await next.invoke(METHODS.threads, {
        id,
        status: "resolved",
        limit: 8,
      })).entries,
    ).toEqual([]);
    expect(
      (await next.invoke(METHODS.threads, {
        id,
        status: "open",
        limit: 8,
      })).entries,
    ).toEqual([reopenedThread]);

    await next.invoke(
      METHODS.remove,
      { id, expectedRevision: edited.id },
      "remove",
    );
    await next.close();
    const after = new DatabaseSync(database);
    expect(after.prepare("SELECT count(*) AS n FROM threads").get().n).toBe(0);
    after.close();
  },
  scenarioTimeoutMilliseconds,
);
it(
  "a suggestion changes nothing until the person settles it, and only edits that apply to its revision are suggested",
  async ({ backend }) => {
    const created = await backend.invoke(METHODS.create, {
      title: "Budget",
      format: "xlsx",
      contentJSON: JSON.stringify({
        title: "Budget",
        sheets: [
          {
            name: "Plan",
            cells: [{ address: "B2", value: { type: "number", value: 100 } }],
          },
        ],
      }),
      provenance,
    });
    const id = created.documentId;
    const [sheet] = JSON.parse(
      (await backend.invoke(METHODS.sheets, { id })).layoutJSON,
    ).sheets;
    const cell = sheet.cells.find((entry) => entry.ref === "B2");
    const edit = (expect) =>
      JSON.stringify({
        operations: [
          {
            type: "setCell",
            id: `${sheet.id}!B2`,
            expect,
            value: { type: "number", value: 150 },
          },
        ],
      });
    const suggested = await backend.tool("suggest", {
      id,
      revision: created.id,
      note: "Raise the plan to 150.",
      operations_json: edit(cell.expect),
    });
    expect(suggested.isError, JSON.stringify(suggested)).not.toBe(true);
    const stale = await backend.tool("suggest", {
      id,
      revision: created.id,
      note: "",
      operations_json: edit("not the cell's precondition"),
    });
    expect(stale.isError).toBe(true);
    const unstaged = await backend.tool("suggest", {
      id,
      revision: created.id,
      note: "",
      operations_json: JSON.stringify({
        operations: [{ type: "recalculate" }],
      }),
    });
    expect(JSON.parse(unstaged.content[0].text).failure.code).toBe(
      "invalid_suggestion",
    );
    expect((await backend.invoke(METHODS.read, { id })).revision.id).toBe(
      created.id,
    );
    const [pending] = (
      await backend.invoke(METHODS.suggestions, {
        id,
        status: "pending",
        limit: 8,
      })
    ).entries;
    expect(pending).toMatchObject({
      revision: created.id,
      note: "Raise the plan to 150.",
      author: { origin: "model" },
    });
    await backend.close();
    const database = new DatabaseSync(
      join(backend.dataDirectory, "deliverables.db"),
    );
    try {
      expect(() =>
        database
          .prepare("UPDATE suggestions SET status=? WHERE id=?")
          .run("dismissed", pending.id),
      ).toThrow();
    } finally {
      database.close();
    }
    const reopened = await connect(backend.dataDirectory);
    expect(
      (await reopened.invoke(METHODS.suggestions, {
        id,
        status: "dismissed",
        limit: 8,
      })).entries,
    ).toEqual([]);
    const adopted = await reopened.invoke(
      METHODS.settle,
      { id, suggestion: pending.id, outcome: "adopted" },
      "adopt",
    );
    expect(adopted).toMatchObject({
      id: pending.id,
      status: "adopted",
      settledAt: expect.any(String),
    });
    await expect(
      reopened.invoke(
        METHODS.settle,
        { id, suggestion: pending.id, outcome: "dismissed" },
        "dismiss",
      ),
    ).rejects.toMatchObject({ code: "suggestion_state" });
    expect(
      (await reopened.invoke(METHODS.suggestions, {
        id,
        status: "adopted",
        limit: 8,
      })).entries,
    ).toEqual([adopted]);
    expect(
      (await reopened.invoke(METHODS.suggestions, {
        id,
        status: "pending",
        limit: 8,
      })).entries,
    ).toEqual([]);
  },
  scenarioTimeoutMilliseconds,
);
it(
  "adopting a block deletion replaces its draft edits and keeps independent intent",
  async ({ backend }) => {
    const created = await backend.invoke(METHODS.create, {
      title: "Meeting notes",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Meeting notes",
        blocks: [
          { type: "paragraph", runs: [{ text: "Remove this paragraph." }] },
          { type: "paragraph", runs: [{ text: "Keep this paragraph." }] },
        ],
      }),
      provenance,
    });
    const id = created.documentId;
    const revision = created.id;
    const layout = JSON.parse(
      (await backend.invoke(METHODS.blocks, { id, revision })).layoutJSON,
    );
    const removed = layout.blocks.find((block) =>
      block.runs?.some((run) => run.text === "Remove this paragraph."),
    );
    const kept = layout.blocks.find((block) =>
      block.runs?.some((run) => run.text === "Keep this paragraph."),
    );
    const replace = (run, text) => ({
      type: "replaceText",
      id: run.id,
      expect: run.text,
      text,
    });
    const draft = {
      base: revision,
      operations: [
        replace(removed.runs[0], "Still editing the paragraph."),
        replace(kept.runs[0], "Keep this independent draft edit."),
      ],
      undo: [],
    };
    const suggested = await backend.tool("suggest", {
      id,
      revision,
      note: "Remove the first paragraph.",
      operations_json: JSON.stringify({
        operations: [
          { type: "deleteBlock", id: removed.id, expect: removed.expect },
        ],
      }),
    });
    expect(suggested.isError, JSON.stringify(suggested)).not.toBe(true);
    const operations = JSON.parse(
      suggested.structuredContent.value.operationsJSON,
    ).operations;
    const adopted = adoptDocumentSuggestion(draft, layout, operations);
    const saved = await backend.invoke(METHODS.edit, {
      id,
      expectedRevision: adopted.base,
      operationsJSON: JSON.stringify({ operations: adopted.operations }),
    });
    expect(adopted.undo).toEqual([draft.operations]);
    const updated = await backend.invoke(METHODS.blocks, { id, revision: saved.id });
    const after = JSON.parse(updated.layoutJSON).blocks.flatMap(
      (block) => block.runs?.map((run) => run.text) ?? [],
    );
    expect(after).toContain("Keep this independent draft edit.");
    expect(after).not.toContain("Still editing the paragraph.");
    expect(after).not.toContain("Remove this paragraph.");
  },
  scenarioTimeoutMilliseconds,
);
it(
  "suggestions contain only text edits visible in the exact live editor",
  async ({ backend }) => {
    const created = await backend.invoke(METHODS.create, {
      title: "Report",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Report",
        header: "Monthly figures",
        blocks: [{ type: "paragraph", runs: [{ text: "Revenue is 100." }] }],
      }),
      provenance,
    });
    const id = created.documentId;
    const revision = created.id;
    const read = await backend.invoke(METHODS.read, { id, revision });
    const header = JSON.parse(read.inspectionJSON).items.find(
      (entry) => entry.text === "Monthly figures",
    );
    const layout = JSON.parse(
      (await backend.invoke(METHODS.blocks, { id, revision })).layoutJSON,
    );
    const body = layout.blocks
      .flatMap((block) => block.runs ?? [])
      .find((run) => run.text === "Revenue is 100.");
    expect(header).toBeDefined();
    expect(body).toBeDefined();
    const replace = (run, text) => ({
      type: "replaceText",
      id: run.id,
      expect: run.text,
      text,
    });
    const editBody = replace(body, "Revenue is 112.");
    const editHeader = replace(header, "Quarterly figures");
    const operationsJSON = (...operations) => JSON.stringify({ operations });
    const hidden = await backend.tool("suggest", {
      id,
      revision,
      note: "Revise the title and the figure.",
      operations_json: operationsJSON(editBody, editHeader),
    });
    expect(hidden.isError, JSON.stringify(hidden)).toBe(true);
    expect(hidden.structuredContent.failure.code).toBe("invalid_suggestion");
    const visible = await backend.tool("suggest", {
      id,
      revision,
      note: "Revise the figure.",
      operations_json: operationsJSON(editBody),
    });
    expect(visible.isError, JSON.stringify(visible)).not.toBe(true);
    expect(
      (await backend.invoke(METHODS.suggestions, { id, limit: 8 })).entries,
    ).toMatchObject([{ note: "Revise the figure.", status: "pending" }]);
    const changed = await backend.invoke(METHODS.edit, {
      id,
      expectedRevision: revision,
      operationsJSON: operationsJSON(editHeader),
    });
    const updated = await backend.invoke(METHODS.read, {
      id,
      revision: changed.id,
    });
    expect(JSON.parse(updated.inspectionJSON).items).toContainEqual(
      expect.objectContaining({ text: "Quarterly figures" }),
    );
  },
  scenarioTimeoutMilliseconds,
);
it(
  "a copy starts a new deliverable with its source revision's exact bytes and keeps them when the source changes",
  async ({ backend }) => {
    const template = await backend.invoke(METHODS.create, {
      title: "Template",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Template",
        blocks: [{ type: "paragraph", runs: [{ text: "Quarter title" }] }],
      }),
      provenance,
    });
    const copied = await backend.tool("copy", {
      id: template.documentId,
      revision: template.id,
      title: "Q4 report",
    });
    expect(copied.isError, JSON.stringify(copied)).not.toBe(true);
    const copy = copied.structuredContent.value;
    expect(copy).toMatchObject({
      operation: "copy",
      sha256: template.sha256,
    });
    expect(copy.documentId).not.toBe(template.documentId);
    expect(copy.parent).toBeUndefined();
    const [block] = JSON.parse(
      (await backend.invoke(METHODS.blocks, { id: template.documentId }))
        .layoutJSON,
    ).blocks;
    await backend.invoke(METHODS.edit, {
      id: template.documentId,
      expectedRevision: template.id,
      operationsJSON: JSON.stringify({
        operations: [
          {
            type: "replaceText",
            id: block.runs[0].id,
            expect: "Quarter title",
            text: "Template v2",
          },
        ],
      }),
    });
    const read = await backend.invoke(METHODS.read, { id: copy.documentId });
    expect(read.revision.sha256).toBe(template.sha256);
    expect(JSON.parse(read.processingJSON)).toEqual({
      copiedDocument: template.documentId,
      copiedRevision: template.id,
      sourceSha256: template.sha256,
    });
  },
  scenarioTimeoutMilliseconds,
);
it(
  "reads retain their selected revision while competing edits advance the head once",
  async ({ backend }) => {
    const created = await backend.invoke(METHODS.create, {
      title: "Status note",
      format: "docx",
      contentJSON: JSON.stringify({
        title: "Status note",
        blocks: [{ type: "paragraph", runs: [{ text: "On track." }] }],
      }),
      provenance,
    });
    const id = created.documentId;
    const read = (revision) =>
      backend
        .invoke(METHODS.blocks, { id, revision })
        .then((result) => JSON.parse(result.layoutJSON).blocks);
    const edits = ["Next: launch.", "Next: review."].map((text) => ({
      text,
      command: randomUUID(),
      input: {
        id,
        expectedRevision: created.id,
        operationsJSON: JSON.stringify({
          operations: [{ type: "appendParagraph", text }],
        }),
      },
    }));
    const [first, second, outcomes] = await Promise.all([
      read(created.id),
      read(created.id),
      Promise.allSettled(
        edits.map(({ command, input }) =>
          backend.invoke(METHODS.edit, input, command),
        ),
      ),
    ]);
    expect(first).toEqual(second);
    expect(first).toHaveLength(1);
    expect(outcomes.map((outcome) => outcome.status).sort()).toEqual([
      "fulfilled",
      "rejected",
    ]);
    const winner = outcomes.findIndex(({ status }) => status === "fulfilled");
    const loser = outcomes.findIndex(({ status }) => status === "rejected");
    const edited = outcomes[winner].value;
    expect(outcomes[loser].reason).toMatchObject({ code: "revision_conflict" });
    expect(
      await backend.invoke(mcpProtocol.constants.receiptMethod, {
        id: edits[loser].command,
        method: METHODS.edit,
        inputDigest: digestJSON(edits[loser].input),
      }),
    ).toMatchObject({
      found: true,
      reply: { failure: { code: "revision_conflict" } },
    });
    const history = await backend.invoke(METHODS.history, { id, limit: 8 });
    expect(history.entries.map(({ id }) => id)).toEqual([edited.id, created.id]);
    const current = await backend.invoke(METHODS.blocks, { id });
    const after = JSON.parse(current.layoutJSON).blocks;
    expect(
      after.map((block) => block.runs.map((run) => run.text).join("")),
    ).toEqual(["On track.", edits[winner].text]);
  },
  scenarioTimeoutMilliseconds,
);
