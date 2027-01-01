import type { CallPluginRequest } from "@flame/runtime-client/wire";
import type { JSONNumber } from "@frame/sdk/json";
import type {
  MethodOutputs,
  CommentV1Input,
  ReplyV1Input,
  ReviewV1Input,
  SettleV1Input,
  SuggestionsV1Input,
  ResolveV1Input,
  ThreadsV1Input,
  HistoryV1Input,
  ListV1Input,
  ReadV1Input,
  AssessmentV1Input,
  DownloadV1Input,
  ExportV1Input,
} from "../../../../plugins/deliverables/component/methods.generated";
import { sha256, encodeChunk } from "../../../../plugins/deliverables/component/transfer";
import { encodeTarget } from "../../../../plugins/deliverables/component/targets";
import {
  FORMATS,
  emptyProvenance,
  type DraftOperation,
} from "../../../../plugins/deliverables/contracts/content";
import { LIMITS } from "../../../../plugins/deliverables/contracts/limits";
import { ENGINE_SETTINGS, type Check } from "../../../../plugins/deliverables/contracts/evidence";
import { METHODS } from "../../../../plugins/deliverables/contracts/methods";
import { MIME, ASSET_MIME } from "../../../../plugins/deliverables/contracts/media";
import type {
  DocumentLayout,
  SlideLayout,
  WorkbookLayout,
} from "../../../../plugins/deliverables/contracts/layouts";
import { VISUAL_NOW } from "./agentFixtureFacts";
import { REPORT, REPORT_PAGES } from "./annualReport";
import { VISUAL_DOCUMENTS_BINDING } from "./componentSnapshots";
import { VisualLostReply, visualPluginRefusal } from "./visualRefusal";

type Plain<T> = T extends JSONNumber
  ? number
  : T extends object
    ? { [K in keyof T]: Plain<T[K]> }
    : T;
type Result<M extends keyof typeof METHODS> = Plain<MethodOutputs[(typeof METHODS)[M]]>;
type Document = Result<"read">["document"];
type Revision = Result<"read">["revision"];
type Thread = Result<"comment">;
type Suggestion = Result<"suggestions">["entries"][number];

const refuse = visualPluginRefusal(VISUAL_DOCUMENTS_BINDING);
const newId = () => crypto.randomUUID().replaceAll("-", "").repeat(2);
const ago = (hours: number) => new Date(VISUAL_NOW - hours * 3_600_000).toISOString();
const PROJECT = "project-reports";
const report: Document = {
  id: "a".repeat(64),
  head: "b".repeat(64),
  title: "Annual report 2025",
  format: "pdf",
  project: PROJECT,
  createdAt: ago(3),
};

export const DOCUMENTS: Document[] = [
  report,
  {
    id: "d".repeat(64),
    head: "1".repeat(64),
    title: "Hosting offers 2027.docx",
    format: "docx",
    project: PROJECT,
    createdAt: ago(6),
  },
  {
    id: "e".repeat(64),
    head: "9".repeat(64),
    title: "Outage briefing.pptx",
    format: "pptx",
    project: PROJECT,
    createdAt: ago(36),
  },
  {
    id: "4".repeat(64),
    head: "5".repeat(64),
    title: "Regional revenue and forecast.xlsx",
    format: "xlsx",
    createdAt: ago(72),
  },
];

const dispatchVersions = Array.from({ length: 34 }, (_, i) => String(i + 10).repeat(32));
const dispatch: Document = {
  id: "fa".repeat(32),
  head: dispatchVersions[0]!,
  title: "Dispatch notes.docx",
  format: "docx",
  project: PROJECT,
  createdAt: ago(dispatchVersions.length),
};

function history(doc: Document): Revision[] {
  const previous =
    doc.format === "pptx" ? "2".repeat(64) : doc.format === "docx" ? "3".repeat(64) : undefined;
  function revision(id: string, parent?: string): Revision {
    const size = 84312;
    const filename = doc.format === "pdf" ? doc.title + ".pdf" : doc.title;
    return {
      id,
      documentId: doc.id,
      format: doc.format,
      createdAt: parent ? ago(4) : doc.createdAt,
      author: { origin: "human", invocationId: id },
      operation: parent ? "edit" : "import",
      ...(parent && { parent }),
      sha256: id,
      size,
      provenance: emptyProvenance(),
      native: { id, filename, mime: MIME[doc.format], size, sha256: id },
    };
  }
  if (doc === dispatch) {
    return dispatchVersions.map((id, i) => ({
      ...revision(id, dispatchVersions[i + 1]),
      createdAt: ago(i === 2 ? 2 : i + 1),
    }));
  }
  return [revision(doc.head, previous), ...(previous ? [revision(previous)] : [])];
}

function wordLayout(lines: string[], versions?: string[]) {
  return {
    blocks: lines.map((text, i) => ({
      kind: "paragraph",
      id: "p" + i,
      expect: (versions?.[i] ?? String(i)).padEnd(64, "f"),
      style: i ? "Normal" : "Heading1",
      list: false,
      runs: [{ id: "run" + i, text, bold: i === 0, italic: false, underline: false }],
    })),
  } satisfies DocumentLayout;
}

const earlierOffer = wordLayout(
  [
    "Hosting offers for 2027",
    "Northwind guarantees recovery within five minutes. Both offers keep 14 daily backups.",
    "The price stays fixed until the end of 2026.",
    "The trial lasts 30 days.",
  ],
  ["0", "4", "5", "6"],
);

const layouts = {
  docx: wordLayout([
    "Hosting offers for 2027",
    "Northwind guarantees recovery within five minutes. Both offers keep 35 daily backups.",
    "The price stays fixed until the end of 2027.",
  ]),
  pptx: {
    width: 12192000,
    height: 6858000,
    layouts: [{ id: "title", name: "Title and text" }],
    slides: ["What an outage costs", "Time to recover"].map((text, i) => ({
      id: "slide" + i,
      number: i + 1,
      name: text,
      hidden: false,
      notes: [],
      elements: [
        {
          id: "slide" + i + "#element:1",
          name: "Title",
          kind: "text",
          frame: { x: 840000, y: 640000, width: 10100000, height: 1200000 },
          frameSource: "slide",
          text: [{ id: "slide" + i + "#text:1", text }],
        },
        i
          ? {
              id: "slide1#element:2",
              name: "Note",
              kind: "text",
              frame: { x: 840000, y: 2800000, width: 10100000, height: 1200000 },
              frameSource: "slide",
              text: [{ id: "slide1#text:2", text: "Service restored within five minutes" }],
            }
          : {
              id: "slide0#element:2",
              name: "Downtime costs",
              kind: "chart",
              frame: { x: 840000, y: 2300000, width: 10100000, height: 3760000 },
              frameSource: "slide",
              text: [{ id: "chart-title", text: "€42,000 per hour" }],
              chart: {
                type: "bar",
                workbook: "chart",
                data: {
                  categories: ["15 min", "30 min", "60 min"],
                  series: [{ name: "Cost (€)", values: [10500, 21000, 42000] }],
                },
              },
            },
      ],
    })),
  } satisfies SlideLayout,
  xlsx: {
    sheets: [
      {
        id: "revenue",
        name: "Revenue",
        rows: 4,
        columns: 3,
        frozen: { rows: 1, columns: 0 },
        locked: [],
        cells: [
          ["Region", "2024", "2025"],
          ["Europe", 41.2, 48.9],
          ["North America", 28.5, 27.9],
          ["Asia", 9.8, 14.3],
        ].flatMap((row, i) =>
          row.map((value, j) => {
            const shown =
              typeof value === "string"
                ? { type: "string" as const, value }
                : { type: "number" as const, value };
            return { ref: "ABC".charAt(j) + (i + 1), expect: String(value), shown, input: shown };
          }),
        ),
      },
      {
        id: "forecast",
        name: "Forecast",
        rows: 2,
        columns: 2,
        frozen: { rows: 1, columns: 0 },
        locked: [],
        cells: ["Region", "2026", "Europe", "52.4"].map((value, i) => {
          const shown = { type: "string" as const, value };
          return { ref: ["A1", "B1", "A2", "B2"][i]!, expect: value, shown, input: shown };
        }),
      },
      {
        id: "north-america",
        name: "North America's forecast",
        rows: 120,
        columns: 27,
        frozen: { rows: 0, columns: 0 },
        locked: [],
        cells: [
          {
            ref: "AA120",
            expect: "31.8",
            shown: { type: "number", value: 31.8 },
            input: { type: "number", value: 31.8 },
          },
        ],
      },
    ],
  } satisfies WorkbookLayout,
};

const earlierTitle = "Downtime costs";

function extendBriefing(deck: SlideLayout) {
  const timeline = [
    "Alert received",
    "On-call paged",
    "Incident opened",
    "Writes paused",
    "Rollback started",
    "Queues drained",
    "Traffic shifted",
    "Writes resumed",
    "Orders verified",
    "Backlog cleared",
    "All clear",
    "Report sent",
  ];
  for (const [name, text] of [
    ["Customer impact", "Orders placed during the outage were delayed."],
    ["What changed", "The checkout service started retrying failed orders."],
    ["Warning signs", "Order latency doubled in three minutes."],
    ["Response", "We paused writes and drained the queues."],
    ["Traffic", "We routed traffic to a standby region."],
    ["Recovery", "Every delayed order was delivered."],
    ["Follow-up", "Support followed up with customers the next day."],
    ["Timeline", ""],
    [
      "Internal escalation paths for incidents that affect more than one region",
      "Call the regional lead first.",
    ],
    ["Response", "Publish an update every fifteen minutes."],
    ["", "Questions for the team"],
    ["Next steps", "Repeat the failover drill in April."],
  ] as const) {
    const slide = structuredClone(deck.slides[1]!);
    slide.id = "slide" + deck.slides.length;
    slide.number = deck.slides.length + 1;
    slide.name = name;
    slide.hidden = slide.number === 11;
    slide.elements[0]!.text[0]!.text = name || text;
    slide.elements[1]!.text[0]!.text = text;
    if (!name) slide.elements.pop();
    if (name === "Timeline") {
      slide.elements.splice(1);
      for (const [i, step] of timeline.entries()) {
        slide.elements.push({
          ...structuredClone(slide.elements[0]!),
          name: "Event " + (i + 1),
          frame: {
            x: 840000 + (i % 3) * 3550000,
            y: 2100000 + Math.floor(i / 3) * 1100000,
            width: 3250000,
            height: 940000,
          },
          text: [{ id: "", text: step }],
        });
      }
      slide.elements.push({ id: "", name: "Call tree", kind: "group", text: [] });
    }
    slide.elements.forEach((element, i) => {
      element.id = slide.id + "#element:" + (i + 1);
      if (element.text.length) element.text[0]!.id = slide.id + "#text:" + (i + 1);
    });
    deck.slides.push(slide);
  }
}

const FORMULA_ERRORS = [
  { sheet: "revenue", column: "C", row: 3, formula: "=B3/0" },
  { sheet: "forecast", column: "B", row: 63, formula: "=Revenue!C3" },
];

function documentLayout(doc: Document, revision: Revision, state: VisualDocumentState | undefined) {
  if (doc.format === "pdf") return;
  if (state === "checks" && doc.format === "xlsx") {
    const workbook: WorkbookLayout = structuredClone(layouts.xlsx);
    const forecast = workbook.sheets.find((entry) => entry.id === "north-america")!;
    for (let week = 1; week <= 101; week++) {
      for (const column of week <= 100 ? ["A", "B"] : ["A"]) {
        const input = { type: "number" as const, value: column === "A" ? week : 20 + week / 10 };
        forecast.cells.push({
          ref: column + week,
          input,
          expect: String(input.value),
          shown: input,
        });
      }
    }
    for (const { sheet, column, row, formula } of FORMULA_ERRORS) {
      const target = workbook.sheets.find((entry) => entry.id === sheet)!;
      const ref = column + row;
      const input = { type: "formula" as const, value: formula };
      target.rows = Math.max(target.rows, row);
      target.cells = target.cells.filter((cell) => cell.ref !== ref);
      target.cells.push({
        ref,
        input,
        expect: JSON.stringify(input),
        shown: { type: "error", value: "#DIV/0!" },
      });
    }
    return workbook;
  }
  if (doc === dispatch) {
    const last = "Send tracking details by email.";
    const i = dispatchVersions.indexOf(revision.id);
    if (i === 0) return wordLayout(["Delivery window", "Orders close at noon.", last]);
    if (i === 1) {
      return wordLayout(["Shipping schedule", "Freeze the list at 9 am.", last], ["3", "4", "2"]);
    }
    return wordLayout(
      ["Shipping schedule", `Pack ${60 - i} orders.`, "Check the loading bay.", last],
      ["3", revision.id, "5", "2"],
    );
  }
  if (doc.format === "docx" && revision.id !== doc.head) return earlierOffer;
  if (doc.format !== "pptx") return layouts[doc.format];
  const deck: SlideLayout = structuredClone(layouts.pptx);
  if (state === "slides") extendBriefing(deck);
  if (revision.id !== doc.head) {
    const first = deck.slides[0]!;
    first.name = earlierTitle;
    first.elements[0]!.text[0]!.text = earlierTitle;
  }
  return deck;
}

function proposedEdits(drafts: boolean): Suggestion[] {
  const word = DOCUMENTS[1]!;
  const slides = DOCUMENTS[2]!;
  const earlier = history(slides)[1]!.id;
  const sheet = DOCUMENTS[3]!;
  const chart = layouts.pptx.slides[0]!.elements[1]!;
  const offer = (
    key: string,
    doc: Document,
    note: string,
    operations: DraftOperation<"docx" | "xlsx" | "pptx">[],
    revision = doc.head,
  ) => ({
    id: key.repeat(64),
    documentId: doc.id,
    revision,
    note,
    operationsJSON: JSON.stringify({ operations }),
    author: { origin: "model" as const, invocationId: "editor" },
    createdAt: ago(revision === doc.head ? 1 : 6),
    status: "pending" as const,
  });
  if (drafts) {
    return [
      offer(
        "f",
        word,
        "Update the offer and extend the trial.",
        [
          "2027 hosting plans",
          "Northwind guarantees recovery within five minutes. Both offers keep 90 daily backups.",
          "The price stays fixed until the end of 2027.",
          "The trial lasts 60 days.",
        ].map((text, index) => {
          const run = earlierOffer.blocks[index]!.runs[0]!;
          return { type: "replaceText", id: run.id, expect: run.text, text };
        }),
        history(word)[1]!.id,
      ),
    ];
  }
  return [
    offer(
      "f",
      word,
      "Update the backup policy and extend the price guarantee.",
      [
        "2027 hosting plans",
        "Northwind guarantees recovery within five minutes. Both offers keep 90 daily backups.",
        "The price stays fixed until the end of 2028.",
      ].map((text, index) => {
        const run = layouts.docx.blocks[index]!.runs[0]!;
        return { type: "replaceText", id: run.id, expect: run.text, text };
      }),
    ),
    offer("3", sheet, "Correct the baseline and use a 7% growth forecast.", [
      { type: "setCell", id: "revenue!B2", expect: "41.2", value: { type: "number", value: 43.7 } },
      {
        type: "setCell",
        id: "revenue!C2",
        expect: "48.9",
        value: { type: "formula", value: "=B2*1.07" },
      },
    ]),
    offer("7", slides, "Include the support fees in the cost of downtime.", [
      {
        type: "setChartData",
        id: chart.id,
        expect: chart.chart!.data,
        data: {
          categories: chart.chart!.data.categories,
          series: [{ name: "Cost (€)", values: [10500, 21000, 46200] }],
        },
      },
      {
        type: "replaceText",
        id: "chart-title",
        expect: "€42,000 per hour",
        text: "€46,200 per hour",
      },
    ]),
    offer(
      "6",
      slides,
      "Shorten the recovery target.",
      [
        {
          type: "replaceText",
          id: "slide1#text:2",
          expect: "Service restored within five minutes",
          text: "Service restored within three minutes",
        },
      ],
      earlier,
    ),
    {
      ...offer(
        "0",
        slides,
        "Clarify the opening slide.",
        [
          {
            type: "replaceText",
            id: "slide0#text:1",
            expect: earlierTitle,
            text: layouts.pptx.slides[0]!.name,
          },
        ],
        earlier,
      ),
      status: "adopted",
      chosen: [0],
      settledAt: ago(5),
      publication: { revision: slides.head, choices: [0] },
    },
  ];
}

async function renderPage(
  text: string,
  index: number,
  damaged: boolean,
  reportPage = true,
): Promise<Result<"download">> {
  const canvas = document.createElement("canvas");
  canvas.width = 960;
  canvas.height = 680;
  const context = canvas.getContext("2d")!;
  context.fillStyle = "#fff";
  context.fillRect(0, 0, 960, 680);
  context.fillStyle = "#216452";
  context.font = "600 19px system-ui";
  context.fillText(reportPage ? "NORTHWIND     /     2025" : "NORTHWIND     /     2027", 60, 70);
  context.fillText(String(index + 1).padStart(2, "0"), 866, 70);
  const [heading, ...body] = text.split("\n");
  context.fillStyle = "#152925";
  context.font = "bold 44px Georgia";
  context.fillText(heading || "Our offices", 60, 169);
  context.font = "18px monospace";
  body.forEach((line, i) => context.fillText(line, 60, 204 + 30 * i, 840));
  if (reportPage) {
    const amounts = [41.2, 48.9, 28.5, 27.9, 9.8, 14.3];
    amounts.forEach((n, i) => {
      context.fillStyle = i % 2 ? "#216452" : "#b2d5c7";
      context.fillRect(60 + Math.floor(i / 2) * 285 + 104 * (i % 2), 590 - 3 * n, 97, 3 * n);
    });
    context.font = "18px system-ui";
    ["Europe", "North America", "Asia"].forEach((label, i) =>
      context.fillText(label, 60 + i * 285, 625),
    );
  }
  const blob = await new Promise<Blob>((resolve, reject) =>
    canvas.toBlob((value) => (value ? resolve(value) : reject(new Error("No document page")))),
  );
  const bytes = new Uint8Array(await (damaged ? blob.slice(0, 8) : blob).arrayBuffer());
  const id = await sha256(bytes);
  return {
    asset: {
      id,
      filename: "page-" + (index + 1) + ".png",
      sha256: id,
      mime: ASSET_MIME.png,
      size: bytes.length,
    },
    base64: encodeChunk(bytes),
    offset: 0,
    next: bytes.length,
    done: true,
  };
}

const DOCUMENT_STATES = [
  "exports",
  "empty",
  "unread",
  "lost",
  "conflict",
  "suggestions",
  "drafts",
  "versions",
  "reviews",
  "checks",
  "slides",
  "setup",
  "page-failed",
  "linked",
] as const;
export type VisualDocumentState = (typeof DOCUMENT_STATES)[number];
export const isVisualDocumentState = (value: string | null): value is VisualDocumentState =>
  DOCUMENT_STATES.includes(value as VisualDocumentState);

type ReviewHeader = Extract<Result<"read">["assessments"][number], { kind: "review" }>;
const RENDERS = ["c".repeat(64), "8".repeat(64)];
const SCAN_CHECKS: Check[] = [
  {
    code: "rendered_pages",
    severity: "info",
    message: "Poppler produced 12 page previews from the actual rendered PDF.",
  },
  ...[2, 3, 4, 7, 8].map((page): Check => ({
    code: "ocr_text",
    location: "page:" + page,
    severity: "info",
    message: "OCR text requires verification against this page image.",
  })),
  {
    code: "ocr_failed",
    location: "page:10",
    severity: "error",
    message: "The recognition process could not read the image.",
  },
];
function inspectionChecks(format: Document["format"]): Check[] {
  if (format === "pdf") {
    return [
      { code: "visual_review_required", severity: "warning", message: "Check the page layout." },
    ];
  }
  const checks: Check[] = [
    { code: "package_admitted", severity: "info", message: "File structure accepted." },
    { code: "layout_unverified", severity: "warning", message: "Check the layout in a preview." },
  ];
  if (format === "xlsx") {
    for (const { sheet, column, row } of FORMULA_ERRORS) {
      checks.push({
        code: "formula_error",
        severity: "error",
        location: sheet + "!" + column + row,
        message: "Spreadsheet error: #DIV/0!",
      });
    }
  }
  return checks;
}
const OFFICE_PREVIEWS = ["6".repeat(64), "6".repeat(8) + "7".repeat(56)];
const OFFER_TEXT = layouts.docx.blocks.map(({ runs }) => runs[0]!.text).join("\n");

async function exportFile(filename: string, mime: string, source: string) {
  const bytes = new TextEncoder().encode(source);
  const id = await sha256(bytes);
  return { asset: { id, filename, mime, size: bytes.length, sha256: id }, bytes };
}

const offerPDF = (id: string) =>
  exportFile("Hosting offers 2027.pdf", ASSET_MIME.pdf, [id, OFFER_TEXT].join("\n"));
export const REPORT_TARGET = encodeTarget({
  document: report.id,
  revision: report.head,
  render: { id: RENDERS[1]!, page: 4 },
});

function reviewed(
  renderId: string,
  pages: number[],
  verdict: ReviewV1Input["verdict"],
  notes: string,
  origin: "human" | "model" = "human",
  age = 0,
) {
  const header: ReviewHeader = {
    id: newId(),
    revision: report.head,
    sourceSha256: report.head,
    createdAt: ago(age),
    kind: "review",
    assets: [],
    review: { renderId, pages, verdict, reviewer: { origin, invocationId: "preview" } },
  };
  const { review, ...base } = header;
  const assessment = {
    ...base,
    reportJSON: JSON.stringify({
      sourceRevision: header.revision,
      sourceSha256: header.sourceSha256,
      ...review,
      notes,
    }),
  } satisfies Result<"review">;
  return { header, assessment };
}

export class VisualDocuments {
  #suggestions: Suggestion[] = [];
  #reviews: ReturnType<typeof reviewed>[] = [];
  #pages?: Promise<Result<"download">[]>;
  #offerPage?: Promise<Result<"download">>;
  #exports = new Map<string, Awaited<ReturnType<typeof exportFile>>>();
  #interrupted = false;
  #threads: Thread[] = [
    {
      id: "6".repeat(64),
      documentId: report.id,
      anchor: { revision: report.head },
      status: "open",
      version: 1,
      createdAt: ago(2),
      updatedAt: ago(2),
      messages: [
        {
          id: "7".repeat(64),
          author: { origin: "human", invocationId: "review" },
          body: "Can we separate new customers from renewals on page 5?",
          createdAt: ago(2),
        },
      ],
    },
  ];

  constructor(
    private state: VisualDocumentState | undefined,
    private readonly changed: () => void,
  ) {
    if (state === "suggestions" || state === "lost" || state === "conflict" || state === "drafts") {
      this.#suggestions = proposedEdits(state === "drafts");
    }
    if (state === "reviews") {
      this.#reviews = [
        reviewed(
          RENDERS[0]!,
          [1, 2, 5, 6],
          "changes_requested",
          "The chart needs a legend for 2024 and 2025.",
          "human",
          0.2,
        ),
        reviewed(
          RENDERS[0]!,
          [2, 3, 4],
          "accepted",
          "The totals agree with the source workbook.",
          "model",
          0.3,
        ),
        reviewed(
          RENDERS[1]!,
          [4, 5, 6],
          "accepted",
          "The two years are clearly separated in the earlier preview.",
          "human",
          1.5,
        ),
      ];
    }
  }

  #record(thread: Thread) {
    if (thread.version === 1) {
      this.#threads.unshift(thread);
    } else {
      this.#threads = this.#threads.map((entry) => (entry.id === thread.id ? thread : entry));
    }
    return this.#confirm(thread);
  }

  #confirm(output: Thread | Result<"review"> | Result<"settle"> | Result<"export">) {
    this.changed();
    if (this.state === "lost") {
      this.state = undefined;
      throw new VisualLostReply({ output });
    }
    return output;
  }

  async call({ operation, input }: CallPluginRequest): Promise<unknown> {
    const documents = this.state === "versions" ? [dispatch, ...DOCUMENTS] : DOCUMENTS;
    switch (operation) {
      case METHODS.catalog:
        return {
          formatsJSON: JSON.stringify({
            formats: FORMATS.map((format) => ({ format, editSchemaJSON: "{}", limitations: [] })),
          }),
          enginesJSON: JSON.stringify({
            platform: "darwin",
            configured: this.state !== "setup" && this.state !== "checks",
            configuration:
              this.state === "checks"
                ? {
                    [ENGINE_SETTINGS.pdfinfo]: "/tools/pdfinfo",
                    [ENGINE_SETTINGS.pdftoppm]: "/tools/pdftoppm",
                  }
                : {},
            limitations: [],
          }),
          limitsJSON: "{}",
        } satisfies Result<"catalog">;
      case METHODS.list: {
        if (this.state === "linked") {
          this.state = undefined;
          await new Promise((resolve) => setTimeout(resolve, 1200));
        }
        if (this.state === "unread") {
          return refuse("unavailable", "The document library is unavailable.", operation);
        }
        const { project } = input as ListV1Input;
        return {
          entries:
            this.state === "empty"
              ? []
              : documents
                  .filter((doc) => !project || doc.project === project)
                  .map((doc) => ({
                    ...doc,
                    openThreads: this.#threads.filter(
                      (thread) => thread.documentId === doc.id && thread.status === "open",
                    ).length,
                    pendingSuggestions: this.#suggestions.filter(
                      (item) => item.documentId === doc.id && item.status === "pending",
                    ).length,
                  })),
        } satisfies Result<"list">;
      }
      case METHODS.uploads:
        return [];
      case METHODS.download: {
        const { assetId, offset } = input as DownloadV1Input;
        const file = this.#exports.get(assetId);
        if (file) {
          const { asset, bytes } = file;
          const start = Number(offset);
          const bundle = this.state === "exports" && asset.mime === ASSET_MIME.zip;
          if (bundle && !this.#interrupted) {
            this.#interrupted = true;
            return refuse("unavailable", "The download was interrupted.", operation);
          }
          if (bundle && start) await new Promise((resolve) => setTimeout(resolve, 4000));
          const next = bundle && !start ? Math.floor(bytes.length / 2) : bytes.length;
          return {
            asset,
            offset: start,
            next,
            base64: encodeChunk(bytes.slice(start, next)),
            done: next === bytes.length,
          } satisfies Result<"download">;
        }
        const offer = await this.#offerPage;
        const page =
          offer?.asset.id === assetId
            ? offer
            : (await this.#pages)?.find(({ asset }) => asset.id === assetId);
        if (!page || Number(offset) !== 0) {
          return refuse("not_found", "This asset is unavailable.", operation);
        }
        if (this.state === "page-failed" && page.asset.filename === "page-2.png") {
          this.state = undefined;
          return refuse("unavailable", "This preview is temporarily unavailable.", operation);
        }
        return page;
      }
    }
    if (!input || typeof input !== "object" || !("id" in input)) {
      return refuse(
        "unavailable",
        "This action is not recorded in the document fixture.",
        operation,
      );
    }
    const { id, revision: version } = input as ReadV1Input;
    const doc = documents.find((item) => item.id === id);
    if (!doc || this.state === "empty") {
      return refuse("not_found", "Document not found.", operation);
    }
    const revisions = history(doc);
    const revision = revisions.find((entry) => entry.id === (version ?? doc.head));
    if (!revision) return refuse("not_found", "Revision not found.", operation);
    if (
      (this.state === "setup" || (this.state === "checks" && doc.format !== "pdf")) &&
      (operation === METHODS.render || operation === METHODS.recalculate)
    ) {
      if (doc.format === "pdf") await new Promise((resolve) => setTimeout(resolve, 1500));
      const tool = doc.format === "pdf" ? ENGINE_SETTINGS.pdfinfo : ENGINE_SETTINGS.office;
      return refuse("engine_not_configured", `${tool} is required for this operation.`, operation);
    }
    switch (operation) {
      case METHODS.history: {
        const { before, limit } = input as HistoryV1Input;
        const start = Number(before ?? 0);
        const end = start + Number(limit);
        return {
          entries: revisions.slice(start, end),
          ...(end < revisions.length && { next: String(end).padStart(16, "0") }),
        } satisfies Result<"history">;
      }
      case METHODS.threads: {
        const { status, limit, before } = input as ThreadsV1Input;
        const matching = this.#threads.filter(
          (thread) => thread.documentId === id && (!status || thread.status === status),
        );
        const start = Number(before ?? 0);
        const end = start + Number(limit);
        return {
          entries: matching.slice(start, end),
          ...(end < matching.length && { next: String(end) }),
        } satisfies Result<"threads">;
      }
      case METHODS.comment: {
        const { body, id: documentId, ...anchor } = input as CommentV1Input;
        return this.#record({
          id: newId(),
          documentId,
          anchor,
          status: "open",
          version: 1,
          createdAt: ago(0),
          updatedAt: ago(0),
          messages: [
            {
              id: newId(),
              body,
              createdAt: ago(0),
              author: { origin: "human", invocationId: "review" },
            },
          ],
        });
      }
      case METHODS.reply:
      case METHODS.resolve:
      case METHODS.reopen: {
        const target = input as ReplyV1Input | ResolveV1Input;
        const thread = this.#threads.find(
          (entry) => entry.id === target.thread && entry.documentId === id,
        );
        if (!thread) return refuse("thread_not_found", "Thread not found.", operation);
        const next = { ...thread, version: thread.version + 1, updatedAt: ago(0) };
        if ("body" in target) {
          if (thread.messages.length >= LIMITS.threadMessages) {
            return refuse("thread_capacity", "Thread is full.", operation);
          }
          return this.#record({
            ...next,
            messages: [
              ...thread.messages,
              {
                id: newId(),
                body: target.body,
                createdAt: ago(0),
                author: { origin: "human", invocationId: "review" },
                ...(target.revision && { revision: target.revision }),
              },
            ],
          });
        }
        if (this.state === "conflict") {
          this.state = undefined;
          this.#record({
            ...next,
            messages: [
              ...thread.messages,
              {
                id: newId(),
                body: "The split is ready for review in the updated report.",
                author: { origin: "model", invocationId: "report" },
                createdAt: ago(0),
                revision: doc.head,
              },
            ],
          });
          return refuse("thread_conflict", "A reply arrived during review.", operation);
        }
        if (Number(target.expectedVersion) !== thread.version) {
          return refuse("thread_conflict", "Thread changed.", operation);
        }
        return this.#record({
          ...next,
          status: operation === METHODS.resolve ? "resolved" : "open",
        });
      }
      case METHODS.suggestions: {
        const { status, limit } = input as SuggestionsV1Input;
        return {
          entries: this.#suggestions
            .filter((item) => item.documentId === id && (!status || status === item.status))
            .slice(0, Number(limit)),
        } satisfies Result<"suggestions">;
      }
      case METHODS.settle: {
        const target = input as SettleV1Input;
        const index = this.#suggestions.findIndex(
          (item) => item.documentId === id && item.id === target.suggestion,
        );
        const item = this.#suggestions[index];
        if (!item || item.status !== "pending") {
          return refuse("suggestion_state", "This suggestion is no longer pending.", operation);
        }
        const settledAt = ago(0);
        if (this.state === "conflict") {
          this.state = undefined;
          this.#suggestions[index] = { ...item, status: "dismissed", chosen: [], settledAt };
          this.changed();
          return refuse("suggestion_state", "This suggestion was already dismissed.", operation);
        }
        const chosen = target.chosen.map(Number);
        const count = JSON.parse(item.operationsJSON).operations.length;
        if (
          (target.outcome === "adopted") !== chosen.length > 0 ||
          chosen.some((choice, i) => choice >= count || choice <= (chosen[i - 1] ?? -1))
        ) {
          return refuse("invalid_suggestion", "Choose edits in the original order.", operation);
        }
        const settled = { ...item, status: target.outcome, chosen, settledAt };
        this.#suggestions[index] = settled;
        return this.#confirm(settled);
      }
      case METHODS.blocks:
      case METHODS.slides:
      case METHODS.sheets:
        if (doc === dispatch && revision.id === dispatchVersions[2]) {
          await new Promise((resolve) => setTimeout(resolve, 1600));
        }
        if (doc.format !== "pdf") {
          return {
            document: doc,
            revision: revision.id,
            sourceSha256: revision.sha256,
            layoutJSON: JSON.stringify(documentLayout(doc, revision, this.state)),
          } satisfies Result<"blocks">;
        }
        break;
      case METHODS.review: {
        const { renderId, pages, verdict, notes } = input as ReviewV1Input;
        if (doc !== report || !RENDERS.includes(renderId)) {
          return refuse("render_not_found", "Preview not found.", operation);
        }
        const selected = pages.map(Number);
        if (
          !selected.length ||
          new Set(selected).size !== selected.length ||
          selected.some((n) => n < 1 || n > REPORT_PAGES.length)
        ) {
          return refuse("invalid_review", "Choose pages from this preview.", operation);
        }
        const record = reviewed(renderId, selected, verdict, notes);
        this.#reviews.push(record);
        return this.#confirm(record.assessment);
      }
      case METHODS.export: {
        const { kind, renderId, sheetPart } = input as ExportV1Input;
        const sheet = layouts.xlsx.sheets.find(({ id }) => id === sheetPart);
        if (kind === "csv" && !sheet) {
          return refuse("invalid_csv_source", "Select a worksheet.", operation);
        }
        const title = doc.title.replace(/\.(docx|pptx|xlsx)$/i, "");
        const source = JSON.stringify({ id, revision: revision.id, renderId, sheetPart, kind });
        const file =
          kind === "pdf" && renderId
            ? await offerPDF(renderId)
            : kind === "bundle"
              ? await exportFile(title + ".zip", ASSET_MIME.zip, source)
              : kind === "csv" && sheet
                ? await exportFile(sheet.name + ".csv", ASSET_MIME.csv, source)
                : await exportFile(revision.native.filename, revision.native.mime, source);
        this.#exports.set(file.asset.id, file);
        return this.#confirm(file.asset);
      }
      case METHODS.read:
      case METHODS.assessment: {
        const offer = this.state === "exports" && doc === DOCUMENTS[1] && revision.id === doc.head;
        const reportPreview = doc === report && this.state !== "setup";
        const pages = reportPreview
          ? await (this.#pages ??= Promise.all(
              REPORT_PAGES.map((text, i) =>
                renderPage(text, i, this.state === "page-failed" && i === 2),
              ),
            ))
          : offer
            ? [await (this.#offerPage ??= renderPage(OFFER_TEXT, 0, false, false))]
            : [];
        const previews = reportPreview ? RENDERS : offer ? OFFICE_PREVIEWS : [];
        const assessments = await Promise.all(
          previews.map(async (id, i) => ({
            id,
            revision: revision.id,
            sourceSha256: revision.sha256,
            kind: "render" as const,
            createdAt: offer ? new Date(VISUAL_NOW - 500 - i).toISOString() : ago(i + 1),
            assets: [
              ...(offer ? [(await offerPDF(id)).asset] : []),
              ...pages.map((page) => page.asset),
            ],
          })),
        );
        if (operation === METHODS.read) {
          return {
            document: doc,
            revision,
            assessments: [
              ...assessments,
              ...this.#reviews
                .map(({ header }) => header)
                .filter((review) => review.revision === revision.id),
            ].sort((a, b) => a.createdAt.localeCompare(b.createdAt)),
            inspectionJSON: JSON.stringify({
              format: doc.format,
              items:
                doc.format === "xlsx"
                  ? layouts.xlsx.sheets.map(({ id, name }) => ({ kind: "sheet", id, text: name }))
                  : [],
              facts: {},
              checks: this.state === "checks" ? inspectionChecks(doc.format) : [],
              truncated: false,
            }),
          } satisfies Result<"read">;
        }
        const { assessmentId } = input as AssessmentV1Input;
        const record = this.#reviews.find(
          ({ header }) => header.id === assessmentId && header.revision === revision.id,
        );
        if (record) return record.assessment;
        const assessment = assessments.find((entry) => entry.id === assessmentId);
        if (!assessment) return refuse("not_found", "Preview not found.", operation);
        return {
          ...assessment,
          reportJSON: JSON.stringify({
            sourceRevision: revision.id,
            sourceSha256: revision.sha256,
            pdfSha256:
              assessment.assets.find(({ mime }) => mime === ASSET_MIME.pdf)?.sha256 ??
              revision.sha256,
            platform: "darwin",
            engines: [],
            checks:
              this.state === "checks" && assessment.id === RENDERS[0]
                ? SCAN_CHECKS
                : this.state === "reviews" && assessment.id === RENDERS[1]
                  ? [
                      {
                        location: "page:4",
                        severity: "warning",
                        code: "ocr_unavailable",
                        message: "This page has no embedded text. OCR was unavailable.",
                      },
                    ]
                  : [],
            fontStatus: "unverified",
            extractedText: offer ? OFFER_TEXT : REPORT,
            pages: pages.map(({ asset }, index) => ({
              number: index + 1,
              assetId: asset.id,
              sha256: asset.sha256,
            })),
          }),
        } satisfies Result<"assessment">;
      }
    }
    return refuse("unavailable", "This action is not recorded in the document fixture.", operation);
  }
}
