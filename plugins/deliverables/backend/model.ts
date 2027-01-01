import { canonicalJSON, parseJSON, type ToolResult } from "@flame/backend-sdk";
import { projectNumbers } from "@frame/sdk/json";
import { z } from "zod";
import { REVISION_OPERATIONS } from "../contracts/methods";
import {
  schemas,
  type Assessment,
  type Revision,
} from "../contracts/capability";
import {
  STAGED_OPERATIONS,
  contentLimits,
  emptyProvenance,
  formatCatalogSchema,
  inspectionSchema,
} from "../contracts/content";
import {
  documentLayoutSchema,
  slideLayoutSchema,
  workbookLayoutSchema,
} from "../contracts/layouts";
import { renderReportSchema, reviewReportSchema } from "../contracts/evidence";
import { LIMITS, MODEL_LIMITS } from "../contracts/limits";
import { decodeInput, type Application, type Operation } from "./application";
import {
  project,
  selectedPath,
  selection,
  size,
  snakeCase,
  snakeKeys,
} from "./model-view";
import { refusal } from "./refusal";

export type ModelTool = {
  name: string;
  title: string;
  description: string;
  input: z.ZodObject;
};

function formatJSON(value: unknown): string {
  const json = canonicalJSON(value);
  if (Buffer.byteLength(json) > contentLimits.jsonBytes) {
    throw refusal(
      "input_capacity",
      "document content or edits exceed the size limit listed by deliverables_read_catalog",
    );
  }
  return json;
}

/**
 * Frame validates model arguments before dispatch. Encode format-owned data
 * before decodeInput projects the envelope's counts and offsets to JS numbers.
 */
export function modelInput<T extends Record<string, unknown>>(
  input: z.ZodObject & z.ZodType<T>,
) {
  const fields = new Map<
    string,
    { key: string; encode?: (value: unknown) => string }
  >();
  const shape: Record<string, z.ZodType> = {};
  for (const [key, field] of Object.entries(input.shape)) {
    if (key === "contentJSON") {
      fields.set("content", { key, encode: formatJSON });
      shape.content = z
        .looseObject({})
        .describe(
          "Document content matching the format's create schema from deliverables_read_catalog. Keep the original field names.",
        );
    } else if (key === "operationsJSON") {
      fields.set("operations", {
        key,
        encode: (operations) => formatJSON({ operations }),
      });
      shape.operations = z
        .array(z.looseObject({}))
        .min(1)
        .max(contentLimits.editOperations)
        .describe(
          "The operations array from the format's edit schema in deliverables_read_catalog. Keep each operation's field names and exact expected values.",
        );
    } else {
      const name = snakeCase(key);
      fields.set(name, { key });
      shape[name] = field;
    }
  }
  return {
    schema: z.toJSONSchema(z.strictObject(shape), { io: "input" }) as {
      type: "object";
    },
    decode(value: unknown) {
      const wire = Object.entries(value as Record<string, unknown>).map(
        ([name, entry]) => {
          const { key, encode } = fields.get(name)!;
          return [key, encode ? encode(entry) : entry];
        },
      );
      return decodeInput<T>(input, Object.fromEntries(wire));
    },
  };
}

const documentId = schemas.header.shape.id.describe(
  "Document ID from deliverables_list or the document_id in a previous result.",
);
const expectedRevision = schemas.expected.shape.expectedRevision.describe(
  "Current revision ID from the document head. Read the document again if the revision has changed.",
);
const before = schemas.page.shape.before.describe(
  "Cursor from the previous page's next field. Omit for the newest entries.",
);
const limit = schemas.page.shape.limit
  .default(LIMITS.pageSize)
  .describe(`Maximum entries to return. Defaults to ${LIMITS.pageSize}.`);
const title = schemas.create.shape.title.describe(
  "The document title, up to 180 characters.",
);
const source = schemas.provenance.shape.sources.element;
const provenance = schemas.provenance
  .extend({
    sources: z
      .array(
        source.extend({
          title: source.shape.title.describe("The source's title."),
          uri: source.shape.uri.describe('Link to the source, or "".'),
          note: source.shape.note.describe('What the source supports, or "".'),
        }),
      )
      .max(LIMITS.provenanceSources)
      .describe("The sources the content is based on. May be empty."),
    assumptions: schemas.provenance.shape.assumptions.describe(
      "Assumptions the content relies on. May be empty.",
    ),
    units: schemas.provenance.shape.units.describe(
      'The units used for measurements, such as "seconds", or "" if none apply.',
    ),
    reproduction: schemas.provenance.shape.reproduction.describe(
      'How to reproduce the figures, or "".',
    ),
  })
  .describe(
    "Where the content came from. It is recorded with the revision but not verified.",
  );
const initialProvenance = provenance
  .default(emptyProvenance)
  .describe(
    "Sources, assumptions, units and reproduction steps to record with this file. Omit if none apply.",
  );
const revisionView = schemas.readInput.extend({
  id: documentId,
  revision: schemas.readInput.shape.revision.describe(
    "The revision id to read. Defaults to the current revision; required with path.",
  ),
  sourceSha256: schemas.asset.shape.sha256
    .optional()
    .describe(
      "The source_sha256 returned with that revision. Required with path; a mismatch is refused.",
    ),
  ...selection,
});
const nextPage = "Pass the returned next as before to get the following page.";
const stagedEdits = Object.entries(STAGED_OPERATIONS)
  .map(
    ([format, operations]) =>
      `${format.toUpperCase()} ${operations.join(", ")}`,
  )
  .join("; ");

/**
 * A model never names a Project; the Run's captured one scopes list, create,
 * import and copy.
 */
export const modelTools = {
  catalog: {
    name: "deliverables_read_catalog",
    title: "Look up document formats",
    description: [
      "Look up document formats, input schemas and examples before creating or editing a file.",
      "Call this before deliverables_create, deliverables_edit or deliverables_suggest for the exact shape of the content or edit operations. The overview lists each format's limitations, the rendering engines and size limits. Pass format with section `create`, `edit` or `example` for that format's content schema, edit schema or a complete example; sections `engines` and `limits` take no format. PDFs can be imported and edited but not created.",
      "Large sections come back in pages: pass path to open part of a section, append an entry's key to go deeper, and continue from next_offset.",
    ].join("\n\n"),
    input: z.strictObject({
      format: schemas.format
        .optional()
        .describe(
          "The format to read. Required for sections create, edit and example; omit it for engines and limits.",
        ),
      section: z
        .enum(["overview", "create", "edit", "example", "engines", "limits"])
        .optional()
        .describe("The part of the catalog to read. Defaults to overview."),
      ...selection,
      path: selection.path.describe(
        "Property names or array indexes selecting part of the section. Defaults to the whole section; pass [] to page through it with offset.",
      ),
    }),
  },
  list: {
    name: "deliverables_list",
    title: "List documents",
    description: [
      "List documents, spreadsheets, slide decks and PDFs, newest first.",
      `In a project, only that project's documents are listed. Each entry has the document id, title, format and current revision id (head). ${nextPage}`,
      "Open a document with deliverables_read.",
    ].join("\n\n"),
    input: schemas.page.extend({ before, limit }),
  },
  read: {
    name: "deliverables_read",
    title: "Read a document",
    description: [
      "Read a document, spreadsheet, presentation or PDF and inspect its content, checks and sources.",
      'Without path it returns the document, the revision (the current one unless you pass revision) with its source_sha256, and counts of inspection items, checks, renders and reviews. For more, call again with that revision, its source_sha256 and a path into document, revision, inspection, processing or assessments, such as ["inspection","items"], ["inspection","checks"] or ["revision","provenance"]. Append an entry\'s key to open it, and continue from next_offset. Text offsets count Unicode code points.',
      "Inspection items carry text runs, slides, sheets, pages and form fields with the ids edits use. For editable structure with edit preconditions, use deliverables_read_slides, deliverables_read_sheets or deliverables_read_blocks. To open a render or review listed under assessments, use deliverables_read_assessment.",
    ].join("\n\n"),
    input: revisionView,
  },
  slides: {
    name: "deliverables_read_slides",
    title: "Read presentation slides",
    description: [
      "Read presentation slides, elements and text with their IDs in a PPTX file.",
      'Without path it returns the slide size, the layouts insertSlide accepts, and each slide with its element and note counts. Then call again with the returned revision, its source_sha256 and a path such as ["slides","0","elements"] or ["slides","0","notes"]. Each element has its id, kind, frame in EMUs (914400 per inch), text runs with the ids replaceText needs, and chart data; a chart whose workbook is `mixed` cannot take setChartData.',
      "Copy current values into an operation's expect exactly, then send the operations with deliverables_edit or deliverables_suggest. For XLSX use deliverables_read_sheets; for DOCX, deliverables_read_blocks.",
    ].join("\n\n"),
    input: revisionView,
  },
  sheets: {
    name: "deliverables_read_sheets",
    title: "Read workbook sheets",
    description: [
      "Read workbook sheets, spreadsheet cells and formulas in an XLSX file.",
      'Without path it returns each sheet\'s id, name, size and cell counts. Then call again with the returned revision, its source_sha256 and a path such as ["sheets","0","cells"] or ["sheets","0","locked"]. Each cell has its ref, its exact expect, the value it shows (a formula result stays blank until deliverables_recalculate runs) and, when one exists, the setCell value that reproduces it. Locked ranges in merges, tables and shared formulas refuse setCell.',
      'Address a cell in setCell as "<sheet id>!<ref>" and copy its expect exactly; an empty cell\'s expect is "". A sheet id is also the sheet_part for CSV export with deliverables_export. For PPTX use deliverables_read_slides; for DOCX, deliverables_read_blocks.',
    ].join("\n\n"),
    input: revisionView,
  },
  blocks: {
    name: "deliverables_read_blocks",
    title: "Read document blocks",
    description: [
      "Read paragraphs and tables in a DOCX file with their block and text run IDs.",
      'Without path it returns block, paragraph and table counts and each heading with its block index. Then call again with the returned revision, its source_sha256 and a path such as ["blocks"] or ["blocks","12"]. A paragraph has its block id, expect, style ("" when none), list and alignment, and text runs with the ids replaceText needs; a table has its cell text.',
      "Copy a block's expect exactly into insertParagraph (with after), deleteBlock or setParagraphStyle, and a run's text into replaceText's expect. Block ids are positions in that revision. Text in headers, footers and text boxes is in the inspection items of deliverables_read. For PPTX use deliverables_read_slides; for XLSX, deliverables_read_sheets.",
    ].join("\n\n"),
    input: revisionView,
  },
  assessment: {
    name: "deliverables_read_assessment",
    title: "Read a render or review report",
    description: [
      "Inspect the rendering results or visual review for a document revision.",
      'Without path it returns a summary: for a render, the page count and the number of error, warning and info checks; for a review, its verdict, pages and reviewer. Use path ["report","pages"] for each page\'s image asset_id, ["report","checks"], ["report","extracted_text"], ["report","notes"] for a review\'s notes, or ["assets"] for every file. Append an entry\'s key to open it, and continue from next_offset.',
      "To look at a page, pass its asset_id to deliverables_view_page.",
    ].join("\n\n"),
    input: schemas.assessmentInput.extend({
      id: documentId,
      revision: schemas.assessmentInput.shape.revision.describe(
        "The revision the render or review belongs to.",
      ),
      assessmentId: schemas.assessmentInput.shape.assessmentId.describe(
        "The id returned by deliverables_render or deliverables_review, or listed under assessments by deliverables_read.",
      ),
      ...selection,
    }),
  },
  history: {
    name: "deliverables_list_revisions",
    title: "List document revisions",
    description: [
      "List a document's revisions, newest first.",
      `Each entry has the revision id, its parent, when and how it was made (create, import, copy, edit, recalculate or restore) and its size. Renders and reviews belong to one revision and do not carry over to later ones. ${nextPage}`,
      "Use deliverables_read with a revision to inspect it, and deliverables_restore to make an earlier one current again.",
    ].join("\n\n"),
    input: schemas.historyInput.extend({ id: documentId, before, limit }),
  },
  create: {
    name: "deliverables_create",
    title: "Create a document, workbook or slides",
    description: [
      "Create a new Word document (DOCX), Excel spreadsheet (XLSX) or PowerPoint presentation (PPTX).",
      "Read the format's content schema with deliverables_read_catalog (section `create`, or `example` for a complete sample) and pass the content object directly. The result identifies the new document and its first revision.",
      "Formula results are not computed on creation; run deliverables_recalculate before relying on them. Check the layout with deliverables_render. To start from an existing file instead, use deliverables_copy or deliverables_import.",
    ].join("\n\n"),
    input: schemas.create.omit({ project: true }).extend({
      title,
      format: schemas.create.shape.format.describe(
        "Use docx for text, xlsx for a workbook or pptx for slides.",
      ),
      provenance: initialProvenance,
    }),
  },
  edit: {
    name: "deliverables_edit",
    title: "Edit a document, workbook or slides",
    description: [
      "Edit a document, spreadsheet, presentation or PDF and save the changes as a revision.",
      "Read the format's edit schema with deliverables_read_catalog (section `edit`), and the IDs and expected values with deliverables_read_slides, deliverables_read_sheets or deliverables_read_blocks, or deliverables_read for PDFs. All operations apply together or not at all, and parts of the file you do not touch stay as they are.",
      "The new revision starts without renders or reviews. In an XLSX, edits clear formula results until deliverables_recalculate runs. To propose changes for the user to adopt instead, use deliverables_suggest.",
    ].join("\n\n"),
    input: schemas.edit.omit({ adopted: true }).extend({
      id: documentId,
      expectedRevision,
      provenance: provenance
        .optional()
        .describe(
          "Replaces the provenance recorded for the new revision. Defaults to the current revision's provenance.",
        ),
    }),
  },
  uploads: {
    name: "deliverables_list_uploads",
    title: "List uploaded files",
    description: [
      "List files uploaded for import and how much of each has arrived.",
      "The user uploads files in the Deliverables view. An upload is complete when received equals size; then pass its id as upload_id to deliverables_import.",
    ].join("\n\n"),
    input: schemas.empty,
  },
  import: {
    name: "deliverables_import",
    title: "Import an uploaded file",
    description: [
      "Import a completed upload as a new document, keeping the original file.",
      "Find the upload with deliverables_list_uploads; it must be complete. The file is saved unchanged in the current project as the document's first revision, and the upload is used up. Files with macros, encryption, active content or other unsupported features are refused rather than altered.",
      "Imported PDFs can have pages rotated or reordered and form fields filled with deliverables_edit.",
    ].join("\n\n"),
    input: schemas.import.omit({ project: true }).extend({
      title,
      format: schemas.import.shape.format.describe(
        "The uploaded file's format. It must match the file's contents.",
      ),
      uploadId: schemas.import.shape.uploadId.describe(
        "The id of a complete upload from deliverables_list_uploads.",
      ),
      provenance: initialProvenance,
    }),
  },
  render: {
    name: "deliverables_render",
    title: "Render a document",
    description: [
      "Render a document revision to a PDF with one image per page.",
      "Use this to see the actual layout before a review or a PDF export. It needs a configured rendering engine (section `engines` of deliverables_read_catalog) and can take a while. The result has the render id, page count and check counts; read pages and checks with deliverables_read_assessment and look at a page with deliverables_view_page.",
      "A successful render does not mean the layout is right; record what you saw with deliverables_review. Each revision needs its own render.",
    ].join("\n\n"),
    input: schemas.selected.extend({
      id: documentId,
      revision: schemas.selected.shape.revision.describe(
        "The revision id to render.",
      ),
    }),
  },
  recalculate: {
    name: "deliverables_recalculate",
    title: "Recalculate a workbook",
    description: [
      "Recalculate an XLSX workbook's formulas, saving the results as a new revision.",
      "Run this after creating or editing a workbook whose formula results you need, such as before a CSV export. It needs a configured rendering engine. Recalculation can change some formatting; the previous revision is kept. Read the results and any formula errors with deliverables_read_sheets.",
    ].join("\n\n"),
    input: schemas.expected.extend({ id: documentId, expectedRevision }),
  },
  restore: {
    name: "deliverables_restore",
    title: "Restore an earlier revision",
    description: [
      "Restore an earlier revision by saving its content as a new revision.",
      "Find revisions with deliverables_list_revisions. Every revision in between stays in history. The call is refused if the earlier revision's content is already current. The new revision starts without renders or reviews.",
    ].join("\n\n"),
    input: schemas.restore.extend({
      id: documentId,
      expectedRevision,
      revision: schemas.restore.shape.revision.describe(
        "The earlier revision id whose content to restore.",
      ),
    }),
  },
  copy: {
    name: "deliverables_copy",
    title: "Copy a document",
    description: [
      "Start a new document from a revision of an existing one, such as a template.",
      "The new document's first revision has the same file content, including masters, layouts, themes, styles and sample text, and keeps the source's provenance. It is saved in the current project, and later changes to the source do not affect it. Change the copy with deliverables_edit.",
    ].join("\n\n"),
    input: schemas.copy.omit({ project: true }).extend({
      id: schemas.copy.shape.id.describe("The document id to copy from."),
      revision: schemas.copy.shape.revision.describe(
        "The revision id to copy.",
      ),
      title: schemas.copy.shape.title.describe(
        "The new document's title, up to 180 characters.",
      ),
    }),
  },
  review: {
    name: "deliverables_review",
    title: "Record a visual review",
    description: [
      "Record your visual review of rendered pages, with a verdict and notes.",
      "First render the revision with deliverables_render and look at its pages with deliverables_view_page. The review is attributed to you and attached to that revision; it does not change the document and is not an approval to publish.",
    ].join("\n\n"),
    input: schemas.review.extend({
      id: documentId,
      revision: schemas.review.shape.revision.describe(
        "The revision the render belongs to.",
      ),
      renderId: schemas.review.shape.renderId.describe(
        "The render id returned by deliverables_render.",
      ),
      pages: schemas.review.shape.pages.describe(
        "The page numbers you looked at, each once, all within the render.",
      ),
      verdict: schemas.review.shape.verdict.describe(
        "Use accepted when the pages look right and changes_requested otherwise.",
      ),
      notes: schemas.review.shape.notes.describe(
        "What you checked and what needs to change.",
      ),
    }),
  },
  export: {
    name: "deliverables_export",
    title: "Export a document",
    description: [
      "Export a revision in its original format, as a PDF or ZIP bundle, or as a CSV for one sheet.",
      "`native` returns the DOCX, XLSX, PPTX or PDF file itself. `pdf` returns a PDF from an existing render of an Office file, so run deliverables_render first; a PDF document returns itself. `csv` exports the XLSX sheet named by sheet_part and needs calculated formula results without errors; values that look like formulas are escaped. `bundle` is a ZIP with the native file, a preview if available and a manifest of the revision's checks, renders and reviews.",
      "The result is the file's asset id, filename, size and SHA-256. Exporting does not send, publish or save the file anywhere.",
    ].join("\n\n"),
    input: schemas.export.extend({
      id: documentId,
      revision: schemas.export.shape.revision.describe(
        "The revision id to export.",
      ),
      kind: schemas.export.shape.kind.describe("What to produce."),
      renderId: schemas.export.shape.renderId.describe(
        "For an Office PDF or bundle, select a render id from this revision. Defaults to the latest render.",
      ),
      sheetPart: schemas.export.shape.sheetPart.describe(
        "For csv, the sheet id from deliverables_read_sheets. Omit it for other kinds.",
      ),
    }),
  },
  threads: {
    name: "deliverables_list_threads",
    title: "List comment threads",
    description: [
      "List a document's comment threads and their messages, newest first.",
      `Each thread shows where it was made (the revision, object id and the text quoted then), whether it is open or resolved, and its messages. A thread keeps its quote after the object changes or is removed. Answer with deliverables_reply. ${nextPage}`,
    ].join("\n\n"),
    input: schemas.threadsInput.extend({
      id: documentId,
      status: schemas.threadsInput.shape.status.describe(
        "Only list threads with this status. Defaults to both.",
      ),
      before,
      limit,
    }),
  },
  reply: {
    name: "deliverables_reply",
    title: "Reply to a comment thread",
    description: [
      "Reply to a comment thread on a document.",
      "Find threads with deliverables_list_threads. Pass revision to point to the revision that addresses the comment. Replying never resolves a thread; the user who commented decides that.",
    ].join("\n\n"),
    input: schemas.reply.extend({
      id: documentId,
      thread: schemas.reply.shape.thread.describe(
        "The thread id from deliverables_list_threads.",
      ),
      body: schemas.reply.shape.body.describe(
        "The reply text, up to 2000 characters.",
      ),
      revision: schemas.reply.shape.revision.describe(
        "A revision of this document that addresses the comment. Omit it when there is none.",
      ),
    }),
  },
  suggestions: {
    name: "deliverables_list_suggestions",
    title: "List suggested edits",
    description: [
      "List a document's suggested edits and whether each was adopted, newest first.",
      `Each suggestion shows the revision it was made against, its note and operations, and its status: pending, adopted or dismissed. The chosen indices are zero-based operations taken into a local draft. Only publication links unchanged choices to the saved revision. Make new suggestions with deliverables_suggest. ${nextPage}`,
    ].join("\n\n"),
    input: schemas.suggestionsInput.extend({
      id: documentId,
      status: schemas.suggestionsInput.shape.status.describe(
        "Only list suggestions with this status. Defaults to all.",
      ),
      before,
      limit,
    }),
  },
  suggest: {
    name: "deliverables_suggest",
    title: "Suggest edits",
    description: [
      "Propose edits for the user to review and adopt in the document editor.",
      "Nothing changes until the user adopts the suggestion into their draft and saves it. Use deliverables_edit to change the document directly.",
      `Only these operations can be suggested: ${stagedEdits}. PDFs cannot take suggestions. Take ids and expect values from deliverables_read_slides, deliverables_read_sheets or deliverables_read_blocks for the same revision you pass here.`,
    ].join("\n\n"),
    input: schemas.suggest.extend({
      id: documentId,
      revision: schemas.suggest.shape.revision.describe(
        "The revision id the operations were read from.",
      ),
      note: schemas.suggest.shape.note.describe(
        "A short explanation for the user, up to 2000 characters. May be empty.",
      ),
    }),
  },
  remove: {
    name: "deliverables_remove",
    title: "Delete a document",
    description: [
      "Permanently delete a document and all its revisions, renders, comments and files.",
      "This cannot be undone. Only remove a document when the user asks for it.",
    ].join("\n\n"),
    input: schemas.expected.extend({ id: documentId, expectedRevision }),
  },
} satisfies Partial<Record<Operation, ModelTool>>;

export const viewPage = {
  name: "deliverables_view_page",
  title: "View a rendered page",
  description: [
    "Show a rendered PDF page as an image to inspect its layout.",
    'Get page asset_id values from deliverables_read_assessment with path ["report","pages"] after deliverables_render. Judge layout from the image; extracted text does not show it. Viewing a page records no review; use deliverables_review for that.',
  ].join("\n\n"),
  input: z.strictObject({
    assetId: schemas.asset.shape.id.describe(
      "The page image's asset_id from a render report.",
    ),
  }),
} satisfies ModelTool;

function revisionSummary(value: Revision) {
  return {
    id: value.id,
    documentId: value.documentId,
    ...(value.parent === undefined ? {} : { parent: value.parent }),
    createdAt: value.createdAt,
    operation: value.operation,
    ...(value.operation === "restore" ? { restored: value.restored } : {}),
    format: value.format,
    sha256: value.sha256,
    size: value.size,
    nativeAssetId: value.native.id,
  };
}

function assessmentSummary(value: Assessment) {
  const { reportJSON, assets, ...identity } = value;
  const report =
    value.kind === "render"
      ? renderReportSchema.parse(projectNumbers(parseJSON(reportJSON)))
      : reviewReportSchema.parse(projectNumbers(parseJSON(reportJSON)));
  return {
    ...identity,
    assetCount: assets.length,
    report:
      "verdict" in report
        ? {
            verdict: report.verdict,
            pages: report.pages,
            reviewer: report.reviewer,
          }
        : {
            pageCount: report.pages.length,
            fontStatus: report.fontStatus,
            checks: {
              error: report.checks.filter((check) => check.severity === "error")
                .length,
              warning: report.checks.filter(
                (check) => check.severity === "warning",
              ).length,
              info: report.checks.filter((check) => check.severity === "info")
                .length,
            },
          },
  };
}

export function commandProjection(operation: string, value: unknown): unknown {
  if (REVISION_OPERATIONS.some((name) => name === operation)) {
    return snakeKeys(revisionSummary(schemas.revision.parse(value)));
  }
  if (operation === "render" || operation === "review") {
    return snakeKeys(assessmentSummary(schemas.assessment.parse(value)));
  }
  if (operation === "reply") {
    const thread = schemas.thread.parse(value);
    return {
      id: thread.id,
      status: thread.status,
      messages: thread.messages.length,
    };
  }
  return snakeKeys(value);
}

type QuerySource = Pick<Application, "query">;

type QueryProjection = { retained: unknown; model: unknown };

type RetainedCatalog = ReturnType<typeof schemas.catalog.parse>;

type CatalogFormat = ReturnType<
  typeof formatCatalogSchema.parse
>["formats"][number];

type CatalogSection = NonNullable<
  ReturnType<typeof modelTools.catalog.input.parse>["section"]
>;

// The overview may narrow to one format; engine and limit views never select
// one; schemas and examples always belong to exactly one format.
function catalogSource(
  section: CatalogSection,
  format: CatalogFormat | undefined,
  formats: readonly CatalogFormat[],
  retained: RetainedCatalog,
): unknown {
  if (section === "overview") {
    return {
      formats: (format ? [format] : formats).map((format) => ({
        format: format.format,
        can_create: format.createSchemaJSON !== undefined,
        limitations: format.limitations,
      })),
      engines: snakeKeys(JSON.parse(retained.enginesJSON)),
      limits: snakeKeys(JSON.parse(retained.limitsJSON)),
    };
  }
  if (section === "engines" || section === "limits") {
    if (format) {
      throw refusal(
        "invalid_projection",
        "engine and limit views do not select a format",
      );
    }
    return snakeKeys(
      parseJSON(
        section === "engines" ? retained.enginesJSON : retained.limitsJSON,
      ),
    );
  }
  if (!format) {
    throw refusal(
      "invalid_projection",
      "select one format before reading its schema or example",
    );
  }
  const original = {
    create: format.createSchemaJSON,
    edit: format.editSchemaJSON,
    example: format.exampleJSON,
  }[section];
  if (original === undefined) {
    throw refusal(
      "unsupported_format_operation",
      "the selected format does not define this operation",
    );
  }
  // Content and edit operations use the format owner's original keys.
  return parseJSON(original);
}

async function catalogProjection(
  application: QuerySource,
  input: Record<string, unknown>,
  signal: AbortSignal,
): Promise<QueryProjection> {
  const request = modelTools.catalog.input.parse(input);
  const retained = schemas.catalog.parse(
    await application.query("catalog", {}, signal),
  );
  const formats = formatCatalogSchema.parse(
    JSON.parse(retained.formatsJSON),
  ).formats;
  const section = request.section ?? "overview";
  const format =
    request.format &&
    formats.find((format) => format.format === request.format);
  if (request.format && !format) {
    throw refusal(
      "unsupported_format",
      "format is not in the original catalog",
    );
  }
  const source = catalogSource(section, format, formats, retained);
  return {
    retained,
    model: {
      ...(request.format ? { format: request.format } : {}),
      section,
      view: project(source, request),
    },
  };
}

async function documentProjection(
  application: QuerySource,
  input: Record<string, unknown>,
  signal: AbortSignal,
): Promise<QueryProjection> {
  const request = modelTools.read.input.parse(input);
  selectedPath(request);
  if (
    request.path !== undefined &&
    (request.revision === undefined || request.sourceSha256 === undefined)
  ) {
    throw refusal(
      "revision_required",
      "read a summary first, then pin its exact revision and source_sha256 for inspection paging",
    );
  }
  const retained = schemas.read.parse(
    await application.query(
      "read",
      { id: request.id, revision: request.revision },
      signal,
    ),
  );
  if (
    request.sourceSha256 !== undefined &&
    request.sourceSha256 !== retained.revision.sha256
  ) {
    throw refusal(
      "source_conflict",
      "the retained revision differs from the expected source SHA-256",
    );
  }
  const inspection = inspectionSchema.parse(
    projectNumbers(parseJSON(retained.inspectionJSON)),
  );
  const source = snakeKeys({
    document: retained.document,
    revision: retained.revision,
    inspection,
    ...(retained.processingJSON === undefined
      ? {}
      : { processing: parseJSON(retained.processingJSON) }),
    assessments: retained.assessments,
  });
  const identity = {
    documentId: retained.document.id,
    revision: retained.revision.id,
    sourceSha256: retained.revision.sha256,
  };
  return {
    retained,
    model: snakeKeys({
      ...identity,
      ...(request.path === undefined
        ? {
            document: retained.document,
            native: revisionSummary(retained.revision),
            inspection: {
              format: inspection.format,
              ...(inspection.title === undefined
                ? {}
                : { title: inspection.title }),
              retainedTruncated: inspection.truncated,
              items: inspection.items.length,
              checks: inspection.checks.length,
              facts: Object.keys(inspection.facts).length,
            },
            assessmentCount: retained.assessments.length,
            processingAvailable: retained.processingJSON !== undefined,
          }
        : {
            view: project(source, request),
            retainedTruncated: inspection.truncated,
          }),
    }),
  };
}

async function assessmentProjection(
  application: QuerySource,
  input: Record<string, unknown>,
  signal: AbortSignal,
): Promise<QueryProjection> {
  const request = modelTools.assessment.input.parse(input);
  selectedPath(request);
  const retained = schemas.assessment.parse(
    await application.query(
      "assessment",
      {
        id: request.id,
        revision: request.revision,
        assessmentId: request.assessmentId,
      },
      signal,
    ),
  );
  const { reportJSON, ...metadata } = retained;
  return {
    retained,
    model: snakeKeys({
      documentId: request.id,
      ...(request.path === undefined
        ? assessmentSummary(retained)
        : {
            assessmentId: retained.id,
            revision: retained.revision,
            sourceSha256: retained.sourceSha256,
            view: project(
              snakeKeys({ ...metadata, report: parseJSON(reportJSON) }),
              request,
            ),
          }),
    }),
  };
}

type LayoutOperation = Extract<Operation, "slides" | "sheets" | "blocks">;

// A model reads an outline first, then pages one exact revision's layout by path.
async function layoutProjection<T>(
  application: QuerySource,
  operation: LayoutOperation,
  input: Record<string, unknown>,
  signal: AbortSignal,
  schema: z.ZodType<T>,
  outline: (layout: T) => Record<string, unknown>,
): Promise<QueryProjection> {
  const request = modelTools[operation].input.parse(input);
  selectedPath(request);
  if (
    request.path !== undefined &&
    (request.revision === undefined || request.sourceSha256 === undefined)
  ) {
    throw refusal(
      "revision_required",
      "read an outline first, then pin its exact revision and source_sha256 for layout paging",
    );
  }
  const retained = schemas[operation].parse(
    await application.query(
      operation,
      { id: request.id, revision: request.revision },
      signal,
    ),
  );
  if (
    request.sourceSha256 !== undefined &&
    request.sourceSha256 !== retained.sourceSha256
  ) {
    throw refusal(
      "source_conflict",
      "the retained revision differs from the expected source SHA-256",
    );
  }
  const layout = schema.parse(projectNumbers(parseJSON(retained.layoutJSON)));
  return {
    retained,
    model: snakeKeys({
      documentId: retained.document.id,
      revision: retained.revision,
      sourceSha256: retained.sourceSha256,
      ...(request.path === undefined
        ? outline(layout)
        : { view: project(snakeKeys(layout), request) }),
    }),
  };
}

export async function queryProjection(
  application: QuerySource,
  operation: Operation,
  input: Record<string, unknown>,
  signal: AbortSignal,
): Promise<QueryProjection> {
  switch (operation) {
    case "catalog":
      return catalogProjection(application, input, signal);
    case "read":
      return documentProjection(application, input, signal);
    case "assessment":
      return assessmentProjection(application, input, signal);
    case "slides":
      return layoutProjection(
        application,
        operation,
        input,
        signal,
        slideLayoutSchema,
        (layout) => ({
          width: layout.width,
          height: layout.height,
          layouts: layout.layouts,
          slides: layout.slides.map((slide) => ({
            id: slide.id,
            number: slide.number,
            name: slide.name,
            elements: slide.elements.length,
            notes: slide.notes.length,
          })),
        }),
      );
    case "sheets":
      return layoutProjection(
        application,
        operation,
        input,
        signal,
        workbookLayoutSchema,
        (layout) => ({
          sheets: layout.sheets.map((sheet) => ({
            id: sheet.id,
            name: sheet.name,
            rows: sheet.rows,
            columns: sheet.columns,
            cells: sheet.cells.length,
            locked: sheet.locked.length,
          })),
        }),
      );
    case "blocks":
      return layoutProjection(
        application,
        operation,
        input,
        signal,
        documentLayoutSchema,
        (layout) => ({
          blocks: layout.blocks.length,
          paragraphs: layout.blocks.filter(
            (block) => block.kind === "paragraph",
          ).length,
          tables: layout.blocks.filter((block) => block.kind === "table")
            .length,
          headings: layout.blocks.flatMap((block, index) =>
            block.kind === "paragraph" && /^Heading[1-9]$/u.test(block.style)
              ? [
                  {
                    index,
                    style: block.style,
                    text: block.runs.map((run) => run.text).join(""),
                  },
                ]
              : [],
          ),
        }),
      );
    case "list": {
      const retained = schemas.list.parse(
        await application.query(operation, input, signal),
      );
      return {
        retained,
        model: snakeKeys({
          ...retained,
          entries: retained.entries.map(({ headCall: _, ...entry }) => entry),
        }),
      };
    }
    case "history": {
      const retained = schemas.history.parse(
        await application.query(operation, input, signal),
      );
      return {
        retained,
        model: snakeKeys({
          ...retained,
          entries: retained.entries.map(revisionSummary),
        }),
      };
    }
    default: {
      const retained = await application.query(operation, input, signal);
      return { retained, model: snakeKeys(retained) };
    }
  }
}

/**
 * Text is the bounded model projection; structured content remains the exact
 * original result. Recovery calls this same pure projection over the original receipt.
 */
export function toolResult(value: unknown, modelValue: unknown): ToolResult {
  let model: unknown = { value: modelValue };
  if (size(model) > MODEL_LIMITS.textBytes) {
    model = {
      projected: true,
      original_retained: true,
      view: project(model),
      read: "Use deliverables_read or deliverables_read_assessment with the revision, its source_sha256 and a path to page through the full result.",
    };
  }
  const text = canonicalJSON(model);
  if (Buffer.byteLength(text) > MODEL_LIMITS.textBytes) {
    throw new Error(
      "deliverables: model projection exceeded its byte capacity",
    );
  }
  return { output: { content: [{ kind: "text", text }], details: { value } } };
}
