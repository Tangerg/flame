import {
  DataContext,
  getValue,
  isComponentNode,
  isWritable,
} from "@a2ui/web_core";
import { validateBlock } from "../../plugins/genui/contracts/express.ts";
import {
  compareQuantities,
  quantity,
} from "../../plugins/genui/contracts/quantities.ts";
import {
  isDraftPath,
  rowFields,
} from "../../plugins/genui/contracts/surfaceData.ts";
import { resolved } from "./history.mjs";

// Each probe follows a single requested control through multiple values.
// Expected readings are never matched against prose, labels or hidden fields.
const amount = ["NumberField", "Slider"];
const toggle = ["Switch", "CheckBox"];
const search = ["Search", "TextField"];
const sites = Array.from({ length: 30 }, (_, i) => [
  ["North", "West", "East"][i % 3] +
    String(1 + Math.floor(i / 3)).padStart(2, "0"),
  i + 1,
]);

function filterRows(rows, queries) {
  return queries.map((query) => {
    const pairs = rows.filter(([name]) =>
      name.toLowerCase().includes(query.toLowerCase()),
    );
    const observed = pairs.filter(([, value]) => value !== null);
    const total = observed.reduce((sum, [, value]) => sum + value, 0);
    return {
      inputs: [query],
      readings: [observed.length ? total : pairs.length ? null : undefined],
      rows: pairs,
      observed: observed.length,
    };
  });
}

const probes = new Map([
  [
    "seats",
    {
      fields: [amount],
      steps: [
        { inputs: [3], readings: [36] },
        { inputs: [8], readings: [96] },
        { inputs: [1], readings: [12] },
      ],
    },
  ],
  [
    "recipe",
    {
      fields: [amount],
      steps: [
        { inputs: [7], readings: [525, 315] },
        { inputs: [3], readings: [225, 135] },
      ],
    },
  ],
  [
    "stream-form",
    {
      fields: [amount, toggle],
      steps: [
        { inputs: [3, false], readings: [36] },
        { inputs: [5, false], readings: [60] },
        { inputs: [5, true], readings: [720] },
      ],
    },
  ],
  [
    "zh-quote",
    {
      fields: [amount, toggle],
      steps: [
        { inputs: [4, false], readings: [28] },
        { inputs: [6, false], readings: [42] },
        { inputs: [6, true], readings: [54] },
        { inputs: [0, true], readings: [12] },
      ],
    },
  ],
  [
    "price-crossing",
    {
      fields: [amount],
      steps: [
        { inputs: [3], readings: [12, 18] },
        { inputs: [6], readings: [24, 24] },
        { inputs: [10], readings: [40, 32] },
      ],
    },
  ],
  [
    "stream-curve",
    {
      fields: [amount],
      kind: "line",
      steps: [2, 4, 1].map((gain) => ({
        inputs: [gain],
        readings: [9 * gain],
        rows: Array.from({ length: 11 }, (_, x) => [x, gain * x * x]),
      })),
    },
  ],
  ...[
    [
      "stream-search",
      [
        ["北京", 20],
        ["南京", 10],
        ["上海", 8],
      ],
      ["", "京", "海", ""],
    ],
    [
      "early-ime",
      [
        ["山城旧事", 12],
        ["海边来信", 7],
        ["春山图记", 9],
        ["城南日记", 4],
      ],
      ["", "城", "山", ""],
    ],
    ["early-series", sites, ["", "West", "West10", ""]],
    [
      "zh-stock",
      [
        ["东门", 0],
        ["西门", 12],
        ["南桥", 4],
        ["北门", 7],
      ],
      ["", "门", "东门", "12", ""],
    ],
    [
      "label-only",
      [
        ["Coast", 5],
        ["Ridge", 9],
        ["Cove", 2],
      ],
      ["", "Coast", "Ridge", "Co", "Lake", ""],
    ],
    [
      "measured",
      [
        ["Maple", 8],
        ["Pine", null],
        ["Oak", 0],
        ["Palm", 6],
      ],
      ["", "P", "Pa", "Oak", "Pine", ""],
    ],
  ].map(([name, rows, queries]) => [
    name,
    {
      fields: [search],
      kind: "bar",
      steps: filterRows(rows, queries),
      coverage: name === "measured",
    },
  ]),
]);

// Inspect only ordinary layout children. A conditional tab, operation or
// disclosure needs a reviewer to establish what a reader can actually see.
function* visible(node) {
  if (!isComponentNode(node) || node.isPlaceholder) return;
  const { visible: shown, children, child } = getValue(node.props);
  if (shown === false || shown?.value === false) return;
  yield node;
  if (
    ["Column", "Row", "Grid"].includes(node.type) &&
    Array.isArray(children)
  ) {
    for (const next of children) yield* visible(next);
  }
  if (node.type === "Card") yield* visible(child);
}

const readingSlots = new Map([
  ["Metric", ({ value }) => [value]],
  ["Facts", ({ entries }) => entries.map(({ value }) => value)],
  ["Sentence", ({ parts }) => parts],
]);

function readings(surface, nodes) {
  const values = new Map();
  for (const node of nodes) {
    const slots = readingSlots.get(node.type);
    if (!slots) continue;
    const component = surface.componentsModel.get(node.componentId);
    const authored = slots(component.properties);
    slots(node.toJSON()).forEach((value, index) => {
      const slot = authored[index];
      // A localized amount can use grouping, symbols or non-Latin digits.
      // Only unwrap an actual displayed formatter, never arbitrary expressions.
      if (
        typeof value === "string" &&
        value.trim() &&
        ["formatCurrency", "formatNumber"].includes(slot?.["@call"])
      ) {
        const context = new DataContext(surface, node.dataPath);
        value = context.resolveDynamicValue(slot.args.value);
      }
      if (value == null || quantity(value) !== undefined)
        values.set(JSON.stringify([node.instanceId, index]), value);
    });
  }
  return values;
}

function checkReadings(frames, steps, coverage) {
  const expected = steps.map(({ readings, observed }) =>
    coverage ? [...readings, observed] : readings,
  );
  const available = frames.map(({ values }) => values);
  if (
    available.some(
      (values, i) =>
        values.size < expected[i].filter((value) => value != null).length,
    )
  )
    return "review";
  const unused = new Set(available[0].keys());
  for (let i = 0; i < expected[0].length; i++) {
    const candidates = [...unused].filter((key) =>
      available.every((values, j) => {
        const wanted = expected[j][i];
        if (wanted === undefined || !values.has(key)) return true;
        const actual = values.get(key);
        return wanted === null
          ? actual == null
          : compareQuantities(actual, wanted, "eq");
      }),
    );
    if (!candidates.length) return "mismatch";
    // A hidden slot or unrecognized text is not evidence of a null measure.
    const match = candidates.find((key) =>
      available.every(
        (values, j) => expected[j][i] === undefined || values.has(key),
      ),
    );
    if (match === undefined) return "review";
    unused.delete(match);
  }
  return "match";
}

function matchesRows(rows, x, y, expected) {
  if (!Array.isArray(rows) || rows.length !== expected.length) return false;
  const read = rowFields(rows);
  const remaining = new Map(expected);
  for (let i = 0; i < rows.length; i++) {
    const key = read(i, x);
    if (!remaining.has(key)) return false;
    const wanted = remaining.get(key);
    const actual = read(i, y);
    if (
      wanted === null
        ? actual != null
        : !compareQuantities(actual, wanted, "eq")
    )
      return false;
    remaining.delete(key);
  }
  return !remaining.size;
}

function observe(surface, root, { fields, steps, kind, coverage }) {
  const frames = [];
  for (const [index, step] of steps.entries()) {
    for (const [i, types] of fields.entries()) {
      const controls = [...visible(root)].filter((node) =>
        types.includes(node.type),
      );
      if (controls.length !== 1) return { status: "review", reason: "control" };
      const control = controls[0];
      const binding = getValue(control.props).value;
      if (
        !isWritable(binding) ||
        !isDraftPath(binding.path) ||
        control.toJSON().disabled
      )
        return { status: "review", reason: "binding" };
      const input = step.inputs[i];
      if (index && binding.value !== input) binding.set(input);
      if (getValue(control.props).value.value !== input)
        return { status: "mismatch", reason: index ? "edit" : "default" };
    }
    const nodes = [...visible(root)];
    const frame = { values: readings(surface, nodes) };
    if (kind) {
      const charts = nodes.filter(({ type }) => type === "Plot");
      if (charts.length !== 1) return { status: "review", reason: "chart" };
      const plot = charts[0].toJSON();
      const [series] = plot.series;
      const dataMatches =
        plot.series.length === 1 &&
        matchesRows(plot.rows, plot.xField, series.field, step.rows);
      frame.chart = series.kind === kind && dataMatches;
      const tables = nodes.filter(({ type }) => type === "DataTable");
      if (tables.length === 1) {
        const { columns, rows } = tables[0].toJSON();
        frame.table = columns.some(({ field: x }) =>
          columns.some(
            ({ field: y }) => x !== y && matchesRows(rows, x, y, step.rows),
          ),
        );
      } else if (!tables.length && plot.tableLabel?.trim()) {
        frame.table = dataMatches;
      }
    }
    frames.push(frame);
  }
  const checks = { readings: checkReadings(frames, steps, coverage) };
  if (kind) {
    for (const key of ["chart", "table"]) {
      checks[key] = frames.some((frame) => frame[key] === false)
        ? "mismatch"
        : frames.every((frame) => frame[key])
          ? "match"
          : "review";
    }
  }
  const statuses = Object.values(checks);
  return {
    status: statuses.includes("mismatch")
      ? "mismatch"
      : statuses.includes("review")
        ? "review"
        : "match",
    checks,
  };
}

export function outcomeCheck(id, sources, accepted, catalog) {
  const probe = probes.get(id);
  if (!probe) return;
  if (!accepted) return { status: "notAdmitted" };
  if (sources.length !== 1) return { status: "review", reason: "composition" };
  // Keep probes independent of history edits, defaults and timing replay.
  const { surface } = validateBlock(sources[0], catalog);
  return resolved(surface, (root) => observe(surface, root, probe));
}
