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
  createBasicCatalogFunctions,
} from "@a2ui/web_core/catalogs/basic/v1";
import { expressions, localActions } from "./functions.ts";
import { recordFunctions, selectionSchema } from "./records.ts";
import { actionPattern } from "./operations.ts";
import { fieldPath } from "./surfaceData.ts";

export const CATALOG_ID = "https://flame.app/a2ui/catalog/v8";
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
const axis = z.enum(["category", "number", "time"]);
const level = z.union([DynamicNumberSchema, z.string()]);
const series = z
  .object({
    label: DynamicStringSchema,
    field: rowField,
  })
  .strict();
const plot = z
  .object({
    label: DynamicStringSchema,
    xField: rowField,
    series: z
      .array(
        z.union([
          series.extend({ kind: z.enum(["line", "area", "bar", "point"]) }),
          series.extend({ kind: z.literal("range"), endField: rowField }),
        ]),
      )
      .min(1)
      .max(5)
      .describe("Shared units. A range spans field to endField."),
    rows: DynamicValueSchema.describe(
      "Records with gaps for missing quantities.",
    ),
    axis: axis
      .optional()
      .describe(
        "Category order, proportional number, or ISO dates and instants.",
      ),
    selection,
    threshold: level
      .optional()
      .describe("Reference rule. Highlight values at or above this level."),
    band: z
      .object({ from: level, to: level, label: DynamicStringSchema })
      .strict()
      .optional(),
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
const point = z
  .object({ x: DynamicNumberSchema, y: DynamicNumberSchema })
  .strict();
const mark = point.extend({
  tone: tone.optional(),
  emphasis: DynamicBooleanSchema.optional(),
  key: z.string().trim().min(1).optional(),
  label: label.optional(),
});
const diagram = z
  .object({
    label,
    width: z.number().positive().finite(),
    height: z.number().positive().finite(),
    shapes: z
      .array(
        z.union([
          mark.extend({ kind: z.literal("point") }),
          mark.extend({
            kind: z.enum(["line", "arrow"]),
            dashed: z.boolean().optional(),
            x2: DynamicNumberSchema,
            y2: DynamicNumberSchema,
          }),
          mark.extend({
            kind: z.enum(["dimension", "callout"]),
            x2: DynamicNumberSchema,
            y2: DynamicNumberSchema,
            text: label,
          }),
          mark.extend({
            kind: z.literal("rect"),
            width: DynamicNumberSchema,
            height: DynamicNumberSchema,
          }),
          mark.extend({ kind: z.literal("circle"), r: DynamicNumberSchema }),
          mark.extend({
            kind: z.enum(["arc", "angle"]),
            r: DynamicNumberSchema,
            start: DynamicNumberSchema,
            end: DynamicNumberSchema,
          }),
          mark.omit({ x: true, y: true }).extend({
            kind: z.literal("trace"),
            rows: plot.shape.rows,
            xField: rowField,
            yField: rowField,
          }),
          mark.omit({ x: true, y: true }).extend({
            kind: z.literal("polygon"),
            points: z.array(point).min(3),
          }),
          mark.omit({ x: true, y: true }).extend({
            kind: z.literal("polyline"),
            points: z.array(point).min(2),
          }),
          mark.extend({
            kind: z.literal("label"),
            text: label,
            align: z.enum(["start", "middle", "end"]).optional(),
          }),
        ]),
      )
      .min(1)
      .describe(
        "Logical coordinates, y increases down. Use clockwise degrees for arcs.",
      ),
    selection: z.object({ value: DynamicStringSchema }).strict().optional(),
  })
  .strict();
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
          "A bounded whole-number count below /draft. Clearing it removes the value.",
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
  slider: control({
    name: SliderApi.name,
    schema: SliderApi.schema.extend({
      playback: z.enum(["steps", "motion"]).optional(),
      diagram: componentId().optional(),
      handle: z
        .object({
          axis: z.enum(["x", "y", "radius"]),
          x: z.number().finite(),
          y: z.number().finite(),
          scale: z.number().finite().positive().optional(),
        })
        .strict()
        .optional(),
    }),
  }),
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
  operationResult: view({
    name: "OperationResult",
    schema: z
      .object({
        actionId: z.string().regex(actionPattern),
        child: componentId(),
      })
      .strict(),
  }),
  dataTable: view(DataTableApi),
  plot: view({ name: "Plot", schema: plot }),
  sparkline: view({
    name: "Sparkline",
    schema: z
      .object({
        label,
        xField: rowField,
        valueField: rowField,
        rows: plot.shape.rows,
        selection,
        threshold: plot.shape.threshold,
      })
      .strict(),
  }),
  diff: view({
    name: "Diff",
    schema: z
      .object({
        label,
        original: DynamicStringSchema,
        revised: DynamicStringSchema,
        language: z
          .string()
          .regex(/^[a-zA-Z0-9_+-]+$/)
          .optional()
          .describe("File extension for code. Omit for prose."),
      })
      .strict(),
  }),
  diagram: view({ name: "Diagram", schema: diagram }),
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
    schema: z
      .object({
        source: DynamicStringSchema.describe(
          "Recorded image in this run: input:1, output:1 or tool:name:1.",
        ),
        description: ImageApi.schema.shape.description.unwrap(),
      })
      .strict(),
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
      .object({
        label,
        value: DynamicValueSchema,
        unit: label.optional(),
        baseline: z
          .object({ label, value: level })
          .strict()
          .optional()
          .describe(
            "Show the signed change from this labeled value in the same unit.",
          ),
      })
      .strict(),
  }),
  meter: view({
    name: "Meter",
    schema: z
      .object({
        label,
        value: DynamicNumberSchema,
        max: DynamicNumberSchema.describe("The total for this share."),
      })
      .strict(),
  }),
  progressIndicator: view({
    name: "ProgressIndicator",
    schema: z
      .object({
        label,
        value: DynamicNumberSchema,
        max: DynamicNumberSchema.optional(),
      })
      .strict(),
  }),
} as const;

// Navigation is a host action, never an agent-invoked renderer function.
export function catalogFunctions(locale?: string) {
  return [
    ...createBasicCatalogFunctions({ locale }).filter(
      (fn) => fn.name !== OpenUrlApi.name,
    ),
    ...expressions,
    ...recordFunctions,
    ...localActions,
  ];
}
export function createCatalog<T extends ComponentApi>(
  components: readonly T[],
  includedFunctions = catalogFunctions(),
) {
  return new Catalog(CATALOG_ID, A2UI_VERSION, components, includedFunctions);
}
export const catalog = createCatalog(Object.values(trustedComponentApis));
