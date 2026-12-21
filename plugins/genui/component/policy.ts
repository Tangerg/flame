import type { SurfaceModel } from "@a2ui/web_core";
import { ActionSchema } from "@a2ui/web_core/v1_0";
import { canonicalJSON, isJSONObject, projectNumbers } from "@frame/sdk/json";
import {
  CATALOG_ID,
  trustedComponentApis,
  catalog,
} from "../contracts/catalog";
import { actionPattern } from "../contracts/operations";
import { OPERATION_RESULTS_PATH } from "../contracts/surfaceData";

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

// Editable controls write only below /draft, the surface's own state.
function assertDraftBinding(value: unknown): void {
  const path =
    isJSONObject(value) && "@path" in value ? value["@path"] : undefined;
  if (typeof path !== "string" || !/^\/draft\/[^/]/.test(path))
    throw new InvalidInterface("editable values must bind below /draft");
}

function admitRendererFunction(name: string, catalogId: unknown): void {
  if (!catalog.rendererFunctions.has(name))
    throw new InvalidInterface(`renderer function is not admitted: ${name}`);
  if (catalogId !== undefined && catalogId !== CATALOG_ID)
    throw new InvalidInterface("catalog is not admitted");
}

function admitExpressions(value: unknown): void {
  if (Array.isArray(value)) {
    value.forEach(admitExpressions);
    return;
  }
  if (!isJSONObject(value)) return;
  const call = value["@call"];
  if (typeof call === "string") admitRendererFunction(call, value.catalogId);
  Object.values(value).forEach(admitExpressions);
}

function admitComponent(
  type: string,
  component: Record<string, unknown>,
  operations: Set<string>,
): void {
  if (
    type === trustedComponentApis.textField.name ||
    type === trustedComponentApis.checkbox.name ||
    type === trustedComponentApis.slider.name
  )
    assertDraftBinding(component.value);
  if (component.action !== undefined) {
    const action = ActionSchema.safeParse(component.action);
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
    if ("functionCall" in action.data) {
      // A2UI evaluates the unprefixed name within an explicit function action.
      const { "@call": expression, call, catalogId } = action.data.functionCall;
      if (expression === undefined && call !== undefined)
        admitRendererFunction(call, catalogId);
    }
  }
  admitExpressions(component);
}

// Check the processor's current graph. Provisional Express updates can replace
// a component many times, so limits and actions must not depend on chunking.
export function admitSurface(surface: SurfaceModel): ReadonlySet<string> {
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
  for (const component of components)
    admitComponent(component.type, component.properties, operations);
  if (operations.size > limits.operations)
    throw new InvalidInterface("too many operations");
  return operations;
}
