import { ASSET_MIME } from "../contracts/media";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import {
  Backend,
  type BackendHandlers,
  Capability,
  canonicalJSON,
  dataDirectory,
  packageDirectory,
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
  type ModelTool,
} from "./model";
import { snakeKeys } from "./model-view";
import { Application, decodeInput, type Operation } from "./application";
import { Engine } from "./engine";
import { Formats, isFormatProcess, serveFormatProcess } from "./format-process";
import { z } from "zod";

if (isFormatProcess()) await serveFormatProcess();

const projectScoped: ReadonlySet<string> = new Set([
  "list",
  "create",
  "import",
  "copy",
]);

function runProject(context: CallContext): { project?: string } {
  if (!context.execution) {
    throw new Error("deliverables: a Tool call requires its execution");
  }
  const { project } = context.execution;
  return project ? { project } : {};
}

const backend = new Backend({
  toolSummary:
    "Create documents, spreadsheets and presentations, or import, edit and export office files and PDFs.",
});
const contract = new Capability(descriptor);
// Parse the published descriptor as text to preserve its int64 bounds.
const artifact = new Capability(
  parseJSON(
    readFileSync(
      join(
        packageDirectory(),
        "io.github.tangerg.flame/research-artifact/research-artifact.generated.json",
      ),
      "utf8",
    ),
  ),
);
backend.contribute("deliverables", contract);
backend.contribute("research-artifact", artifact);
backend.onSetup(({ lifetime }, handlers) => {
  const data = dataDirectory();
  const archive = new Archive(join(data, "deliverables.db"));
  lifetime.cleanup(() => archive.close(), "document archive");
  const engine = new Engine(process.env, data);
  const formats = new Formats(fileURLToPath(import.meta.url));
  // Both workers must attempt shutdown after calls drain, even when
  // one cannot confirm release. The archive must outlive both.
  lifetime.cleanup(async () => {
    const results = await Promise.allSettled([engine.close(), formats.close()]);
    const failures = results.flatMap((result) =>
      result.status === "rejected" ? [result.reason] : [],
    );
    if (failures.length) {
      throw new AggregateError(
        failures,
        "deliverables: process shutdown is unconfirmed",
      );
    }
  }, "document workers");
  const application = new Application(archive, engine, formats);
  registerOperations(handlers, contract, application);
  registerArtifacts(handlers, artifact, application);
  return archive.commands;
});
export default backend;

function registerOperations(
  handlers: BackendHandlers,
  contract: Capability,
  application: Application,
) {
  const tools: Partial<Record<Operation, ModelTool>> = modelTools;
  for (const definition of definitions) {
    const { operation, input, audience } = definition;
    const method = contract.portable.method(METHODS[operation]);
    handlers.implement(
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
    if (!tool) {
      throw new Error(`deliverables: model method ${operation} has no Tool`);
    }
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
    if (method.descriptor.kind === "query") {
      handlers.queryTool(tooling, async (context, value) => {
        const { retained, model } = await queryProjection(
          application,
          operation,
          decode(context, value),
          context.signal,
        );
        return toolResult(retained, model);
      });
    } else {
      handlers.commandTool(tooling, {
        execute: (context, value) =>
          application.command(context, operation, decode(context, value)),
        result: (value) =>
          toolResult(value, commandProjection(operation, value)),
      });
    }
  }
  const page = modelInput(viewPage.input);
  handlers.queryTool(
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
            { kind: "text", text: canonicalJSON(snakeKeys(result.asset)) },
            {
              kind: "media",
              media: {
                mime: ASSET_MIME.png,
                source: { kind: "bytes", bytes: result.base64 },
              },
            },
          ],
          details: result.asset,
        },
      };
    },
  );
}

function registerArtifacts(
  handlers: BackendHandlers,
  artifact: Capability,
  application: Application,
) {
  const project = z.string().min(1).max(256);
  const selection = z.strictObject({
    project,
    revisions: z.array(schemas.selected).min(1).max(256),
  });
  handlers.implement(
    artifact.portable.method("flame.research-artifact/read.v2"),
    (value) => decodeInput(selection, value),
    (_context, value) =>
      value.revisions.map((ref) =>
        application.researchEvidence(value.project, ref),
      ),
  );
  const pdfInput = schemas.selected.extend({
    project,
    render: schemas.assessmentInput.shape.assessmentId,
  });
  handlers.implement(
    artifact.portable.method("flame.research-artifact/extract-pdf.v1"),
    (value) => decodeInput(pdfInput, value),
    (_context, value) => application.researchExtraction(value),
  );
}
