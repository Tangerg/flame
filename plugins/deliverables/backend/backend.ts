import { ASSET_MIME } from "../contracts/media";
import { mkdirSync, lstatSync, realpathSync } from "node:fs";
import { isAbsolute, join } from "node:path";
import {
  Backend,
  Capability,
  Refusal,
  canonicalJSON,
  type CallContext,
  type CapabilityDescriptor,
} from "@flame/backend-sdk/mcp";
import { toolReceipts } from "@flame/backend-sdk";
import descriptor, {
  METHODS,
  schemas,
  definitions,
} from "../contracts/capability";
import { Archive } from "./archive";

import {
  commandProjection,
  modelInput,
  modelTools,
  queryProjection,
  toolResult,
  viewPage,
  wireInput,
  type ModelTool,
} from "./model";
import { snakeKeys } from "./model-view";
import { Application, decodeInput, type Operation } from "./application";
import { salesReader } from "./sales";
import { Engine } from "./engine";
import { Formats } from "./format-process";
import manifest from "../package/plugin.json";
import artifactDescriptor from "../package/io.github.tangerg.flame/research-artifact/research-artifact.generated.json";
import { z } from "zod";

const projectScoped: ReadonlySet<string> = new Set([
  "list",
  "create",
  "import",
  "copy",
]);

function runProject(context: CallContext): { project?: string } {
  if (!context.toolContext)
    throw new Error("deliverables: captured Tool context is required");
  const { project } = context.toolContext;
  return project ? { project } : {};
}

export function createBackend(
  environment: NodeJS.ProcessEnv,
  formatEntry: string,
): Backend {
  const data = environment.PLUGIN_DATA;
  if (!data || !isAbsolute(data))
    throw new Error(
      "deliverables: absolute private plugin data directory is required",
    );
  const backend = new Backend({
    name: manifest.name,
    version: manifest.version,
    instructions:
      "Create, edit, review and export documents, spreadsheets, slide decks and PDFs.",
  });
  const tools: Partial<Record<Operation, ModelTool>> = modelTools;
  const contract = new Capability(descriptor);
  let archive: Archive;
  let application: Application;
  backend.onSetup((context) => {
    mkdirSync(data, { recursive: true, mode: 0o700 });
    const info = lstatSync(data);
    if (
      !info.isDirectory() ||
      realpathSync(data) !== data ||
      (info.mode & 0o022) !== 0
    )
      throw new Error(
        "deliverables: plugin data must be a canonical private directory",
      );
    archive = new Archive(join(data, "deliverables.db"));
    context.defer(() => archive.close());
    const engine = new Engine(environment, data);
    const formats = new Formats(formatEntry);
    application = new Application(
      archive,
      engine,
      formats,
      salesReader(context),
    );
    return {
      close: async () => {
        const results = await Promise.allSettled([
          engine.close(),
          formats.close(),
        ]);
        const failures = results.flatMap((result) =>
          result.status === "rejected" ? [result.reason] : [],
        );
        if (failures.length)
          throw new AggregateError(
            failures,
            "deliverables: process shutdown is unconfirmed",
          );
      },
    };
  });
  for (const definition of definitions) {
    const { operation, input, audience } = definition;
    const method = contract.portable.method(METHODS[operation]);
    backend.implement(
      method,
      (value) => decodeInput(input, value) as Record<string, unknown>,
      (context, value) => {
        context.signal.throwIfAborted();
        return method.descriptor.kind === "query"
          ? application.query(operation, value, context.signal)
          : application.command(context, operation, value);
      },
    );
    if (audience === "host") continue;
    const tool = tools[operation];
    if (!tool)
      throw new Error(`deliverables: model method ${operation} has no Tool`);
    const modelSchema = modelInput(tool.input);
    backend.tool(
      {
        name: tool.name,
        title: tool.title,
        description: tool.description,
        inputSchema: z.toJSONSchema(modelSchema) as { type: "object" },
        annotations: {
          readOnlyHint: method.descriptor.kind === "query",
          destructiveHint: ["remove", "discard"].includes(operation),
          idempotentHint: method.descriptor.kind === "query",
          openWorldHint: false,
        },
      },
      async (context, value) => {
        const decoded = {
          ...wireInput(
            tool.input,
            decodeInput(modelSchema, value) as Record<string, unknown>,
          ),
          ...(projectScoped.has(operation) ? runProject(context) : {}),
        };
        try {
          context.signal.throwIfAborted();
          if (method.descriptor.kind === "query") {
            const result = await queryProjection(
              application,
              operation,
              decoded,
              context.signal,
            );
            return toolResult({ value: result.retained }, result.model);
          }
          const result = await application.command(
            context,
            operation,
            decoded,
            "tool",
          );
          return toolResult(
            { value: result },
            commandProjection(operation, result),
          );
        } catch (cause) {
          if (cause instanceof Refusal)
            return toolResult({
              failure: { code: cause.code, message: cause.message },
            });
          throw cause;
        }
      },
    );
  }
  backend.tool(
    {
      name: viewPage.name,
      title: viewPage.title,
      description: viewPage.description,
      inputSchema: z.toJSONSchema(modelInput(viewPage.input)) as {
        type: "object";
      },
      annotations: {
        readOnlyHint: true,
        destructiveHint: false,
        openWorldHint: false,
      },
    },
    (context, value) => {
      context.signal.throwIfAborted();
      const input = wireInput(
        viewPage.input,
        modelInput(viewPage.input).parse(value),
      );
      const result = application.page(viewPage.input.parse(input).assetId);
      return {
        content: [
          { type: "text", text: canonicalJSON(snakeKeys(result.metadata)) },
          { type: "image", data: result.base64, mimeType: ASSET_MIME.png },
        ],
        structuredContent: result.metadata,
      };
    },
  );
  backend.receipts((_context, request) => archive.receipt(request, "command"));
  toolReceipts(backend, (_context, request) => {
    const receipt = archive.receipt(request, "tool");
    if (!receipt.found) return {};
    const reply = receipt.reply!;
    const result = toolResult(
      reply,
      "value" in reply
        ? commandProjection(request.method, reply.value)
        : undefined,
    );
    return {
      result: {
        output: {
          content: result.content.map((part) => ({
            kind: "text",
            text: part.text,
          })),
          ...(result.structuredContent === undefined
            ? {}
            : { details: result.structuredContent }),
        },
        ...(result.isError ? { isError: true } : {}),
      },
    };
  });
  const artifact = new Capability(artifactDescriptor as CapabilityDescriptor);
  const artifactInput = z.strictObject({
    project: z.string().min(1).max(256),
    id: schemas.header.shape.id,
    revision: schemas.selected.shape.revision,
    object: z.string().max(2048).optional(),
  });
  backend.implement(
    artifact.portable.method("flame.research-artifact/read.v1"),
    (value) => artifactInput.parse(decodeInput(artifactInput, value)),
    (context, value) => application.researchEvidence(value, context.signal),
  );
  const pdfInput = artifactInput.omit({ object: true }).extend({
    render: schemas.assessmentInput.shape.assessmentId,
  });
  backend.implement(
    artifact.portable.method("flame.research-artifact/extract-pdf.v1"),
    (value) => pdfInput.parse(decodeInput(pdfInput, value)),
    (_context, value) => application.researchExtraction(value),
  );
  backend.bindCapability("research-artifact", artifact);
  backend.bindCapability("deliverables", contract);
  return backend;
}
