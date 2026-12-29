import { canonicalJSON } from "@flame/backend-sdk";
import type { z } from "zod";
import {
  schemas,
  type Asset,
  type Provenance,
  type Revision,
} from "../contracts/capability";
import type { Format } from "../contracts/content";
import { renderReportSchema, type Processing } from "../contracts/evidence";
import { transferable } from "../contracts/layouts";
import { LIMITS } from "../contracts/limits";
import { ASSET_MIME } from "../contracts/media";
import type { Archive, AssetFile, Evidence } from "./archive";
import { assessmentValue, type RecordedAssessment } from "./assessment";
import type { Command } from "./command";
import { digest, filename, revision, type Origin } from "./document";
import type { Engine } from "./engine";
import { encodeArchive } from "./formats";
import type { Formats } from "./format-process";
import { reportText } from "./report";
import { refusal } from "./refusal";

function file(
  command: Command,
  name: string,
  mime: string,
  bytes: Uint8Array,
): AssetFile {
  const sha256 = digest(bytes);
  return {
    asset: schemas.asset.parse({
      id: digest(canonicalJSON({ command: command.id, name, sha256 })),
      filename: name,
      mime,
      size: bytes.byteLength,
      sha256,
    }),
    bytes,
  };
}

function requireRender(assessments: RecordedAssessment[], id: string) {
  const render = assessments.find((assessment) => assessment.id === id);
  if (render?.kind !== "render") {
    throw refusal(
      "render_not_found",
      "select a retained render of this exact revision",
    );
  }
  return render;
}

interface InitialSource {
  title: string;
  format: Format;
  project?: string | undefined;
  provenance: Provenance;
  operation: "create" | "import" | "copy";
  bytes: Uint8Array;
  processing?: Processing;
}

interface RevisionSource {
  revision: Revision;
  bytes: Uint8Array;
}

interface Derived {
  bytes: Uint8Array;
  processing?: Processing;
  provenance?: Provenance | undefined;
}

/**
 * Does the slow work for the changes of a deliverable. Each method returns the
 * publication, which runs in the transaction of its command.
 */
export class RevisionPreparation {
  readonly #archive: Archive;
  readonly #engine: Engine;
  readonly #formats: Formats;

  constructor(archive: Archive, engine: Engine, formats: Formats) {
    this.#archive = archive;
    this.#engine = engine;
    this.#formats = formats;
  }

  // Refuses evidence that could not be read again.
  async #evidence(
    command: Command,
    format: Format,
    { bytes, processing }: Derived,
  ): Promise<Evidence> {
    const inspection = await this.#formats.inspect(
      format,
      bytes,
      command.signal,
    );
    if (!processing) return { inspection };
    reportText(processing);
    return { inspection, processing };
  }

  #source(id: string, revision: string): RevisionSource {
    const source = this.#archive.revision(id, revision);
    return { revision: source, bytes: this.#archive.bytes(source.native) };
  }

  async #initial(command: Command, source: InitialSource) {
    const { title, format, project, provenance, operation, bytes } = source;
    const prepared = {
      revision: revision({
        command: command.id,
        documentId: digest(`document:${command.id}`),
        title,
        format,
        operation,
        createdAt: command.at,
        bytes,
        provenance,
      }),
      bytes,
      evidence: await this.#evidence(command, format, source),
    };
    return () => this.#archive.create(prepared, title, project);
  }

  async prepareCreate(command: Command, value: z.infer<typeof schemas.create>) {
    const bytes = await this.#formats.create(
      value.format,
      value.contentJSON,
      command.signal,
    );
    return this.#initial(command, { ...value, operation: "create", bytes });
  }

  async prepareImport(command: Command, value: z.infer<typeof schemas.import>) {
    const { uploads } = this.#archive;
    const upload = uploads.get(value.uploadId);
    const bytes = uploads.bytes(value.uploadId);
    if (upload.received !== upload.size || digest(bytes) !== upload.sha256) {
      throw refusal(
        "incomplete_upload",
        "native upload is incomplete or differs from its declared SHA-256",
      );
    }
    const publish = await this.#initial(command, {
      ...value,
      operation: "import",
      bytes,
    });
    return () => {
      uploads.discard(value.uploadId);
      return publish();
    };
  }

  /**
   * A copy keeps the provenance of its content and names the exact revision it
   * started from.
   */
  async prepareCopy(command: Command, value: z.infer<typeof schemas.copy>) {
    const { revision, bytes } = this.#source(value.id, value.revision);
    return this.#initial(command, {
      title: value.title,
      format: revision.format,
      project: value.project,
      provenance: revision.provenance,
      operation: "copy",
      bytes,
      processing: {
        copiedDocument: value.id,
        copiedRevision: value.revision,
      },
    });
  }

  prepareRecalculation(
    command: Command,
    value: z.infer<typeof schemas.expected>,
  ) {
    return this.prepareRevision(
      command,
      value,
      async ({ revision, bytes }) => {
        if (revision.format !== "xlsx") {
          throw refusal(
            "invalid_format",
            "recalculation requires a native XLSX revision",
          );
        }
        const { bytes: recalculated, report } = await this.#engine.recalculate(
          bytes,
          command.signal,
        );
        return { bytes: recalculated, processing: report };
      },
      { operation: "recalculate" },
    );
  }

  async prepareCellUpdate(
    command: Command,
    value: z.infer<typeof schemas.updateCells>,
  ) {
    const target = this.#archive.document(value.id).snapshot();
    const source = this.#archive.document(value.source.id);
    const header = source.snapshot();
    if (
      header.id === target.id ||
      header.project !== target.project ||
      header.format !== "xlsx" ||
      target.format !== "xlsx"
    ) {
      throw refusal(
        "invalid_format",
        "choose another workbook in this project",
      );
    }
    source.requireHead(value.source.revision);
    const { revision, bytes } = this.#source(header.id, header.head);
    const layout = await this.#formats.sheets(bytes, command.signal);
    const inputs = new Map(
      layout.sheets.flatMap((sheet) =>
        sheet.cells.map((cell) => [sheet.id + "!" + cell.ref, cell] as const),
      ),
    );
    const occupied = new Set<string>();
    const operations = value.cells.map(({ from, to, expect }) => {
      const cell = inputs.get(from);
      if (
        !cell ||
        occupied.has(to) ||
        !transferable(cell, revision.operation)
      ) {
        throw refusal(
          "invalid_projection",
          "choose distinct destinations and available workbook values",
        );
      }
      occupied.add(to);
      return { type: "setCell", id: to, expect, value: cell.shown };
    });
    const publish = await this.prepareRevision(
      command,
      value,
      async (base) => ({
        bytes: await this.#formats.edit(
          "xlsx",
          base.bytes,
          canonicalJSON({ operations }),
          command.signal,
        ),
        processing: {
          sourceWorkbook: {
            ...value.source,
            sha256: revision.sha256,
            title: header.title,
          },
          cells: value.cells.map(({ from, to }) => ({ from, to })),
        },
      }),
    );
    // Both heads must still match when the revision and its receipt commit.
    return () => {
      this.#archive.document(header.id).requireHead(header.head);
      return publish();
    };
  }

  async prepareRevision(
    command: Command,
    value: z.infer<typeof schemas.expected>,
    derive: (source: RevisionSource) => Promise<Derived>,
    origin: Origin = { operation: "edit" },
  ) {
    const document = this.#archive.document(value.id);
    document.requireHead(value.expectedRevision);
    const { id, title, format } = document.snapshot();
    const source = this.#source(id, value.expectedRevision);
    const derived = await derive(source);
    const prepared = {
      revision: revision({
        command: command.id,
        documentId: id,
        title,
        format,
        parent: source.revision.id,
        ...origin,
        createdAt: command.at,
        bytes: derived.bytes,
        provenance: derived.provenance ?? source.revision.provenance,
      }),
      bytes: derived.bytes,
      evidence: await this.#evidence(command, format, derived),
    };
    return () => this.#archive.revise(prepared);
  }

  /**
   * Restoring publishes the earlier revision's exact bytes on top of the
   * current one, so history keeps every revision in between.
   */
  prepareRestore(command: Command, value: z.infer<typeof schemas.restore>) {
    return this.prepareRevision(
      command,
      value,
      async ({ revision }) => {
        const restored = this.#source(value.id, value.revision);
        if (restored.revision.sha256 === revision.sha256) {
          throw refusal(
            "invalid_restore",
            "the revision's content is already current",
          );
        }
        return { bytes: restored.bytes };
      },
      { operation: "restore", restored: value.revision },
    );
  }

  // The revision can be removed while the assessment is prepared.
  #assess(
    { id, revision }: z.infer<typeof schemas.selected>,
    assessment: RecordedAssessment,
    files: readonly AssetFile[],
  ) {
    return () => {
      this.#archive.revision(id, revision);
      this.#archive.assess(assessment, files);
      return assessmentValue(assessment);
    };
  }

  async prepareRender(
    command: Command,
    value: z.infer<typeof schemas.selected>,
  ) {
    const { revision, bytes } = this.#source(value.id, value.revision);
    const rendered = await this.#engine.render(
      revision.format,
      bytes,
      command.signal,
    );
    const files = rendered.files.map(({ filename, mime, bytes }) =>
      file(command, filename, mime, bytes),
    );
    const assets = files.map(({ asset }) => asset);
    const pdfs = assets.filter(({ mime }) => mime === ASSET_MIME.pdf);
    if (
      pdfs.length !== 1 ||
      new Set(assets.map((asset) => asset.filename)).size !== assets.length
    ) {
      throw new Error(
        "deliverables: renderer requires one exact PDF and unique derivative filenames",
      );
    }
    const report = renderReportSchema.parse({
      ...rendered.report,
      sourceRevision: value.revision,
      sourceSha256: revision.sha256,
      pdfSha256: pdfs[0]!.sha256,
      pages: rendered.report.pages.map((page) => {
        const image = assets.find(
          ({ filename, mime }) =>
            filename === page.filename && mime === ASSET_MIME.png,
        );
        if (!image) {
          throw new Error("deliverables: rendered page lacks its exact PNG");
        }
        return {
          number: page.number,
          assetId: image.id,
          sha256: image.sha256,
        };
      }),
    });
    if (
      !report.pages.length ||
      report.pages.some((page, index) => page.number !== index + 1)
    ) {
      throw new Error("deliverables: rendered page sequence is incomplete");
    }
    return this.#assess(
      value,
      {
        id: digest(`assessment:${command.id}`),
        revision: value.revision,
        sourceSha256: revision.sha256,
        createdAt: command.at,
        kind: "render",
        report,
        assets,
      },
      files,
    );
  }

  async prepareReview(command: Command, value: z.infer<typeof schemas.review>) {
    const { id, sha256 } = this.#archive.revision(value.id, value.revision);
    const rendered = requireRender(
      this.#archive.assessments({ id }),
      value.renderId,
    );
    const { renderId, pages, verdict, notes } = value;
    const numbers = new Set(rendered.report.pages.map(({ number }) => number));
    if (
      new Set(pages).size !== pages.length ||
      pages.some((page) => !numbers.has(page))
    ) {
      throw refusal(
        "invalid_review",
        "review pages must be unique and belong to the exact render",
      );
    }
    return this.#assess(
      value,
      {
        id: digest(`assessment:${command.id}`),
        revision: id,
        sourceSha256: sha256,
        createdAt: command.at,
        kind: "review",
        report: {
          sourceRevision: id,
          sourceSha256: sha256,
          renderId,
          pages,
          verdict,
          notes,
          reviewer: command.author,
        },
        assets: [],
      },
      [],
    );
  }

  // The derivative is attached only if its source revision is still retained
  // when the command commits.
  #attach({ id, revision }: z.infer<typeof schemas.selected>, file: AssetFile) {
    return (): Asset => {
      this.#archive.revision(id, revision);
      return this.#archive.attach(revision, file);
    };
  }

  async prepareExport(command: Command, value: z.infer<typeof schemas.export>) {
    const header = this.#archive.document(value.id).snapshot();
    const revision = this.#archive.revision(value.id, value.revision);
    if (
      value.renderId !== undefined &&
      value.kind !== "bundle" &&
      !(value.kind === "pdf" && revision.format !== "pdf")
    ) {
      throw refusal(
        "invalid_export",
        "renderId only applies to a bundle or an Office PDF",
      );
    }
    if (value.kind === "csv") {
      if (revision.format !== "xlsx" || !value.sheetPart) {
        throw refusal(
          "invalid_csv_source",
          "CSV export requires an XLSX revision and its inspected sheetPart",
        );
      }
      const bytes = await this.#formats.csv(
        this.#archive.bytes(revision.native),
        value.sheetPart,
        command.signal,
      );
      return this.#attach(
        value,
        file(command, filename(header.title, "csv"), ASSET_MIME.csv, bytes),
      );
    }
    if (value.sheetPart !== undefined) {
      throw refusal(
        "invalid_export",
        "sheetPart is only meaningful for CSV export",
      );
    }
    const native = () =>
      this.#archive.revision(value.id, value.revision).native;
    if (
      value.kind === "native" ||
      (value.kind === "pdf" && revision.format === "pdf")
    ) {
      return native;
    }
    const assessments = this.#archive.assessments(revision);
    const render =
      value.renderId === undefined
        ? assessments.findLast(({ kind }) => kind === "render")
        : requireRender(assessments, value.renderId);
    if (value.kind === "pdf") {
      const pdf = render?.assets.find(({ mime }) => mime === ASSET_MIME.pdf);
      if (!pdf) {
        throw refusal(
          "render_required",
          "render this exact native revision before exporting its PDF",
        );
      }
      return () => this.#archive.asset(pdf.id);
    }
    const { inspection, processing } = this.#archive.evidence(revision);
    const entries = new Map<string, Uint8Array>([
      [
        `native/${revision.native.filename}`,
        this.#archive.bytes(revision.native),
      ],
      [
        "evidence.json",
        Buffer.from(
          canonicalJSON({
            document: header,
            revision,
            inspection,
            processing: processing ?? null,
            assessments,
            includedRenderId: render?.id ?? null,
            exportedAt: command.at,
            meaning:
              "Native bytes are authoritative. Checks, renderings and attributed reviews apply only to the recorded revision. Author provenance is not independent verification.",
          }),
        ),
      ],
    ]);
    for (const asset of render?.assets ?? []) {
      entries.set(`render/${asset.filename}`, this.#archive.bytes(asset));
    }
    return this.#attach(
      value,
      file(
        command,
        filename(header.title, "zip"),
        ASSET_MIME.zip,
        encodeArchive(entries, LIMITS.renderBytes),
      ),
    );
  }
}
