import type { SurfaceModel } from "@a2ui/web_core";
import { ActionSchema } from "@a2ui/web_core/v1_0";
import { isJSONObject } from "@frame/sdk/json";
import { CATALOG_ID, fieldNames, trustedComponentApis } from "./catalog.ts";
import { actionPattern } from "./operations.ts";
import { draftListPath, listActions, localActions } from "./functions.ts";
import { recordKeys, sourcePath } from "./records.ts";
import { isDraftPath, OPERATION_RESULTS_PATH } from "./surfaceData.ts";
import {
  InvalidInterface,
  InterfaceLimit,
  limits,
  validateStructure,
  validateContentCapacity,
} from "./capacity.ts";

export const BUILTIN_ACTIONS = {
  followup: "followup",
  resetDraft: "resetDraft",
} as const;

const writes = new Set(localActions.map((action) => action.name));
const listWrites = new Set(listActions.map((action) => action.name));

export function listAction(action: unknown) {
  if (!isJSONObject(action) || !isJSONObject(action.functionCall)) return;
  const fn = action.functionCall;
  const name = fn["@call"] ?? fn.call;
  if (typeof name === "string" && listWrites.has(name)) return name;
}

export function externalAction(action: unknown) {
  if (!isJSONObject(action) || !isJSONObject(action.event)) return;
  const { name } = action.event;
  if (typeof name === "string" && name !== BUILTIN_ACTIONS.resetDraft)
    return name;
}

function admitExpressions(
  value: unknown,
  surface: SurfaceModel,
  write: unknown,
  groupAllowed = true,
): void {
  if (Array.isArray(value)) {
    for (const item of value)
      admitExpressions(item, surface, write, groupAllowed);
    return;
  }
  if (!isJSONObject(value)) return;
  const call = value["@call"] ?? (value === write ? value.call : undefined);
  if (typeof call === "string") {
    if (!surface.defaultCatalog?.rendererFunctions.has(call))
      throw new InvalidInterface(`renderer function is not admitted: ${call}`);
    if (value.catalogId !== undefined && value.catalogId !== CATALOG_ID)
      throw new InvalidInterface("catalog is not admitted");
    if (writes.has(call) !== (value === write))
      throw new InvalidInterface(
        "draft actions require a direct button action",
      );
    if (call === "areComponentsValid") {
      const ids = isJSONObject(value.args) && value.args.componentIds;
      if (
        !groupAllowed ||
        !Array.isArray(ids) ||
        ids.some((id) => {
          const target =
            typeof id === "string" && surface.componentsModel.get(id);
          return !target || !fieldNames.has(target.type);
        })
      )
        throw new InvalidInterface("validation must reference input fields");
    }
  }
  for (const item of Object.values(value))
    admitExpressions(item, surface, write, groupAllowed);
}

export class InvalidBinding extends InvalidInterface {}

function listTargets(surface: SurfaceModel) {
  const targets = new Set<string>();
  for (const { properties } of surface.componentsModel.values) {
    if (!listAction(properties.action)) continue;
    const path = draftListPath.safeParse(
      properties.action.functionCall.args?.path,
    );
    if (!path.success)
      throw new InvalidBinding(
        "list operations require a top-level draft list",
      );
    if (targets.has(path.data)) continue;
    const items = surface.dataModel.get<unknown>(path.data);
    if (!Array.isArray(items) || !recordKeys(items, { field: "id" }))
      throw new InvalidBinding("editable lists require unique string ids");
    targets.add(path.data);
  }
  return targets;
}

// A reused template can be reached from different scopes, even through
// an empty list. A keyed list owns its structure and its immutable ids.
function admitBindings(surface: SurfaceModel) {
  const graph = surface.componentsModel;
  const targets = listTargets(surface);
  type Scope = "readonly" | "draft" | "keyed";
  const visited = new Set<string>();
  function visit(id: string, scope: Scope) {
    const component = graph.get(id);
    if (!component) return;
    const key = JSON.stringify([id, scope]);
    if (visited.has(key)) return;
    visited.add(key);
    const props = component.properties;
    function check(path: unknown) {
      if (typeof path !== "string" || !path || path === ".")
        throw new InvalidBinding("expected an editable field");
      if (path.startsWith("/")) {
        if (!isDraftPath(path))
          throw new InvalidBinding("editable values must bind below /draft");
        if (targets.has(path.split("/", 3).join("/")))
          throw new InvalidBinding("edit keyed items through a list template");
      } else if (
        scope === "readonly" ||
        (scope === "keyed" && path.split("/")[0] === "id")
      ) {
        throw new InvalidBinding("expected an editable draft field");
      }
    }
    if (fieldNames.has(component.type)) check(props.value?.["@path"]);
    if (props.selection !== undefined) check(props.selection.value?.["@path"]);
    const fn = props.action?.functionCall;
    if (fn && !listAction(props.action)) check(fn.args?.path);
    const template = props.children;
    if (isJSONObject(template) && typeof template.path === "string") {
      const path = template.path;
      if (path.includes("//") || path.endsWith("/"))
        throw new InvalidBinding("expected a canonical template path");
      if (path.startsWith("/")) {
        const list = path.split("/", 3).join("/");
        if (targets.has(list) && path !== list)
          throw new InvalidBinding(
            "bind nested lists relative to a keyed item",
          );
        scope = targets.has(path)
          ? "keyed"
          : isDraftPath(path)
            ? "draft"
            : "readonly";
      } else if (path !== "." && scope === "keyed") scope = "draft";
    }
    for (const child of graph.getChildIds(id)) visit(child, scope);
  }
  visit(surface.rootId, "readonly");
  return targets;
}

export interface SurfaceBindings {
  keyedLists: ReadonlySet<string>;
  hasChecks: boolean;
  operations?: ReadonlySet<string>;
}

// Only a sealed graph can authorize edits and actions. Previews have the
// same resource limits but can still contain forward references.
export function admitSurface(
  surfaces: ReadonlyMap<string, SurfaceModel>,
  closed: boolean,
): SurfaceBindings | undefined {
  const surface = surfaces.values().next().value;
  if (surfaces.size > 1 || (closed && !surface))
    throw new InvalidInterface("expected one surface per block");
  if (!surface) return;
  if (surface.defaultCatalog?.id !== CATALOG_ID || surface.sendDataModel)
    throw new InvalidInterface("invalid surface admission");
  const model: unknown = surface.dataModel.get("/");
  if (
    !isJSONObject(model) ||
    Object.keys(model).some((key) => key !== "data" && key !== "draft") ||
    (model.data !== undefined && !isJSONObject(model.data)) ||
    (model.draft !== undefined && !isJSONObject(model.draft))
  )
    throw new InvalidInterface("use named data and draft fields");
  if (isJSONObject(model.data) && Object.hasOwn(model.data, "operations"))
    throw new InvalidInterface(
      `${OPERATION_RESULTS_PATH} holds Runtime results`,
    );
  const components = [...surface.componentsModel.values];
  const contents = [
    model,
    ...components.map((component) => component.properties),
  ];
  if (!closed) {
    validateStructure(contents);
    return;
  }
  validateContentCapacity(contents);
  const operations = new Set<string>();
  let followup = false;
  const results = new Set<string>();
  // Fixed data cannot become a collection after the graph closes.
  // Operation data and editable fields can still arrive or change.
  const checkRows = (rows: unknown) => {
    const path = sourcePath(rows);
    if (
      path?.startsWith("/data/") &&
      !path.startsWith(OPERATION_RESULTS_PATH + "/") &&
      !Array.isArray(surface.dataModel.get(path))
    )
      throw new InvalidBinding(
        "row sources under /data must contain a literal array; name calculations separately",
      );
  };
  let hasChecks = false;
  for (const { type, properties } of components) {
    if (properties["@checks"]?.length) hasChecks = true;
    if (type === trustedComponentApis.operationResult.name)
      results.add(properties.actionId);
    if (properties.rows !== undefined) checkRows(properties.rows);
    if (type === trustedComponentApis.slider.name) {
      const span = properties.max - (properties.min ?? 0);
      if (!(span > 0) || !Number.isFinite(span))
        throw new InvalidInterface(
          "slider maximum must exceed its minimum by a finite amount",
        );
      const { handle, playback, steps } = properties;
      if (
        playback &&
        (!Number.isSafeInteger(steps) || steps < 1 || span / steps === 0)
      )
        throw new InvalidBinding("playback needs a discrete slider");
      const target =
        properties.diagram && surface.componentsModel.get(properties.diagram);
      if (
        properties.diagram &&
        target?.type !== trustedComponentApis.diagram.name
      )
        throw new InvalidBinding("slider diagram must reference a Diagram");
      if (handle) {
        if (!target)
          throw new InvalidBinding("a slider handle requires a diagram");
        const min = properties.min ?? 0;
        const scale = handle.scale ?? 1;
        const { width, height } = target.properties;
        const vertical = handle.axis === "y";
        const offset = vertical ? handle.y : handle.x;
        const limit = vertical ? height : width;
        const fixed = vertical ? handle.x : handle.y;
        if (
          (handle.axis === "radius" && min < 0) ||
          offset + min * scale < 0 ||
          offset + properties.max * scale > limit ||
          fixed < 0 ||
          fixed > (vertical ? width : height)
        )
          throw new InvalidBinding(
            "the full handle range must fit inside the diagram",
          );
      }
    }
    if (
      type === trustedComponentApis.numberField.name &&
      properties.min > properties.max
    )
      throw new InvalidInterface("minimum count must not exceed maximum");
    if (
      type === trustedComponentApis.dateTimeInput.name &&
      !properties.enableDate &&
      !properties.enableTime
    )
      throw new InvalidInterface("date or time must be enabled");
    if (type === trustedComponentApis.diagram.name) {
      const keys = new Set<string>();
      for (const shape of properties.shapes) {
        if (shape.kind === "trace") checkRows(shape.rows);
        if (shape.key === undefined) continue;
        if (!properties.selection || keys.has(shape.key) || !shape.label)
          throw new InvalidInterface(
            "selectable shapes need a selection, a label and a unique key",
          );
        keys.add(shape.key);
      }
      if (properties.selection && !keys.size)
        throw new InvalidInterface("diagram selection needs a keyed shape");
    }
    if (properties.action !== undefined) {
      const action = ActionSchema.safeParse(properties.action);
      if (!action.success)
        throw new InvalidInterface("invalid component action", action.error);
      const id = externalAction(action.data);
      if (id === BUILTIN_ACTIONS.followup) followup = true;
      else if (id !== undefined) {
        if (!actionPattern.test(id))
          throw new InvalidInterface("unknown interface action");
        operations.add(id);
      }
    }
    // A field cannot validate a group containing itself.
    for (const [key, value] of Object.entries(properties)) {
      admitExpressions(
        value,
        surface,
        properties.action?.functionCall,
        key !== "@checks" || !fieldNames.has(type),
      );
    }
  }
  for (const id of results)
    if (!operations.has(id))
      throw new InvalidBinding("a result requires a matching operation button");
  if (operations.size > limits.operations)
    throw new InterfaceLimit("too many operations");
  return {
    keyedLists: admitBindings(surface),
    hasChecks,
    operations: followup || operations.size ? operations : undefined,
  };
}
