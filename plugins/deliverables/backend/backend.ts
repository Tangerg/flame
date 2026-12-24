import { receiptDatabase } from "@flame/backend-sdk/sqlite";
import { ASSET_MIME } from "../contracts/media";
import { mkdirSync, lstatSync, readFileSync, realpathSync } from "node:fs";
import { isAbsolute, join } from "node:path";
import {
  Backend,
  Capability,
  canonicalJSON,
  parseJSON,
  refusedTool,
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
  type ModelTool,
} from "./model";
import { snakeKeys } from "./model-view";
import { Application, decodeInput, type Operation } from "./application";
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
  const backend = new Backend({
    name: "deliverables",
    toolSummary:
      "Create documents, spreadsheets and presentations, or import, edit and export office files and PDFs.",
  });
  const tools: Partial<Record<Operation, ModelTool>> = modelTools;
  const contract = new Capability(descriptor);
  // Parse the published descriptor as text to preserve its int64 bounds.
  const artifact = new Capability(
    parseJSON(
      readFileSync(
        join(
          root,
          "io.github.tangerg.flame/research-artifact/research-artifact.generated.json",
        ),
        "utf8",
      ),
    ),
  );
  backend.contribute("deliverables", contract);
  backend.contribute("research-artifact", artifact);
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
    archive = new Archive(receiptDatabase(environment));
    context.defer(() => archive.close());
    const engine = new Engine(environment, data);
    const formats = new Formats(formatEntry);
    application = new Application(archive, engine, formats);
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
    const model = modelInput(tool.input);
    const tooling = {
      name: tool.name,
      title: tool.title,
      description: tool.description,
      inputSchema: model.schema,
    };
    const decode = (context: CallContext, value: unknown) => ({
      ...model.decode(value),
      ...(projectScoped.has(operation) ? runProject(context) : {}),
    });
    if (method.descriptor.kind === "query")
      backend.queryTool(tooling, async (context, value) => {
        const { retained, model } = await queryProjection(
          application,
          operation,
          decode(context, value),
          context.signal,
        );
        return toolResult(retained, model);
      });
    else
      backend.commandTool(tooling, async (context, value) => {
        const result = await application.command(
          context,
          operation,
          decode(context, value),
        );
        return toolResult(result, commandProjection(operation, result));
      });
  }
  const page = modelInput(viewPage.input);
  backend.queryTool(
    {
      name: viewPage.name,
      title: viewPage.title,
      description: viewPage.description,
      inputSchema: page.schema,
    },
    (context, value) => {
      context.signal.throwIfAborted();
      const input = page.decode(value);
      const result = application.page(input.assetId);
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
  backend.receipts((request) => archive.receipt(request, "command")?.reply);
  backend.toolReceipts((request) => {
    const receipt = archive.receipt(request, "tool");
    if (!receipt?.reply) return receipt && {};
    const { reply } = receipt;
    return {
      result:
        "failure" in reply
          ? refusedTool(reply.failure)
          : toolResult(
              reply.value,
              commandProjection(request.method, reply.value),
            ),
    };
  });
  const artifactInput = z.strictObject({
    project: z.string().min(1).max(256),
    id: schemas.header.shape.id,
    revision: schemas.selected.shape.revision,
  });
  backend.implement(
    artifact.portable.method("flame.research-artifact/read.v1"),
    (value) => decodeInput(artifactInput, value),
    (_context, value) => application.researchEvidence(value),
  );
  const pdfInput = artifactInput.extend({
    render: schemas.assessmentInput.shape.assessmentId,
  });
  backend.implement(
    artifact.portable.method("flame.research-artifact/extract-pdf.v1"),
    (value) => decodeInput(pdfInput, value),
    (_context, value) => application.researchExtraction(value),
  );
  return backend;
}
