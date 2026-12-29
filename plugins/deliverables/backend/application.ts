import {
  canonicalJSON,
  InvocationOrigin,
  Refusal,
  type CallContext,
} from "@flame/backend-sdk";
import { projectNumbers } from "@frame/sdk/json";
import { z } from "zod";
import {
  schemas,
  type METHODS,
  type DocumentRead,
  type PendingSuggestion,
  type Revision,
  type ThreadMessage,
} from "../contracts/capability";
import type { AdoptedEdit, Inspection } from "../contracts/content";
import { engineCatalogSchema } from "../contracts/evidence";
import { FIELD_LIMITS, LIMITS } from "../contracts/limits";
import { ASSET_MIME } from "../contracts/media";
import type { Archive } from "./archive";
import { assessmentEntry, assessmentValue } from "./assessment";
import { commandOf, type Command } from "./command";
import { digest } from "./document";
import type { Engine } from "./engine";
import { catalog, hasPNGSignature } from "./formats";
import { MAIN_PARTS } from "./formats/archive";
import { parseTextRunId } from "./formats/inspection";
import type { Formats } from "./format-process";
import { reportText } from "./report";
import { RevisionPreparation } from "./revision-preparation";
import { refusal } from "./refusal";
import { operationsOf, Suggestion } from "./suggestion";
import { Thread } from "./thread";

type Input = Record<string, unknown>;
export type Operation = keyof typeof METHODS;

function revisionExcerpt(
  inspection: Inspection,
  title: string,
): string | undefined {
  const content = (text: string) => text.replace(/\s+/gu, " ").trim();
  const heading = content(title);
  if (inspection.format === "pdf") return undefined;
  if (inspection.format === "xlsx") {
    return (
      inspection.items
        .filter((item) => item.kind === "sheet")
        .map((item) => content(item.text))
        .filter((name) => name && name !== heading)
        .join(" · ") || undefined
    );
  }
  const bodyParts =
    inspection.format === "docx"
      ? new Set<string>([MAIN_PARTS.docx])
      : new Set(
          inspection.items
            .filter((item) => item.kind === "slide")
            .map((item) => item.id),
        );
  for (const item of inspection.items) {
    if (item.kind !== "text") continue;
    const part = parseTextRunId(item.id)?.part;
    if (!part || !bodyParts.has(part)) continue;
    const text = content(item.text);
    if (text && text !== heading) return text;
  }
  return undefined;
}

export function decodeInput<T>(schema: z.ZodType<T>, value: unknown): T {
  // Envelope numbers are bounded integer counts and offsets. Content numbers
  // stay inside the format owner's original JSON string until format admission.
  return schema.parse(projectNumbers(value));
}

function base64(value: string): Uint8Array {
  const result = Buffer.from(value, "base64");
  if (!result.byteLength || result.toString("base64") !== value) {
    throw refusal(
      "invalid_chunk",
      "upload chunk requires nonempty canonical base64",
    );
  }
  return result;
}

function message(
  command: Command,
  body: string,
  revision?: string,
): ThreadMessage {
  return {
    id: digest(`message:${command.id}`),
    author: command.author,
    body,
    createdAt: command.at,
    ...(revision ? { revision } : {}),
  };
}

// A reference can outlive the deliverable that it names.
function ifRetained<T>(read: () => T): T | { available: false } {
  try {
    return read();
  } catch (cause) {
    if (
      cause instanceof Refusal &&
      ["document_not_found", "revision_not_found"].includes(cause.code)
    ) {
      return { available: false };
    }
    throw cause;
  }
}

export class Application {
  readonly #archive: Archive;
  readonly #engine: Engine;
  readonly #formats: Formats;
  readonly #preparation: RevisionPreparation;

  constructor(archive: Archive, engine: Engine, formats: Formats) {
    this.#archive = archive;
    this.#engine = engine;
    this.#formats = formats;
    this.#preparation = new RevisionPreparation(archive, engine, formats);
  }

  catalog() {
    return schemas.catalog.parse({
      formatsJSON: canonicalJSON(catalog()),
      enginesJSON: canonicalJSON(
        engineCatalogSchema.parse(this.#engine.catalog()),
      ),
      limitsJSON: canonicalJSON(LIMITS),
    });
  }

  // Omitting the revision selects the current one.
  #select({ id, revision }: z.infer<typeof schemas.readInput>) {
    const document = this.#archive.document(id).snapshot();
    return {
      document,
      revision: this.#archive.revision(id, revision ?? document.head),
    };
  }

  read(input: z.infer<typeof schemas.readInput>): DocumentRead {
    const { document, revision } = this.#select(input);
    const { inspection, processing } = this.#archive.evidence(revision);
    return {
      document,
      revision,
      inspectionJSON: reportText(inspection),
      ...(processing ? { processingJSON: reportText(processing) } : {}),
      assessments: this.#archive.assessments(revision).map(assessmentEntry),
    };
  }

  describe(
    input: z.infer<typeof schemas.selected>,
  ): z.infer<typeof schemas.description> {
    const { document, revision } = this.#select(input);
    const { title, format } = document;
    const { inspection } = this.#archive.evidence(revision);
    const text = revisionExcerpt(inspection, title);
    const preview =
      text && text.length > FIELD_LIMITS.resultPreview
        ? `${text
            .slice(0, FIELD_LIMITS.resultPreview - 1)
            .toWellFormed()
            .trimEnd()}…`
        : text;
    return { title, format, ...(preview ? { preview } : {}) };
  }

  researchEvidence(input: { project: string; id: string; revision: string }) {
    return ifRetained(() => {
      const { document, revision } = this.#select(input);
      if (document.project !== input.project) return { available: false };
      return {
        available: true,
        title: document.title,
        format: document.format,
        acceptedSha256: revision.sha256,
        head: document.head,
      };
    });
  }

  researchExtraction(input: {
    project: string;
    id: string;
    revision: string;
    render: string;
  }) {
    return ifRetained(() => {
      const { document, revision } = this.#select(input);
      const render = this.#archive
        .assessments(revision)
        .find(({ id }) => id === input.render);
      if (
        document.project !== input.project ||
        document.format !== "pdf" ||
        render?.kind !== "render"
      ) {
        return { available: false };
      }
      const { extractedText, pages, checks } = render.report;
      const gaps = pages
        .filter(({ number }) =>
          checks.some(
            (check) =>
              check.location === `page:${number}` &&
              ["ocr_empty", "ocr_failed", "ocr_unavailable"].includes(
                check.code,
              ),
          ),
        )
        .map(({ number }) => number);
      return {
        available: true,
        title: document.title,
        text: extractedText,
        pages: pages.length,
        gaps,
        truncated: checks.some((check) => check.code === "text_truncated"),
      };
    });
  }

  async query(
    operation: Operation,
    input: Input,
    signal: AbortSignal,
  ): Promise<unknown> {
    switch (operation) {
      case "catalog":
        return this.catalog();
      case "list": {
        const { project, ...page } = schemas.listInput.parse(input);
        return this.#archive.documents(project, page);
      }
      case "read":
        return this.read(schemas.readInput.parse(input));
      case "describe":
        return this.describe(schemas.selected.parse(input));
      case "assessment": {
        const value = schemas.assessmentInput.parse(input);
        const result = this.#archive
          .assessments(this.#archive.revision(value.id, value.revision))
          .find((entry) => entry.id === value.assessmentId);
        if (!result) {
          throw refusal(
            "assessment_not_found",
            "assessment was not found for the exact native revision",
          );
        }
        return assessmentValue(result);
      }
      case "history": {
        const { id, ...page } = schemas.historyInput.parse(input);
        this.#archive.document(id);
        return this.#archive.revisions(id, page);
      }
      case "suggestions": {
        const { id, status, ...page } = schemas.suggestionsInput.parse(input);
        this.#archive.document(id);
        return this.#archive.suggestions.page(id, status, page);
      }
      case "threads": {
        const { id, status, ...page } = schemas.threadsInput.parse(input);
        this.#archive.document(id);
        return this.#archive.threads.page(id, status, page);
      }
      case "slides":
        return this.#projection(input, "pptx", "slide", (bytes) =>
          this.#formats.slides(bytes, signal),
        );
      case "sheets":
        return this.#projection(input, "xlsx", "sheet", (bytes) =>
          this.#formats.sheets(bytes, signal),
        );
      case "blocks":
        return this.#projection(input, "docx", "block", (bytes) =>
          this.#formats.blocks(bytes, signal),
        );
      case "uploads":
        return this.#archive.uploads.list();
      case "download": {
        const { assetId, offset } = schemas.download.parse(input);
        const asset = this.#archive.asset(assetId);
        const bytes = this.#archive.chunk(asset, offset);
        const next = offset + bytes.byteLength;
        return {
          asset,
          offset,
          base64: Buffer.from(bytes).toString("base64"),
          next,
          done: next === asset.size,
        };
      }
      default:
        throw new Error("deliverables: operation is not a query");
    }
  }

  page(assetId: string) {
    const asset = this.#archive.asset(assetId);
    const bytes =
      asset.mime === ASSET_MIME.png && asset.size <= LIMITS.previewFileBytes
        ? this.#archive.bytes(asset)
        : undefined;
    if (!bytes || !hasPNGSignature(bytes)) {
      throw refusal(
        "invalid_page",
        "preview requires a retained PNG page of at most 4 MiB",
      );
    }
    return { asset, base64: Buffer.from(bytes).toString("base64") };
  }

  command(
    context: CallContext,
    operation: Operation,
    input: Input,
  ): Promise<unknown> {
    return this.#archive.commands.invokeAfter(
      context,
      () => this.#prepare(commandOf(context), operation, input),
      (publish) => this.#archive.change(publish),
    );
  }

  // Does the slow work of a command and returns the change that publishes it.
  async #prepare(
    command: Command,
    operation: Operation,
    input: Input,
  ): Promise<() => unknown> {
    switch (operation) {
      case "create":
        return this.#preparation.prepareCreate(
          command,
          schemas.create.parse(input),
        );
      case "upload": {
        const { size, sha256 } = schemas.upload.parse(input);
        return () =>
          this.#archive.uploads.begin(
            digest(`upload:${command.id}`),
            size,
            sha256,
          );
      }
      case "append": {
        const value = schemas.append.parse(input);
        const bytes = base64(value.base64);
        return () =>
          this.#archive.uploads.append(value.uploadId, value.offset, bytes);
      }
      case "discard": {
        const { uploadId } = schemas.uploadId.parse(input);
        return () => this.#archive.uploads.discard(uploadId);
      }
      case "copy":
        return this.#preparation.prepareCopy(
          command,
          schemas.copy.parse(input),
        );
      case "import":
        return this.#preparation.prepareImport(
          command,
          schemas.import.parse(input),
        );
      case "updateCells":
        return this.#preparation.prepareCellUpdate(
          command,
          schemas.updateCells.parse(input),
        );
      case "edit": {
        const value = schemas.edit.parse(input);
        const { adopted, operationsJSON, provenance } = value;
        if (adopted && command.author.origin !== InvocationOrigin.Human) {
          throw refusal(
            "invalid_suggestion",
            "only a person can save adopted edits",
          );
        }
        const publish = await this.#preparation.prepareRevision(
          command,
          value,
          async ({ revision, bytes }) => ({
            bytes: await this.#formats.edit(
              revision.format,
              bytes,
              operationsJSON,
              command.signal,
            ),
            provenance,
          }),
        );
        return () => {
          const revision = publish();
          if (adopted) this.#publishAdopted(revision, operationsJSON, adopted);
          return revision;
        };
      }
      case "recalculate":
        return this.#preparation.prepareRecalculation(
          command,
          schemas.expected.parse(input),
        );
      case "restore":
        return this.#preparation.prepareRestore(
          command,
          schemas.restore.parse(input),
        );
      case "render":
        return this.#preparation.prepareRender(
          command,
          schemas.selected.parse(input),
        );
      case "review":
        return this.#preparation.prepareReview(
          command,
          schemas.review.parse(input),
        );
      case "export":
        return this.#preparation.prepareExport(
          command,
          schemas.export.parse(input),
        );
      case "remove": {
        const value = schemas.expected.parse(input);
        return () => this.#archive.remove(value.id, value.expectedRevision);
      }
      case "suggest":
        return this.#prepareSuggestion(command, schemas.suggest.parse(input));
      case "settle": {
        const value = schemas.settle.parse(input);
        return () =>
          this.#archive.suggestions.save(
            this.#suggestion(value.id, value.suggestion).settle(
              value.outcome,
              value.chosen,
              command.at,
            ),
          );
      }
      case "comment": {
        const { id, body, ...anchor } = schemas.comment.parse(input);
        return () => {
          this.#archive.revision(id, anchor.revision);
          return this.#archive.threads.add(
            Thread.open(
              digest(`thread:${command.id}`),
              id,
              anchor,
              message(command, body),
            ).snapshot(),
          );
        };
      }
      case "reply": {
        const value = schemas.reply.parse(input);
        return () => {
          if (value.revision) this.#archive.revision(value.id, value.revision);
          return this.#changeThread(value, (thread) =>
            thread.reply(message(command, value.body, value.revision)),
          );
        };
      }
      case "resolve":
      case "reopen": {
        const value = schemas.changeStatus.parse(input);
        return () =>
          this.#changeThread(value, (thread) =>
            thread[operation](value.expectedVersion, command.at),
          );
      }
      default:
        throw new Error("deliverables: operation is not a command");
    }
  }

  async #prepareSuggestion(
    command: Command,
    { id, revision, note, operationsJSON }: z.infer<typeof schemas.suggest>,
  ): Promise<() => PendingSuggestion> {
    const source = this.#archive.revision(id, revision);
    if (source.format === "pdf") {
      throw refusal(
        "invalid_format",
        "suggestions require a PPTX, XLSX or DOCX revision",
      );
    }
    await this.#formats.validateSuggestion(
      source.format,
      this.#archive.bytes(source.native),
      operationsJSON,
      command.signal,
    );
    return () => {
      this.#archive.revision(id, revision);
      return this.#archive.suggestions.add({
        id: digest(`suggestion:${command.id}`),
        documentId: id,
        revision,
        note,
        operationsJSON,
        author: command.author,
        createdAt: command.at,
        status: "pending",
      });
    };
  }

  #suggestion(documentId: string, id: string): Suggestion {
    return new Suggestion(this.#archive.suggestions.get(documentId, id));
  }

  // Tells the suggestions which revision holds the edits that a person took
  // over from them.
  #publishAdopted(
    revision: Revision,
    operationsJSON: string,
    adopted: readonly AdoptedEdit[],
  ): void {
    const positions = new Set(adopted.map(({ position }) => position));
    if (positions.size !== adopted.length) {
      throw refusal(
        "invalid_suggestion",
        "a saved edit belongs to one suggestion only",
      );
    }
    const edits = operationsOf(operationsJSON);
    for (const [id, links] of Map.groupBy(
      adopted,
      ({ suggestion }) => suggestion,
    )) {
      this.#archive.suggestions.save(
        this.#suggestion(revision.documentId, id).publish(
          revision,
          edits,
          links,
        ),
      );
    }
  }

  // The transaction that saves a thread also reads it, so concurrent replies
  // append instead of replacing each other.
  #changeThread(
    { id, thread }: { id: string; thread: string },
    change: (thread: Thread) => Thread,
  ) {
    const { threads } = this.#archive;
    return threads.save(change(new Thread(threads.get(id, thread))).snapshot());
  }

  // Projections derive from one native revision on each read and are never stored.
  async #projection(
    input: unknown,
    format: "docx" | "pptx" | "xlsx",
    noun: string,
    project: (bytes: Uint8Array) => Promise<unknown>,
  ) {
    const { document, revision } = this.#select(schemas.readInput.parse(input));
    if (revision.format !== format) {
      throw refusal(
        "invalid_format",
        `${noun} projection requires a native ${format.toUpperCase()} revision`,
      );
    }
    const layout = await project(this.#archive.bytes(revision.native));
    return {
      document,
      revision: revision.id,
      sourceSha256: revision.sha256,
      layoutJSON: reportText(layout),
    };
  }
}
