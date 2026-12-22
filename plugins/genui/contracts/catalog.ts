import { z } from "zod3";
import {
  ChildListSchema,
  DynamicBooleanSchema,
  DynamicNumberSchema,
  DynamicStringSchema,
  DynamicValueSchema,
  componentId,
} from "@a2ui/web_core/v1_0";
import { Catalog, SpecVersion, type ComponentApi } from "@a2ui/web_core";
import {
  TextApi,
  ImageApi,
  ChoicePickerApi,
  DateTimeInputApi,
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
import { expressions, localActions } from "./functions.ts";
import { recordFunctions, selectionSchema } from "./records.ts";
import { fieldPath } from "./surfaceData.ts";

export const CATALOG_ID = "https://flame.app/a2ui/catalog/v4";
export const A2UI_VERSION = SpecVersion.V1_0;
const DialogApi = {
  name: "Dialog",
  schema: z
    .object({ label: DynamicStringSchema, child: componentId() })
    .strict(),
};
const rowField = fieldPath.describe(
  "A JSON Pointer within each row, such as measurement/value.",
);
const selection = selectionSchema.optional();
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
      selection,
    })
    .strict(),
};
const chart = z
  .object({
    label: DynamicStringSchema,
    categoryField: rowField,
    valueField: rowField,
    rows: DynamicValueSchema.describe(
      "Ordered records. Missing values leave gaps.",
    ),
    selection,
    threshold: z
      .union([DynamicNumberSchema, z.string()])
      .optional()
      .describe(
        "Highlight values at or above this number or exact decimal string.",
      ),
  })
  .strict();

const EvidenceApi = {
  name: "Evidence",
  schema: z
    .object({
      title: DynamicStringSchema,
      location: DynamicStringSchema.describe(
        "Where to find the excerpt in the cited source, including its revision when available.",
      ),
      excerpt: DynamicStringSchema.describe("Text quoted from the source."),
      child: componentId()
        .optional()
        .describe("An optional child, such as a button for a declared query."),
    })
    .strict(),
};
const visibility = { visible: DynamicBooleanSchema.optional() };
const interaction = {
  disabled: DynamicBooleanSchema.optional(),
  ...visibility,
};

function view<Shape extends z.ZodRawShape>(api: {
  name: string;
  schema: z.ZodObject<Shape, "strict">;
}) {
  return { name: api.name, schema: api.schema.extend(visibility) };
}
function control<Shape extends z.ZodRawShape>(api: {
  name: string;
  schema: z.ZodObject<Shape, "strict">;
}) {
  return { name: api.name, schema: api.schema.extend(interaction) };
}

const tone = z.enum(["default", "accent", "success", "warning", "danger"]);
const label = DynamicStringSchema;
const message = z
  .object({ text: DynamicStringSchema, tone: tone.optional() })
  .strict();
const iconNames = z.enum([
  "add",
  "arrowBack",
  "arrowForward",
  "calendarToday",
  "check",
  "close",
  "delete",
  "edit",
  "favorite",
  "home",
  "refresh",
  "search",
  "star",
]);
const inputs = {
  numberField: control({
    name: "NumberField",
    schema: z
      .object({
        label,
        value: DynamicNumberSchema.describe(
          "A bounded whole-number count below /draft.",
        ),
        min: z.number().int().nonnegative().safe(),
        max: z.number().int().nonnegative().safe(),
        ...TextFieldApi.schema.pick({ weight: true, "@checks": true }).shape,
      })
      .strict(),
  }),
  textField: control({
    name: TextFieldApi.name,
    schema: TextFieldApi.schema.extend({
      variant: TextFieldApi.schema.shape.variant
        .unwrap()
        .removeDefault()
        .exclude(["obscured"])
        .describe("Number inputs edit strings. Never request secrets.")
        .optional(),
    }),
  }),
  checkbox: control(CheckBoxApi),
  slider: control(SliderApi),
  switch: control({ name: "Switch", schema: CheckBoxApi.schema }),
  choicePicker: control(ChoicePickerApi),
  dateTimeInput: control({
    name: DateTimeInputApi.name,
    schema: DateTimeInputApi.schema.extend({
      enableDate: DateTimeInputApi.schema.shape.enableDate
        .unwrap()
        .removeDefault()
        .describe(
          "Enable a date. At least one of enableDate and enableTime must be true.",
        ),
      enableTime: DateTimeInputApi.schema.shape.enableTime
        .unwrap()
        .removeDefault()
        .describe("Enable a local time."),
    }),
  }),
  search: control({
    name: "Search",
    schema: TextFieldApi.schema.pick({
      label: true,
      value: true,
      placeholder: true,
      weight: true,
      "@checks": true,
    }),
  }),
};
export const fieldNames: ReadonlySet<string> = new Set(
  Object.values(inputs).map((field) => field.name),
);

export const trustedComponentApis = {
  ...inputs,
  text: view(TextApi),
  row: view(RowApi),
  column: view(ColumnApi),
  list: view(ListApi),
  card: view(CardApi),
  divider: view(DividerApi),
  button: control(ButtonApi),
  tabs: view(TabsApi),
  dialog: view(DialogApi),
  dataTable: view(DataTableApi),
  barChart: view({ name: "BarChart", schema: chart }),
  lineChart: view({ name: "LineChart", schema: chart }),
  sparkline: view({ name: "Sparkline", schema: chart }),
  facts: view({
    name: "Facts",
    schema: z
      .object({
        entries: z
          .array(z.object({ label, value: DynamicValueSchema }).strict())
          .min(1)
          .describe("Labeled scalar values for a record detail."),
      })
      .strict(),
  }),
  evidence: view(EvidenceApi),
  grid: view({
    name: "Grid",
    schema: z
      .object({
        children: ChildListSchema,
        columns: z.number().int().min(1).max(6).optional(),
      })
      .strict(),
  }),
  disclosure: view({
    name: "Disclosure",
    schema: DialogApi.schema.extend({ expanded: z.boolean().optional() }),
  }),
  icon: view({
    name: "Icon",
    schema: z.object({ name: iconNames, label: label.optional() }).strict(),
  }),
  image: view({
    name: ImageApi.name,
    schema: ImageApi.schema
      .pick({ url: true, description: true })
      .required({ description: true })
      .extend({
        url: DynamicStringSchema.describe(
          "Inline base64 PNG, JPEG or WebP data URL. No external URLs.",
        ),
      }),
  }),
  badge: view({ name: "Badge", schema: message }),
  banner: view({
    name: "Banner",
    schema: message.extend({ title: label.optional() }),
  }),
  buttonGroup: view({
    name: "ButtonGroup",
    schema: z.object({ children: ChildListSchema, label }).strict(),
  }),
  metric: view({
    name: "Metric",
    schema: z
      .object({ label, value: DynamicValueSchema, unit: label.optional() })
      .strict(),
  }),
  progressIndicator: view({
    name: "ProgressIndicator",
    schema: z
      .object({
        label,
        value: DynamicNumberSchema,
        max: z.number().positive().optional(),
      })
      .strict(),
  }),
} as const;

// Navigation is a host action, never an agent-invoked renderer function.
export const functions = [
  ...BASIC_FUNCTIONS.filter((fn) => fn.name !== OpenUrlApi.name).map((fn) =>
    fn.name === "formatString"
      ? {
          ...fn,
          description: "Interpolate paths such as ${/draft/name} in a string.",
        }
      : fn,
  ),
  ...expressions,
  ...recordFunctions,
  ...localActions,
];
export function createCatalog<T extends ComponentApi>(
  components: readonly T[],
  includedFunctions = functions,
) {
  return new Catalog(CATALOG_ID, A2UI_VERSION, components, includedFunctions);
}
export const catalog = createCatalog(Object.values(trustedComponentApis));
