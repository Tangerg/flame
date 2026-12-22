import type { SurfaceModel } from "@a2ui/web_core";
import { ActionSchema } from "@a2ui/web_core/v1_0";
import { canonicalJSON, isJSONObject, projectNumbers } from "@frame/sdk/json";
import { CATALOG_ID, fieldNames, catalog } from "../contracts/catalog";
import { actionPattern } from "../contracts/operations";
import { localActions } from "../contracts/functions";
import { isDraftPath, OPERATION_RESULTS_PATH } from "../contracts/surfaceData";

export class InvalidInterface extends Error {
  constructor(message: string, cause?: unknown) {
    super(message, { cause });
  }
}

export const BUILTIN_ACTIONS = {
  followup: "followup",
  resetDraft: "resetDraft",
} as const;
const builtinActionNames: ReadonlySet<string> = new Set(
  Object.values(BUILTIN_ACTIONS),
);

export const limits = {
  bytes: 512 * 1024,
  operations: 32,
  jsonNodes: 20_000,
  jsonDepth: 48,
  followupBytes: 16 * 1024,
};

export function validateContentCapacity(value: unknown): void {
  let nodes = 0;
  function visit(item: unknown, depth: number) {
    if (++nodes > limits.jsonNodes || depth > limits.jsonDepth)
      throw new InvalidInterface("interface exceeds structural capacity");
    if (Array.isArray(item)) item.forEach((child) => visit(child, depth + 1));
    else if (isJSONObject(item))
      Object.values(item).forEach((child) => visit(child, depth + 1));
  }
  visit(value, 0);
  if (
    new TextEncoder().encode(canonicalJSON(projectNumbers(value))).byteLength >
    limits.bytes
  )
    throw new InvalidInterface("interface exceeds content capacity");
}

const writes = new Set(localActions.map((action) => action.name));

export function buttonAction(action: unknown) {
  if (isJSONObject(action)) {
    if ("functionCall" in action) return "write";
    if (
      isJSONObject(action.event) &&
      action.event.name === BUILTIN_ACTIONS.resetDraft
    )
      return "reset";
  }
  return "external";
}

function admitExpressions(
  value: unknown,
  surface: SurfaceModel,
  write: unknown,
  closed: boolean,
  groupAllowed = true,
): void {
  if (Array.isArray(value)) {
    for (const item of value)
      admitExpressions(item, surface, write, closed, groupAllowed);
    return;
  }
  if (!isJSONObject(value)) return;
  const call = value["@call"] ?? (value === write ? value.call : undefined);
  if (typeof call === "string") {
    if (!catalog.rendererFunctions.has(call))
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
          return target ? !fieldNames.has(target.type) : closed;
        })
      )
        throw new InvalidInterface("validation must reference input fields");
    }
  }
  for (const item of Object.values(value))
    admitExpressions(item, surface, write, closed, groupAllowed);
}

// Templates can be shared by read-only and editable lists. Verify each reachable
// scope independently, even when the list is empty at admission.
function admitBindings(surface: SurfaceModel) {
  const graph = surface.componentsModel;
  const visited = new Set<string>();
  function visit(id: string, insideDraft: boolean) {
    const component = graph.get(id);
    if (!component) return;
    const key = JSON.stringify([id, insideDraft]);
    if (visited.has(key)) return;
    visited.add(key);
    const props = component.properties;
    const writable = (path: string) =>
      path.startsWith("/") ? isDraftPath(path) : insideDraft;
    function check(path: unknown) {
      if (typeof path !== "string" || !path || !writable(path))
        throw new InvalidInterface("editable values must bind below /draft");
    }
    if (fieldNames.has(component.type)) check(props.value?.["@path"]);
    if (props.keyField !== undefined || props.selected !== undefined) {
      if (!props.keyField)
        throw new InvalidInterface("selection requires a row key");
      check(props.selected?.["@path"]);
    }
    if (props.action?.functionCall) check(props.action.functionCall.args?.path);
    const template = props.children;
    const scope =
      isJSONObject(template) && typeof template.path === "string"
        ? writable(template.path)
        : insideDraft;
    for (const child of graph.getChildIds(id)) visit(child, scope);
  }
  visit(surface.rootId, false);
}

// Check the processor's current graph. Provisional Express updates can replace
// a component many times, so limits and actions must not depend on chunking.
export function admitSurface(
  surface: SurfaceModel,
  closed: boolean,
): ReadonlySet<string> {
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
  validateContentCapacity([
    model,
    ...components.map((component) => component.properties),
  ]);
  const operations = new Set<string>();
  for (const { type, properties } of components) {
    if (properties.action !== undefined) {
      const action = ActionSchema.safeParse(properties.action);
      if (!action.success)
        throw new InvalidInterface("invalid component action", action.error);
      if (
        "event" in action.data &&
        !builtinActionNames.has(action.data.event.name)
      ) {
        const id = action.data.event.name;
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
        closed,
        key !== "@checks" || !fieldNames.has(type),
      );
    }
  }
  admitBindings(surface);
  if (operations.size > limits.operations)
    throw new InvalidInterface("too many operations");
  return operations;
}
