import { z } from "zod3";
import {
  DynamicStringSchema,
  DynamicValueSchema,
  componentId,
} from "@a2ui/web_core/v1_0";
import {
  A2uiDataError,
  Catalog,
  DataModel,
  RELAXED_PATH_PATTERN,
  SpecVersion,
  type ComponentApi,
} from "@a2ui/web_core";
import {
  TextApi,
  RowApi,
  ColumnApi,
  ListApi,
  CardApi,
  DividerApi,
  ButtonApi,
  TextFieldApi,
  CheckBoxApi,
  TabsApi,
  SliderApi,
  OpenUrlApi,
  BASIC_FUNCTIONS,
} from "@a2ui/web_core/catalogs/basic/v1";
import { OPERATION_RESULTS_PATH } from "./surfaceData";

export const CATALOG_ID = "https://flame.app/a2ui/catalog/v1";
export const A2UI_VERSION = SpecVersion.V1_0;
const DialogApi = {
  name: "Dialog",
  schema: z
    .object({ label: DynamicStringSchema, child: componentId() })
    .strict(),
};
const emptyRow = new DataModel();
const rowField = z
  .string()
  .min(1)
  .max(128)
  .regex(RELAXED_PATH_PATTERN)
  .refine((field) => {
    try {
      emptyRow.get(field);
      return true;
    } catch (error) {
      if (error instanceof A2uiDataError) return false;
      throw error;
    }
  }, "The field must be a valid A2UI data path.")
  .describe("A JSON Pointer within each row, such as measurement/value.");
const tableColumnKind = z.enum(["rowHeader", "quantity"]);
export type TableColumnKind = z.infer<typeof tableColumnKind>;

const DataTableApi = {
  name: "DataTable",
  schema: z
    .object({
      label: DynamicStringSchema,
      columns: z
        .array(
          z
            .object({
              field: rowField,
              label: DynamicStringSchema,
              kind: tableColumnKind
                .optional()
                .describe(
                  "Use rowHeader for the row identity, or quantity for numbers and exact decimal strings. Name the quantity's unit in the label.",
                ),
            })
            .strict(),
        )
        .min(1)
        .max(16),
      rows: DynamicValueSchema.describe(
        "An array of records or a binding to rows in the data model.",
      ),
    })
    .strict(),
};
const BarChartApi = {
  name: "BarChart",
  schema: z
    .object({
      label: DynamicStringSchema,
      categoryField: rowField,
      valueField: rowField,
      rows: DynamicValueSchema.describe(
        "An ordered array of records, or a binding to the result rows of a query or command.",
      ),
    })
    .strict(),
};
const evidenceOrdinal = z.number().int().positive().safe();
const evidenceLocation = z
  .object({
    operation: z.string().min(1).max(1024),
    documentId: z.string().min(1).max(256),
    project: z.string().min(1).max(256).optional(),
    revision: evidenceOrdinal,
    page: evidenceOrdinal,
    firstLine: evidenceOrdinal,
    lastLine: evidenceOrdinal,
  })
  .strict()
  .refine((source) => source.firstLine <= source.lastLine, "The source line range is reversed.")
  .describe("A Knowledgebase line range to cite. operation names a flame.knowledgebase/read.v2 query declared in this interface's operations.");
export type EvidenceLocation = z.infer<typeof evidenceLocation>;

const EvidenceApi = {
  name: "Evidence",
  schema: z
    .object({
      title: DynamicStringSchema,
      location: DynamicStringSchema,
      excerpt: DynamicStringSchema,
      source: evidenceLocation.optional(),
      child: componentId().optional(),
    })
    .strict(),
};
export const trustedComponentApis = {
  text: TextApi,
  row: RowApi,
  column: ColumnApi,
  list: ListApi,
  card: CardApi,
  divider: DividerApi,
  button: ButtonApi,
  textField: TextFieldApi,
  checkbox: CheckBoxApi,
  tabs: TabsApi,
  dialog: DialogApi,
  slider: SliderApi,
  dataTable: DataTableApi,
  barChart: BarChartApi,
  evidence: EvidenceApi,
} as const;
// External navigation is a host action, never an agent-invoked renderer function.
const functions = BASIC_FUNCTIONS.filter((fn) => fn.name !== OpenUrlApi.name);
export function createCatalog<T extends ComponentApi>(
  components: readonly T[],
) {
  return new Catalog(CATALOG_ID, A2UI_VERSION, components, functions, {
    instructions:
      "Flame trusted controls. Bind editable values only below /draft. " +
      `Read operation results below ${OPERATION_RESULTS_PATH}. Use explicit event context for actions. ` +
      "Pass {message, payload} to followup. Use resetDraft to restore the initial draft. " +
      "Use strings for exact identifiers and quantities. DataTable and BarChart can bind to the result rows of a query or command. " +
      "Select nested values with row-relative paths such as measurement/value.",
  });
}
export const catalog = createCatalog(Object.values(trustedComponentApis));
