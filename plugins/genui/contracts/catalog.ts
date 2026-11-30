import { z } from "zod3";
import {
  DynamicStringSchema,
  DynamicValueSchema,
  componentId,
} from "@a2ui/web_core/v1_0";
import { Catalog, SpecVersion, type ComponentApi } from "@a2ui/web_core";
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
const DataTableApi = {
  name: "DataTable",
  schema: z
    .object({
      label: DynamicStringSchema,
      columns: z
        .array(
          z
            .object({
              field: z.string().min(1).max(128),
              label: DynamicStringSchema,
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
      categoryField: z.string().min(1).max(128),
      valueField: z.string().min(1).max(128),
      rows: DynamicValueSchema.describe(
        "An ordered array of records or a binding to retained result rows.",
      ),
    })
    .strict(),
};
const EvidenceApi = {
  name: "Evidence",
  schema: z
    .object({
      title: DynamicStringSchema,
      location: DynamicStringSchema,
      excerpt: DynamicStringSchema,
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
      `Read operation results below ${OPERATION_RESULTS_PATH}. Actions use explicit event context; ` +
      "followup requires {message, payload}; resetDraft restores the captured initial draft. " +
      "Use strings for exact identifiers and quantities. DataTable and BarChart can bind to retained query or command result rows.",
  });
}
export const catalog = createCatalog(Object.values(trustedComponentApis));
