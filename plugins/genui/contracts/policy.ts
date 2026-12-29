import type { RendererState } from "@a2ui/agent";
import {
  ExpressionParser,
  type ComponentModel,
  type SurfaceModel,
} from "@a2ui/web_core";
import { ActionSchema } from "@a2ui/web_core/v1_0";
import { isJSONObject } from "@frame/sdk/json";
import {
  CATALOG_ID,
  fieldValueSchemas,
  trustedComponentApis,
} from "./catalog.ts";
import { drawingSize, drawingMembers } from "./diagram.ts";
import { handleTrack, sliderRange } from "./slider.ts";
import { actionPattern } from "./operations.ts";
import { localActions } from "./functions.ts";
import { sourcePath } from "./records.ts";
import {
  admitBindings,
  InvalidBinding,
  writePath,
  type Edited,
  type SurfaceBindings,
} from "./bindings.ts";
import { OPERATION_RESULTS_PATH } from "./surfaceData.ts";
import {
  InvalidInterface,
  InterfaceLimit,
  limits,
  validateStructure,
  validateContentCapacity,
} from "./capacity.ts";

export const FOLLOWUP = "followup";

const writes = new Set(localActions.map((action) => action.name));

function admitExpressions(
  surface: SurfaceModel,
  { id, type, properties }: ComponentModel,
  waiting: Set<string> | undefined,
  reads: Map<string, Set<string>>,
  isEdited?: Edited,
) {
  const write = properties.action?.functionCall;

  function read(path: unknown) {
    if (!waiting || typeof path !== "string") return;
    if (path.startsWith("/")) {
      if (!surface.dataModel.hasPath(path) && !isEdited?.(path)) {
        waiting.add(id);
      }
    } else {
      let paths = reads.get(id);
      if (!paths) reads.set(id, (paths = new Set()));
      paths.add(path);
    }
  }

  function visit(
    value: unknown,
    groupAllowed: boolean,
    optional: boolean,
  ): void {
    if (Array.isArray(value)) {
      for (const item of value) {
        visit(item, groupAllowed, optional);
      }
      return;
    }
    if (!isJSONObject(value)) return;
    if (!optional) read(value["@path"]);
    const call = value["@call"];
    if (typeof call === "string") {
      if (!surface.defaultCatalog?.rendererFunctions.has(call)) {
        throw new InvalidInterface(
          `renderer function is not admitted: ${call}`,
        );
      }
      if (value.catalogId !== undefined && value.catalogId !== CATALOG_ID) {
        throw new InvalidInterface("catalog is not admitted");
      }
      if (writes.has(call) !== (value === write)) {
        throw new InvalidInterface(
          "draft actions require a direct button action",
        );
      }
      if (call === "formatString") {
        // Only the template is syntax. Interpolated values can never supply actions.
        const template = isJSONObject(value.args) && value.args.value;
        if (typeof template !== "string") {
          throw new InvalidInterface(
            "use literal formatString templates with paths only",
          );
        }
        for (const part of new ExpressionParser().parse(template)) {
          if (!isJSONObject(part)) continue;
          if ("call" in part || "@call" in part) {
            throw new InvalidInterface(
              "use literal formatString templates with paths only",
            );
          }
          if (optional) continue;
          if ("path" in part) read(part.path);
          if ("@path" in part) read(part["@path"]);
        }
      }
      if (call === "areComponentsValid") {
        const ids = isJSONObject(value.args) && value.args.componentIds;
        if (!groupAllowed || !Array.isArray(ids)) {
          throw new InvalidInterface("validation must reference input fields");
        }
        for (const field of ids) {
          const target =
            typeof field === "string" && surface.componentsModel.get(field);
          if (waiting && !target && typeof field === "string") {
            waiting.add(id);
            continue;
          }
          if (!target || !fieldValueSchemas.has(target.type)) {
            throw new InvalidInterface(
              "validation must reference input fields",
            );
          }
          read(writePath(target));
        }
      }
    }
    for (const item of Object.values(value)) {
      visit(item, groupAllowed, optional);
    }
  }

  // Button destinations are literal paths, unlike field and selection bindings.
  read(write?.args?.path);
  // A field cannot validate a group containing itself.
  for (const [key, value] of Object.entries(properties)) {
    visit(
      value,
      key !== "@checks" || !fieldValueSchemas.has(type),
      // Step labels are literal. A late detail can explain a choice, but
      // never changes its identity, accessible name, validity or value.
      type === trustedComponentApis.flow.name && key === "steps",
    );
  }
}

export function inspectSurface(state: RendererState, closed: boolean) {
  const ids = state.surfaceIds;
  const surface = ids.length ? state.getSurface(ids[0]!) : undefined;
  if (ids.length > 1 || (closed && !surface)) {
    throw new InvalidInterface("expected one surface per block");
  }
  if (!surface) return;
  if (surface.defaultCatalog?.id !== CATALOG_ID || surface.sendDataModel) {
    throw new InvalidInterface("invalid surface admission");
  }
  const model: unknown = surface.dataModel.get("/");
  if (
    !isJSONObject(model) ||
    Object.keys(model).some((key) => key !== "data" && key !== "draft") ||
    (model.data !== undefined && !isJSONObject(model.data)) ||
    (model.draft !== undefined && !isJSONObject(model.draft))
  ) {
    throw new InvalidInterface("use named data and draft fields");
  }
  if (isJSONObject(model.data) && Object.hasOwn(model.data, "operations")) {
    throw new InvalidInterface(
      `${OPERATION_RESULTS_PATH} holds Runtime results`,
    );
  }
  const components = [...surface.componentsModel.values];
  const contents = [
    model,
    ...components.map((component) => component.properties),
  ];
  if (closed) {
    validateContentCapacity(contents);
  } else {
    validateStructure(contents);
  }
  return surface;
}

export function admitSurface(
  surface: SurfaceModel,
  closed: boolean,
  isEdited?: Edited,
): SurfaceBindings {
  const waiting = closed ? undefined : new Set<string>();
  const reads = new Map<string, Set<string>>();
  const operations = new Set<string>();
  let followup = false;
  const results = new Set<string>();
  // Fixed data cannot become a collection after the graph closes.
  // Operation data and editable fields can still arrive or change.
  const checkRows = (rows: unknown, id: string) => {
    const path = sourcePath(rows);
    if (
      path?.startsWith("/data/") &&
      !path.startsWith(OPERATION_RESULTS_PATH + "/") &&
      !Array.isArray(surface.dataModel.get(path))
    ) {
      if (waiting) {
        waiting.add(id);
        return;
      }
      throw new InvalidBinding(
        "row sources under /data must contain a literal array; name calculations separately",
      );
    }
  };
  let drawingBudget = limits.jsonNodes;
  for (const component of surface.componentsModel.values) {
    const { id, type, properties } = component;
    if (type === trustedComponentApis.operationResult.name) {
      results.add(properties.actionId);
    }
    if (properties.rows !== undefined) checkRows(properties.rows, id);
    if (
      type === trustedComponentApis.plot.name &&
      properties.referenceX !== undefined &&
      properties.selection
    ) {
      throw new InvalidBinding(
        "a fixed reference and an editable selection cannot share a plot",
      );
    }
    if (type === trustedComponentApis.button.name) {
      const child = surface.componentsModel.get(properties.child);
      if (waiting && !child) {
        waiting.add(id);
      } else if (
        child?.type === trustedComponentApis.icon.name &&
        (!child.properties.label ||
          (typeof child.properties.label === "string" &&
            !child.properties.label.trim()))
      ) {
        throw new InvalidInterface("button icons require a label");
      }
    }
    if (type === trustedComponentApis.slider.name) {
      const { handle, playback, steps } = properties;
      const range = sliderRange(properties.min ?? 0, properties.max, steps);
      if (!range) {
        throw new InvalidInterface(
          "slider divisions must span a finite, increasing range",
        );
      }
      if (playback && !steps) {
        throw new InvalidBinding("playback needs a discrete slider");
      }
      const target =
        properties.diagram && surface.componentsModel.get(properties.diagram);
      if (handle && (target || closed || !properties.diagram)) {
        if (!target) {
          throw new InvalidBinding("a slider handle requires a diagram");
        }
        const { width, height } = target.properties;
        const { axis, start, end, cross } = handleTrack(handle, range);
        const limit = axis === "y" ? height : width;
        if (
          (axis === "radius" && range.min < 0) ||
          Math.fround(start) === Math.fround(end) ||
          Math.min(start, end) < 0 ||
          Math.max(start, end) > limit ||
          cross < 0 ||
          cross > (axis === "y" ? width : height)
        ) {
          throw new InvalidBinding(
            "the full handle range must fit inside the diagram",
          );
        }
      }
    }
    if (
      type === trustedComponentApis.numberField.name &&
      properties.min > properties.max
    ) {
      throw new InvalidInterface("minimum count must not exceed maximum");
    }
    if (
      type === trustedComponentApis.dateTimeInput.name &&
      !properties.enableDate &&
      !properties.enableTime
    ) {
      throw new InvalidInterface("date or time must be enabled");
    }
    if (type === trustedComponentApis.diagram.name) {
      const keys = new Set<string>();
      let repeatedTarget = false;
      drawingBudget -= drawingSize(properties.shapes, (rows) => {
        checkRows(rows, id);
        if (Array.isArray(rows)) return rows.length;
        const path = isJSONObject(rows) && rows["@path"];
        if (typeof path !== "string" || !path.startsWith("/data/")) return 0;
        const data = surface.dataModel.get(path);
        return Array.isArray(data) ? data.length : 0;
      });
      if (drawingBudget < 0) {
        throw new InterfaceLimit("expanded drawing exceeds display capacity");
      }
      for (const { shape, keyedParent } of drawingMembers(properties.shapes)) {
        if (shape.kind === "repeat") {
          if (!(
            shape.xField ||
            shape.yField ||
            shape.rotateField ||
            shape.scaleField
          )) {
            throw new InvalidBinding(
              "a repeat needs at least one transform field",
            );
          }
          if (shape.keyField || shape.labelField) {
            if (
              keyedParent ||
              !properties.selection ||
              !shape.keyField ||
              !shape.labelField
            ) {
              throw new InvalidBinding(
                "selectable instances need a key field, a label field and a selection",
              );
            }
            repeatedTarget = true;
          }
          continue;
        }
        if (
          "fill" in shape &&
          shape.fill === "none" &&
          shape.stroke === "none"
        ) {
          throw new InvalidInterface("an area needs a visible fill or outline");
        }
        if (shape.key === undefined) continue;
        if (
          keyedParent ||
          !properties.selection ||
          keys.has(shape.key) ||
          !shape.label
        ) {
          throw new InvalidInterface(
            "selectable shapes need a selection, a label and a unique, non-nested key",
          );
        }
        keys.add(shape.key);
      }
      if (properties.selection && !keys.size && !repeatedTarget) {
        throw new InvalidInterface("diagram selection needs a keyed shape");
      }
    }
    if (properties.action !== undefined) {
      const action = ActionSchema.safeParse(properties.action);
      if (!action.success) {
        throw new InvalidInterface("invalid component action", action.error);
      }
      if ("event" in action.data) {
        const { name, userMessage, context } = action.data.event;
        if (name === FOLLOWUP) {
          if (
            userMessage === undefined ||
            (typeof userMessage === "string" && !userMessage.trim()) ||
            (context !== undefined &&
              (Object.hasOwn(context, "message") ||
                Object.hasOwn(context, "userMessage")))
          ) {
            throw new InvalidInterface(
              "followup requires a single message in userMessage",
            );
          }
          followup = true;
        } else {
          if (!actionPattern.test(name) || userMessage !== undefined) {
            throw new InvalidInterface(
              "expected an installed operation with input only",
            );
          }
          operations.add(name);
        }
      }
    }
    admitExpressions(surface, component, waiting, reads, isEdited);
  }
  for (const id of results) {
    if (closed && !operations.has(id)) {
      throw new InvalidBinding("a result requires a matching operation button");
    }
  }
  if (operations.size > limits.operations) {
    throw new InterfaceLimit("too many operations");
  }
  return {
    ...admitBindings(surface, waiting, reads, isEdited),
    closed,
    operations:
      closed && (followup || operations.size) ? operations : undefined,
  };
}
