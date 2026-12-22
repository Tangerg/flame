import type { SurfaceModel } from "@a2ui/web_core";
import { ActionSchema } from "@a2ui/web_core/v1_0";
import { isJSONObject, stringifyJSON } from "@frame/sdk/json";
import {
  CATALOG_ID,
  fieldNames,
  catalog,
  trustedComponentApis,
} from "./catalog.ts";
import { actionPattern } from "./operations.ts";
import { localActions } from "./functions.ts";
import { isDraftPath, OPERATION_RESULTS_PATH } from "./surfaceData.ts";

export class InvalidInterface extends Error {
  constructor(message: string, cause?: unknown) {
    super(message, { cause });
  }
}

export const BUILTIN_ACTIONS = {
  followup: "followup",
  resetDraft: "resetDraft",
} as const;

export const limits = {
  bytes: 512 * 1024,
  horizontalSpace: 1024,
  operations: 32,
  jsonNodes: 20_000,
  jsonDepth: 48,
  followupBytes: 16 * 1024,
};

const encoder = new TextEncoder();

export class ExpressSource {
  #text = "";
  #bytes = 0;
  #spacing = 0;

  get text() {
    return this.#text;
  }

  extend(text: string) {
    const previous = this.#text;
    this.#text = text;
    if (text.length > limits.bytes)
      throw new InvalidInterface("interface exceeds content capacity");
    const suffix = text.slice(previous.length);
    this.#bytes += encoder.encode(suffix).byteLength;
    // UTF-8 uses four bytes for a pair but three for each isolated half.
    if (/^[\uDC00-\uDFFF]/.test(suffix) && /[\uD800-\uDBFF]$/.test(previous))
      this.#bytes -= 2;
    if (this.#bytes > limits.bytes)
      throw new InvalidInterface("interface exceeds content capacity");

    // The SDK scans horizontal gaps even in unwrapped input. Bound the work
    // before each feed without rewriting whitespace in literal strings.
    for (let i = 0; i < suffix.length; i++) {
      this.#spacing =
        suffix[i] === " " || suffix[i] === "\t" ? this.#spacing + 1 : 0;
      if (this.#spacing > limits.horizontalSpace)
        throw new InvalidInterface(
          "interface exceeds horizontal spacing limit",
        );
    }
    return suffix;
  }
}

function validateStructure(value: unknown): void {
  let nodes = 0;
  function visit(item: unknown, depth: number) {
    if (++nodes > limits.jsonNodes || depth > limits.jsonDepth)
      throw new InvalidInterface("interface exceeds structural capacity");
    if (Array.isArray(item)) item.forEach((child) => visit(child, depth + 1));
    else if (isJSONObject(item))
      Object.values(item).forEach((child) => visit(child, depth + 1));
  }
  visit(value, 0);
}

export function validateContentCapacity(value: unknown): void {
  validateStructure(value);
  let content: string;
  try {
    content = stringifyJSON(value);
  } catch (cause) {
    if (cause instanceof TypeError || cause instanceof SyntaxError)
      throw new InvalidInterface("interface requires exact JSON values", cause);
    throw cause;
  }
  if (encoder.encode(content).byteLength > limits.bytes)
    throw new InvalidInterface("interface exceeds content capacity");
}

const writes = new Set(localActions.map((action) => action.name));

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
          return !target || !fieldNames.has(target.type);
        })
      )
        throw new InvalidInterface("validation must reference input fields");
    }
  }
  for (const item of Object.values(value))
    admitExpressions(item, surface, write, groupAllowed);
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

// Only a sealed graph can authorize edits and actions. Previews have the
// same resource limits but can still contain forward references.
export function admitSurface(
  surfaces: ReadonlyMap<string, SurfaceModel>,
  closed: boolean,
) {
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
  for (const { type, properties } of components) {
    if (
      type === trustedComponentApis.dateTimeInput.name &&
      !properties.enableDate &&
      !properties.enableTime
    )
      throw new InvalidInterface("date or time must be enabled");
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
  admitBindings(surface);
  if (operations.size > limits.operations)
    throw new InvalidInterface("too many operations");
  return followup || operations.size ? operations : undefined;
}
