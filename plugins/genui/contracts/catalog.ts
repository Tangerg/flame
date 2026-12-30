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
import { limits } from "./capacity.ts";
import { expressions, localActions } from "./functions.ts";
import { recordFunctions, selectionSchema } from "./records.ts";
import { actionPattern } from "./operations.ts";
import { diagramSchema } from "./diagram.ts";
import { sliderHandle } from "./slider.ts";
import { fieldPath } from "./surfaceData.ts";
import { genuiTiming } from "./timing.ts";

/** Identity shared by the generated Skill, Express compiler and renderer. */
export const CATALOG_ID = "https://flame.app/a2ui/catalog/v13";
/** Wire version used by both the compiler and the surface processor. */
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
        .max(limits.columns),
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
    xLabel: DynamicStringSchema.optional().describe(
      "Header for the horizontal field in the data table.",
    ),
    tableLabel: DynamicStringSchema.optional().describe(
      "Show the sortable table inline under this title. Omit for a disclosure.",
    ),
    referenceX: z
      .union([z.number().finite(), z.string().min(1)])
      .optional()
      .describe(
        "Mark one exact x value without a writable selection. Omit selection.",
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
const gap = z.enum(["none", "tight", "normal", "loose"]).optional();
const visibility = { visible: DynamicBooleanSchema.optional() };
const interaction = {
  disabled: DynamicBooleanSchema.optional(),
  ...visibility,
};

/** Presentation reserved for a component whose inputs are still arriving. */
export type Pending =
  | "field"
  | "line"
  | "section"
  | "table"
  | "metric"
  | "plot"
  | "sparkline"
  | "diagram"
  | "diff";

function view<Shape extends z.ZodRawShape>(
  api: Pick<ComponentApi, "allowedChildren" | "allowedParents"> & {
    name: string;
    schema: z.ZodObject<Shape, "strict">;
  },
  pending?: Pending,
) {
  return { ...api, schema: api.schema.extend(visibility), pending };
}
function control<Shape extends z.ZodRawShape>(
  api: Pick<ComponentApi, "allowedChildren" | "allowedParents"> & {
    name: string;
    schema: z.ZodObject<Shape, "strict">;
  },
  pending: Pending | "button" = "field",
) {
  return { ...api, schema: api.schema.extend(interaction), pending };
}

const tone = z.enum(["default", "accent", "success", "warning", "danger"]);
const label = DynamicStringSchema;
const reading = z
  .object({
    value: DynamicValueSchema,
    unit: label.optional(),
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
  flow: control({
    name: "Flow",
    schema: z
      .object({
        label,
        steps: z
          .array(
            z
              .object({
                label: z.string().trim().min(1),
                detail: DynamicStringSchema.optional(),
              })
              .strict(),
          )
          .min(2),
        value: DynamicNumberSchema.describe(
          "One-based step number bound below /draft.",
        ),
        connector: z.enum(["arrow", "line"]).optional(),
        playback: z.enum(["steps"]).optional(),
        ...TextFieldApi.schema.pick({ weight: true, "@checks": true }).shape,
      })
      .strict(),
  }),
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
  checkbox: control(CheckBoxApi, "line"),
  slider: control({
    name: SliderApi.name,
    allowedChildren: ["Diagram"],
    schema: SliderApi.schema.extend({
      playback: z.enum(["steps", "motion"]).optional(),
      diagram: componentId().optional(),
      handle: sliderHandle.optional(),
    }),
  }),
  switch: control({ name: "Switch", schema: CheckBoxApi.schema }, "line"),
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
/** The writable field types and the schema for each bound value. */
export const fieldValueSchemas: ReadonlyMap<string, z.ZodType> = new Map(
  Object.values(inputs).map(({ name, schema }) => [name, schema.shape.value]),
);

/** Component definitions available to generated interfaces. */
export const trustedComponentApis = {
  ...inputs,
  text: view(TextApi),
  row: view({ name: RowApi.name, schema: RowApi.schema.extend({ gap }) }),
  column: view({
    name: ColumnApi.name,
    schema: ColumnApi.schema.extend({ gap }),
  }),
  list: view(ListApi),
  card: view(CardApi),
  divider: view(DividerApi),
  button: control(
    { ...ButtonApi, allowedChildren: [TextApi.name, "Icon"] },
    "button",
  ),
  tabs: view(TabsApi, "section"),
  dialog: view(DialogApi, "section"),
  operationResult: view({
    name: "OperationResult",
    schema: z
      .object({
        actionId: z.string().regex(actionPattern),
        child: componentId(),
      })
      .strict(),
  }),
  dataTable: view(DataTableApi, "table"),
  plot: view({ name: "Plot", schema: plot }, "plot"),
  sparkline: view(
    {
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
    },
    "sparkline",
  ),
  diff: view(
    {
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
    },
    "diff",
  ),
  diagram: view({ name: "Diagram", schema: diagramSchema }, "diagram"),
  sentence: view(
    {
      name: "Sentence",
      schema: z
        .object({
          parts: z
            .array(DynamicStringSchema.or(DynamicNumberSchema))
            .min(1)
            .describe(
              "Ordered text, bindings and numeric or text expressions. Include literal spaces and units.",
            ),
        })
        .strict(),
    },
    "line",
  ),
  facts: view(
    {
      name: "Facts",
      schema: z
        .object({
          entries: z
            .array(reading.extend({ label }))
            .min(1)
            .describe(
              "Related scalar readings copied together, each with an optional unit.",
            ),
          layout: z.enum(["columns", "rows"]).optional(),
        })
        .strict(),
    },
    "metric",
  ),
  evidence: view(EvidenceApi),
  grid: view({
    name: "Grid",
    schema: z
      .object({
        children: ChildListSchema,
        columns: z.number().int().min(1).max(6).optional(),
        gap,
      })
      .strict(),
  }),
  disclosure: view(
    {
      name: "Disclosure",
      schema: DialogApi.schema.extend({ expanded: z.boolean().optional() }),
    },
    "section",
  ),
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
    allowedChildren: [ButtonApi.name],
    schema: z.object({ children: ChildListSchema, label }).strict(),
  }),
  metric: view(
    {
      name: "Metric",
      schema: z
        .object({
          label,
          ...reading.shape,
          baseline: z
            .object({ label, value: level })
            .strict()
            .optional()
            .describe(
              "Show the signed change from this labeled value in the same unit.",
            ),
        })
        .strict(),
    },
    "metric",
  ),
  meter: view(
    {
      name: "Meter",
      schema: z
        .object({
          label,
          value: DynamicNumberSchema,
          max: DynamicNumberSchema.describe("The total for this share."),
        })
        .strict(),
    },
    "field",
  ),
  progressIndicator: view(
    {
      name: "ProgressIndicator",
      schema: z
        .object({
          label,
          value: DynamicNumberSchema,
          max: DynamicNumberSchema.optional(),
        })
        .strict(),
    },
    "field",
  ),
} as const;

/** Navigation is a host action, never an agent-invoked renderer function. */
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
const catalogTiming = genuiTiming();
/** The complete SDK catalog for authoring and offline admission without React views. */
export const catalog = new Catalog(
  CATALOG_ID,
  A2UI_VERSION,
  Object.values(trustedComponentApis),
  catalogFunctions(),
);
catalogTiming?.("catalog");
