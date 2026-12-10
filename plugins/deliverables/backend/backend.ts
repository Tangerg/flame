import { ASSET_MIME } from "../contracts/media";
import { mkdirSync, lstatSync, readFileSync, realpathSync } from "node:fs";
import { isAbsolute, join } from "node:path";
import {
  Backend,
  Capability,
  Refusal,
  canonicalJSON,
  parseJSON,
  type CallContext,
} from "@flame/backend-sdk";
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
import { salesDependency } from "../contracts/sales";
import { Engine } from "./engine";
import { Formats } from "./format-process";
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
  const root = environment.PLUGIN_ROOT;
  const data = environment.PLUGIN_DATA;
  if (!root || !isAbsolute(root) || !data || !isAbsolute(data))
    throw new Error(
      "deliverables: absolute plugin resource and data directories are required",
    );
  // Published descriptors are read as text so their int64 bounds parse exactly.
  const published = (path: string) =>
    new Capability(
      parseJSON(
        readFileSync(join(root, "io.github.tangerg.flame", path), "utf8"),
      ),
    );
  const backend = new Backend({
    name: "deliverables",
    toolSummary:
      "Create, edit, review and export documents, spreadsheets, slide decks and PDFs.",
  });
  const tools: Partial<Record<Operation, ModelTool>> = modelTools;
  const contract = new Capability(descriptor);
  const artifact = published(
    "research-artifact/research-artifact.generated.json",
  );
  backend.contribute("deliverables", contract);
  backend.contribute("research-artifact", artifact);
  const sales = backend.requires(
    "deliverables",
    salesDependency,
    published("sales-analysis/analysis.generated.json"),
  );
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
      salesReader(context.requirements[sales]!),
    );
    context.defer(async () => {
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
    });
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
        ...(method.descriptor.kind === "query"
          ? { effect: "safe" as const }
          : {}),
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
      effect: "safe",
    },
    (context, value) => {
      context.signal.throwIfAborted();
      const input = wireInput(
        viewPage.input,
        modelInput(viewPage.input).parse(value),
      );
      const result = application.page(viewPage.input.parse(input).assetId);
      return {
        output: {
          content: [
            { kind: "text", text: canonicalJSON(snakeKeys(result.metadata)) },
            {
              kind: "media",
              media: {
                mime: ASSET_MIME.png,
                source: { kind: "bytes", bytes: result.base64 },
              },
            },
          ],
          details: result.metadata,
        },
      };
    },
  );
  backend.receipts((request) => archive.receipt(request, "command"));
  backend.toolReceipts((request) => {
    const receipt = archive.receipt(request, "tool");
    if (!receipt.found) return {};
    const reply = receipt.reply!;
    return {
      result: toolResult(
        reply,
        "value" in reply
          ? commandProjection(request.method, reply.value)
          : undefined,
      ),
    };
  });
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
  return backend;
}
