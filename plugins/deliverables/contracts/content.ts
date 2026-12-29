import { z } from "zod/v4";
import { parseJSON, projectNumbers } from "@frame/sdk/json";
import { readInstalledViewReference } from "@flame/component-sdk/view-reference";
import { FIELD_LIMITS, LIMITS } from "./limits";
import { checkSchema } from "./evidence";

export const contentLimits = {
  fileBytes: LIMITS.fileBytes,
  expandedBytes: 128 * 1024 * 1024,
  packageParts: 10_000,
  xmlBytes: 16 * 1024 * 1024,
  structureNodes: 250_000,
  nestingDepth: 128,
  imageDimension: 16384,
  imagePixels: 40_000_000,
  jsonBytes: LIMITS.inputBytes,
  cells: 50_000,
  authoredRows: 100_000,
  authoredColumns: 1024,
  editOperations: 1000,
  items: 1000,
  itemText: 4096,
  inspectionBytes: LIMITS.reportBytes,
} as const;

export const provenance = z.strictObject({
  sources: z
    .array(
      z.strictObject({
        title: z.string().min(1).max(FIELD_LIMITS.sourceTitle),
        uri: z.string().max(FIELD_LIMITS.uri),
        note: z.string().max(FIELD_LIMITS.note),
      }),
    )
    .max(LIMITS.provenanceSources),
  assumptions: z.array(z.string().min(1).max(FIELD_LIMITS.note)).max(64),
  units: z.string().max(FIELD_LIMITS.units),
  reproduction: z.string().max(FIELD_LIMITS.reproduction),
});

export const emptyProvenance = (): z.infer<typeof provenance> => ({
  sources: [],
  assumptions: [],
  units: "",
  reproduction: "",
});

export const formatSchema = z.enum(["docx", "xlsx", "pptx", "pdf"]);
export const FORMATS = formatSchema.options;
export type Format = z.infer<typeof formatSchema>;
export const officeFormatSchema = formatSchema.exclude(["pdf"]);
export const OFFICE_FORMATS = officeFormatSchema.options;
export type OfficeFormat = z.infer<typeof officeFormatSchema>;
// Each format owner reports its document through these item kinds.
const inspectionItemKindSchema = z.enum([
  "text",
  "slide",
  "page",
  "field",
  "sheet",
  "cell",
]);
export type InspectionItemKind = z.infer<typeof inspectionItemKindSchema>;
export const inspectionSchema = z.strictObject({
  format: formatSchema,
  title: z.string().max(256).optional(),
  items: z
    .array(
      z.strictObject({
        id: z.string(),
        kind: inspectionItemKindSchema,
        text: z.string().max(contentLimits.itemText),
      }),
    )
    .max(contentLimits.items),
  facts: z.record(z.string(), z.union([z.string(), z.number(), z.boolean()])),
  checks: z.array(checkSchema),
  truncated: z.boolean(),
});
export type Inspection = z.infer<typeof inspectionSchema>;
export const formatCatalogSchema = z.strictObject({
  formats: z.array(
    z.strictObject({
      format: formatSchema,
      createSchemaJSON: z.string().optional(),
      editSchemaJSON: z.string(),
      exampleJSON: z.string().optional(),
      limitations: z.array(z.string()),
    }),
  ),
});
export type FormatCatalog = z.infer<typeof formatCatalogSchema>;

const text = z.string().max(100_000);
const shortText = z.string().max(4096);
const color = z.string().regex(/^[0-9a-fA-F]{6}$/u);
const positive = z.number().finite().positive();
const LINK_LENGTH = 2048;

export function isPassiveHyperlink(value: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(value);
  } catch {
    return false;
  }
  if (parsed.username || parsed.password) return false;
  if (["https:", "http:", "mailto:"].includes(parsed.protocol)) return true;
  return readInstalledViewReference(parsed) !== undefined;
}
const url = z
  .string()
  .max(LINK_LENGTH)
  .refine(
    isPassiveHyperlink,
    "expected a passive web, email or Flame view link",
  );

const imageSchema = z.strictObject({
  mime: z.enum(["image/png", "image/jpeg"]),
  base64: z.string().max(12 * 1024 * 1024),
  alt: shortText,
});
export type AuthoredImage = z.infer<typeof imageSchema>;

const runSchema = z.strictObject({
  text,
  bold: z.boolean().optional(),
  italic: z.boolean().optional(),
  underline: z.boolean().optional(),
  color: color.optional(),
  size: positive.max(144).optional(),
  url: url.optional(),
});
const paragraphSchema = z.strictObject({
  type: z.literal("paragraph"),
  runs: z.array(runSchema).min(1).max(1000),
  heading: z.number().int().min(1).max(6).optional(),
  alignment: z.enum(["left", "center", "right", "justify"]).optional(),
  bullet: z.boolean().optional(),
  keepNext: z.boolean().optional(),
});
const docBlockSchema = z.discriminatedUnion("type", [
  paragraphSchema,
  z.strictObject({
    type: z.literal("table"),
    headers: z.array(shortText).min(1).max(32),
    rows: z.array(z.array(shortText).max(32)).max(2000),
  }),
  z.strictObject({
    type: z.literal("image"),
    image: imageSchema,
    width: positive.max(1500),
    height: positive.max(1500),
    caption: shortText.optional(),
  }),
  z.strictObject({ type: z.literal("pageBreak") }),
]);
export const documentContentSchema = z.strictObject({
  title: z.string().min(1).max(256),
  author: z.string().max(256).optional(),
  language: z.string().max(32).optional(),
  font: z.string().min(1).max(100).optional(),
  fontSize: positive.max(72).optional(),
  accent: color.optional(),
  header: shortText.optional(),
  footer: shortText.optional(),
  pageNumbers: z.boolean().optional(),
  landscape: z.boolean().optional(),
  blocks: z.array(docBlockSchema).min(1).max(2000),
  references: z
    .array(
      z.strictObject({
        id: z.string().min(1).max(64),
        title: shortText,
        url: url.optional(),
        accessed: z.string().max(64).optional(),
      }),
    )
    .max(1000)
    .optional(),
});
export type DocumentContent = z.infer<typeof documentContentSchema>;

export const cellValueSchema = z.discriminatedUnion("type", [
  z.strictObject({ type: z.literal("string"), value: shortText }),
  z.strictObject({ type: z.literal("number"), value: z.number().finite() }),
  z.strictObject({ type: z.literal("boolean"), value: z.boolean() }),
  z.strictObject({
    type: z.literal("formula"),
    value: z.string().min(2).max(8192).startsWith("="),
  }),
  z.strictObject({ type: z.literal("blank") }),
]);
export const CELL_VALUE_TYPES = cellValueSchema.options.map(
  (option) => option.shape.type.value,
);
export type CellValue = z.infer<typeof cellValueSchema>;
export const cellAddressSchema = z
  .string()
  .regex(/^[A-Z]{1,3}[1-9][0-9]{0,6}$/u);
export const cellRangeSchema = z
  .string()
  .regex(/^[A-Z]{1,3}[1-9][0-9]{0,6}:[A-Z]{1,3}[1-9][0-9]{0,6}$/u);
const cellStyleSchema = z.strictObject({
  bold: z.boolean().optional(),
  italic: z.boolean().optional(),
  fontSize: positive.max(144).optional(),
  color: color.optional(),
  fill: color.optional(),
  numberFormat: z.string().max(256).optional(),
  horizontal: z.enum(["left", "center", "right"]).optional(),
  wrap: z.boolean().optional(),
  border: z.boolean().optional(),
});
const workbookChartSchema = z.strictObject({
  type: z.enum(["bar", "line", "pie"]),
  title: shortText,
  categories: cellRangeSchema,
  series: z
    .array(
      z.strictObject({
        name: shortText,
        values: cellRangeSchema,
        color: color.optional(),
      }),
    )
    .min(1)
    .max(20),
  anchor: cellAddressSchema,
  width: positive.max(2000).optional(),
  height: positive.max(2000).optional(),
});
export type WorkbookChart = z.infer<typeof workbookChartSchema>;
const worksheetNameLimit = `Worksheet names must fit in ${FIELD_LIMITS.sheetNameCodeUnits} UTF-16 code units.`;
export const workbookContentSchema = z.strictObject({
  title: z.string().min(1).max(256),
  author: z.string().max(256).optional(),
  sheets: z
    .array(
      z.strictObject({
        name: z
          .string()
          .min(1)
          .regex(/^[^\\/*?:[\]]+$/u)
          .refine(
            (name) => name.length <= FIELD_LIMITS.sheetNameCodeUnits,
            worksheetNameLimit,
          )
          .meta({
            maxLength: FIELD_LIMITS.sheetNameCodeUnits,
            description: worksheetNameLimit,
          }),
        cells: z
          .array(
            z.strictObject({
              address: cellAddressSchema,
              value: cellValueSchema,
              style: cellStyleSchema.optional(),
              note: shortText.optional(),
            }),
          )
          .max(contentLimits.cells),
        columns: z
          .array(
            z.strictObject({
              column: z.number().int().min(1).max(16384),
              width: positive.max(255),
            }),
          )
          .max(256)
          .optional(),
        freezeRows: z.number().int().min(0).max(1000).optional(),
        freezeColumns: z.number().int().min(0).max(100).optional(),
        autoFilter: cellRangeSchema.optional(),
        merges: z.array(cellRangeSchema).max(1000).optional(),
        tables: z
          .array(
            z.strictObject({
              name: z.string().regex(/^[A-Za-z_][A-Za-z0-9_]{0,63}$/u),
              range: cellRangeSchema,
            }),
          )
          .max(100)
          .optional(),
        charts: z.array(workbookChartSchema).max(50).optional(),
        landscape: z.boolean().optional(),
      }),
    )
    .min(1)
    .max(50),
});
export type WorkbookContent = z.infer<typeof workbookContentSchema>;

const position = {
  x: z.number().min(0).max(40),
  y: z.number().min(0).max(40),
  width: positive.max(40),
  height: positive.max(40),
};
const slideElementSchema = z.discriminatedUnion("type", [
  z.strictObject({
    type: z.literal("text"),
    ...position,
    text,
    fontSize: positive.max(144).optional(),
    bold: z.boolean().optional(),
    italic: z.boolean().optional(),
    color: color.optional(),
    align: z.enum(["left", "center", "right"]).optional(),
    bullet: z.boolean().optional(),
    url: url.optional(),
  }),
  z.strictObject({
    type: z.literal("shape"),
    ...position,
    shape: z.enum([
      "rect",
      "roundRect",
      "ellipse",
      "line",
      "chevron",
      "triangle",
    ]),
    fill: color.optional(),
    line: color.optional(),
  }),
  z.strictObject({ type: z.literal("image"), ...position, image: imageSchema }),
  z.strictObject({
    type: z.literal("table"),
    ...position,
    rows: z.array(z.array(shortText).min(1).max(20)).min(1).max(100),
    fontSize: positive.max(72).optional(),
    header: z.boolean().optional(),
  }),
  z.strictObject({
    type: z.literal("chart"),
    ...position,
    chart: z.enum(["bar", "line", "pie", "doughnut", "area"]),
    title: shortText.optional(),
    series: z
      .array(
        z.strictObject({
          name: shortText,
          labels: z.array(shortText).min(1).max(1000),
          values: z.array(z.number().finite()).min(1).max(1000),
        }),
      )
      .min(1)
      .max(20),
  }),
  // A scatter chart's x coordinates are one fact shared by every series, the
  // shape a native PowerPoint scatter chart stores.
  z.strictObject({
    type: z.literal("scatter"),
    ...position,
    title: shortText.optional(),
    xValues: z.array(z.number().finite()).min(1).max(1000),
    series: z
      .array(
        z.strictObject({
          name: shortText,
          values: z.array(z.number().finite()).min(1).max(1000),
        }),
      )
      .min(1)
      .max(20),
  }),
]);
export type SlideElement = z.infer<typeof slideElementSchema>;
export const presentationContentSchema = z.strictObject({
  title: z.string().min(1).max(256),
  author: z.string().max(256).optional(),
  subject: z.string().max(1000).optional(),
  language: z.string().max(32).optional(),
  font: z.string().min(1).max(100).optional(),
  layout: z.enum(["wide", "standard"]).optional(),
  masters: z
    .array(
      z.strictObject({
        name: z.string().min(1).max(100),
        background: color.optional(),
        elements: z
          .array(
            z.union([
              slideElementSchema.options[0],
              slideElementSchema.options[1].extend({
                shape: z.enum(["rect", "line"]),
              }),
              slideElementSchema.options[2],
            ]),
          )
          .max(100),
      }),
    )
    .max(20)
    .optional(),
  slides: z
    .array(
      z.strictObject({
        title: z.string().max(256).optional(),
        master: z.string().min(1).max(100).optional(),
        background: color.optional(),
        elements: z.array(slideElementSchema).max(200),
        notes: text.optional(),
      }),
    )
    .min(1)
    .max(200),
});
export type PresentationContent = z.infer<typeof presentationContentSchema>;

// DrawingML coordinates are whole EMUs (914400 per inch) within ST_Coordinate.
const coordinate = z.number().int().min(-27273042316900).max(27273042316900);
export const extentSchema = z.number().int().min(0).max(27273042316900);
export const frameSchema = z.strictObject({
  x: coordinate,
  y: coordinate,
  width: extentSchema,
  height: extentSchema,
});
export type Frame = z.infer<typeof frameSchema>;
export const chartDataSchema = z.strictObject({
  categories: z.array(shortText).min(1).max(1000),
  series: z
    .array(
      z.strictObject({
        name: shortText,
        values: z.array(z.number().finite().nullable()).min(1).max(1000),
      }),
    )
    .min(1)
    .max(255),
});
export type ChartData = z.infer<typeof chartDataSchema>;
export const CHART_LEGEND_POSITIONS = ["b", "l", "r", "t", "tr"] as const;
export const chartLegendPositionSchema = z.enum(CHART_LEGEND_POSITIONS);
export type ChartLegendPosition = z.infer<typeof chartLegendPositionSchema>;
export const CHART_TYPES = [
  "bar",
  "bar3D",
  "line",
  "line3D",
  "pie",
  "pie3D",
  "doughnut",
  "area",
  "area3D",
  "radar",
] as const;
const replaceText = z.strictObject({
  type: z.literal("replaceText"),
  id: z.string().min(1).max(1024),
  expect: text,
  text,
});
const reorderSlides = z.strictObject({
  type: z.literal("reorderSlides"),
  ids: z.array(z.string().min(1).max(1024)).min(1).max(2000),
});
const elementId = z.string().min(1).max(1024);
export const ADDED_SHAPES = [
  "rect",
  "roundRect",
  "ellipse",
  "triangle",
  "chevron",
] as const;
export const PARAGRAPH_STYLES = [
  "Normal",
  "Heading1",
  "Heading2",
  "Heading3",
] as const;
/** A paragraph that names no style is Normal, which OOXML leaves unwritten. */
export const DEFAULT_PARAGRAPH_STYLE = PARAGRAPH_STYLES[0];
const paragraphStyle = z.enum(PARAGRAPH_STYLES);
const blockId = z.string().min(1).max(1024);
const blockExpect = z.string().regex(/^[0-9a-f]{64}$/u);
export const documentEditSchema = z.strictObject({
  operations: z
    .array(
      z.discriminatedUnion("type", [
        replaceText,
        z.strictObject({
          type: z.literal("appendParagraph"),
          text,
          style: paragraphStyle.optional(),
          url: url.optional(),
        }),
        // Without after, the paragraph opens the body.
        z
          .strictObject({
            type: z.literal("insertParagraph"),
            after: blockId.optional(),
            expect: blockExpect.optional(),
            text,
            style: paragraphStyle.optional(),
            url: url.optional(),
          })
          .refine(
            (operation) =>
              (operation.after === undefined) ===
              (operation.expect === undefined),
            "after and expect name a block together",
          ),
        z.strictObject({
          type: z.literal("deleteBlock"),
          id: blockId,
          expect: blockExpect,
        }),
        z.strictObject({
          type: z.literal("setParagraphStyle"),
          id: blockId,
          expect: blockExpect,
          style: paragraphStyle,
        }),
      ]),
    )
    .min(1)
    .max(contentLimits.editOperations),
});
export type DocumentOperation = z.infer<
  typeof documentEditSchema
>["operations"][number];
export const workbookEditSchema = z.strictObject({
  operations: z
    .array(
      z.strictObject({
        type: z.literal("setCell"),
        id: z.string().min(1).max(1024),
        expect: text,
        value: cellValueSchema,
      }),
    )
    .min(1)
    .max(contentLimits.editOperations),
});
export const presentationEditSchema = z.strictObject({
  operations: z
    .array(
      z.discriminatedUnion("type", [
        replaceText,
        reorderSlides,
        z.strictObject({
          type: z.literal("setFrame"),
          id: elementId,
          expect: frameSchema,
          frame: frameSchema,
        }),
        z.strictObject({ type: z.literal("deleteElement"), id: elementId }),
        z.strictObject({
          type: z.literal("setChartData"),
          id: elementId,
          expect: chartDataSchema,
          data: chartDataSchema,
        }),
        z.strictObject({
          type: z.literal("setChartLegend"),
          id: elementId,
          expect: chartLegendPositionSchema,
          position: chartLegendPositionSchema,
        }),
        z.strictObject({ type: z.literal("duplicateSlide"), id: elementId }),
        z.strictObject({ type: z.literal("deleteSlide"), id: elementId }),
        // Without after, the slide opens the presentation.
        z.strictObject({
          type: z.literal("insertSlide"),
          after: elementId.optional(),
          layout: elementId,
        }),
        z.strictObject({
          type: z.literal("addText"),
          slide: elementId,
          frame: frameSchema,
          text: text.min(1),
        }),
        z.strictObject({
          type: z.literal("addShape"),
          slide: elementId,
          frame: frameSchema,
          shape: z.enum(ADDED_SHAPES),
          fill: color.optional(),
          line: color.optional(),
          text: text.min(1).optional(),
        }),
      ]),
    )
    .min(1)
    .max(contentLimits.editOperations),
});
export type PresentationOperation = z.infer<
  typeof presentationEditSchema
>["operations"][number];

export const adoptedEditSchema = z.strictObject({
  suggestion: z.string().regex(/^[a-f0-9]{64}$/u),
  choice: z.number().int().nonnegative(),
  position: z.number().int().nonnegative(),
});
export type AdoptedEdit = z.infer<typeof adoptedEditSchema>;

export const editorEditSchemas = {
  pptx: presentationEditSchema,
  xlsx: workbookEditSchema,
  docx: documentEditSchema,
};
export type DraftFormat = keyof typeof editorEditSchemas;
export type EditorOperation<Format extends DraftFormat = DraftFormat> = z.infer<
  (typeof editorEditSchemas)[Format]
>["operations"][number];

/**
 * The edits an editor stages in its local draft. A suggestion carries only
 * these, so the person can adopt it into a draft before anything is saved.
 */
export const STAGED_OPERATIONS = {
  pptx: [
    "replaceText",
    "setFrame",
    "setChartData",
    "setChartLegend",
    "deleteElement",
  ],
  xlsx: ["setCell"],
  docx: ["replaceText", "insertParagraph", "deleteBlock", "setParagraphStyle"],
} as const satisfies {
  [Format in DraftFormat]: readonly EditorOperation<Format>["type"][];
};

export type DraftOperation<Format extends DraftFormat> = Extract<
  EditorOperation<Format>,
  { type: (typeof STAGED_OPERATIONS)[Format][number] }
>;

export const PAGE_ROTATIONS = [0, 90, 180, 270] as const;

export const pdfEditSchema = z.strictObject({
  operations: z
    .array(
      z.discriminatedUnion("type", [
        z.strictObject({
          type: z.literal("rotatePage"),
          id: z.string().regex(/^page:[1-9][0-9]*$/u),
          expect: shortText,
          degrees: z.literal(PAGE_ROTATIONS),
        }),
        z.strictObject({
          type: z.literal("reorderPages"),
          ids: z
            .array(z.string().regex(/^page:[1-9][0-9]*$/u))
            .min(1)
            .max(2000),
        }),
        z.strictObject({
          type: z.literal("fillField"),
          id: z.string().startsWith("field:").max(2048),
          expect: shortText,
          value: z.union([
            shortText,
            z.boolean(),
            z.array(shortText).max(1000),
          ]),
        }),
      ]),
    )
    .min(1)
    .max(contentLimits.editOperations),
});
export type PDFOperation = z.infer<typeof pdfEditSchema>["operations"][number];

export function parseContent<T>(schema: z.ZodType<T>, json: string): T {
  if (new TextEncoder().encode(json).byteLength > contentLimits.jsonBytes) {
    throw new Error("content exceeds the JSON byte limit");
  }
  return schema.parse(projectNumbers(parseJSON(json)));
}
