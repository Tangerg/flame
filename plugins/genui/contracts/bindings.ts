import type { ComponentModel, SurfaceModel } from "@a2ui/web_core";
import { isJSONObject } from "@frame/sdk/json";
import { fieldValueSchemas } from "./catalog.ts";
import { InvalidInterface, InterfaceLimit, limits } from "./capacity.ts";
import { draftListPath, listActions, resetDraft } from "./functions.ts";
import { recordKeys } from "./records.ts";
import { isDraftPath } from "./surfaceData.ts";

export class InvalidBinding extends InvalidInterface {}

const listWrites = new Set(listActions.map((action) => action.name));

export function listAction(action: unknown) {
  if (!isJSONObject(action) || !isJSONObject(action.functionCall)) return;
  const name = action.functionCall["@call"];
  if (typeof name === "string" && listWrites.has(name)) return name;
}

export function writePath({
  type,
  properties,
}: ComponentModel): string | undefined {
  if (fieldValueSchemas.has(type)) return properties.value?.["@path"];
  if (properties.selection) return properties.selection.value?.["@path"];
  return properties.action?.functionCall?.args?.path;
}

export type DraftRow = { list: string; id: string };
export type Edited = (path: string, row?: DraftRow) => boolean;

export interface SurfaceBindings {
  closed: boolean;
  keyedLists: ReadonlyMap<string, ReadonlyMap<string | number, number>>;
  ready: ReadonlyMap<string, ReadonlySet<string>>;
  isReady(id: string, scope: string): boolean;
  operations?: ReadonlySet<string>;
}

// A template can precede every action on its list. Discover keys from the
// declared records themselves so a later button never changes their identity.
function indexLists(surface: SurfaceModel, closed: boolean) {
  const lists = new Set<string>();
  const required = new Set<string>();
  for (const { properties } of surface.componentsModel.values) {
    if (isJSONObject(properties.children)) {
      const path = draftListPath.safeParse(properties.children.path);
      if (path.success) lists.add(path.data);
    }
    if (!listAction(properties.action)) continue;
    const path = draftListPath.safeParse(
      properties.action.functionCall.args?.path,
    );
    if (!path.success) {
      throw new InvalidBinding(
        "list operations require a top-level draft list",
      );
    }
    lists.add(path.data);
    required.add(path.data);
  }
  const keyed = new Map<string, ReadonlyMap<string | number, number>>();
  for (const list of lists) {
    const items = surface.dataModel.get<unknown>(list);
    const keys = Array.isArray(items)
      ? recordKeys(items, { field: "id" })
      : undefined;
    if (keys) {
      keyed.set(list, keys);
    } else if (required.has(list)) {
      if (closed) {
        throw new InvalidBinding("editable lists require unique string ids");
      }
      keyed.set(list, new Map());
    }
  }
  return keyed;
}

type Scope = "root" | "readonly" | "draft" | { list: string };

/**
 * A reused template can be reached from different scopes, even through
 * an empty list. Validate its destinations independently of actual rows.
 */
export function admitBindings(
  surface: SurfaceModel,
  waiting: Set<string> | undefined,
  reads: ReadonlyMap<string, ReadonlySet<string>>,
  isEdited?: Edited,
) {
  const graph = surface.componentsModel;
  const model = surface.dataModel;
  const keyedLists = indexLists(surface, !waiting);
  const ready = new Map<string, Set<string>>();
  const visited = new Set<string>();
  let budget = limits.jsonNodes;

  function visit(id: string, scope: Scope) {
    const component = graph.get(id);
    if (!component) return;
    const key = JSON.stringify([id, scope]);
    if (visited.has(key)) return;
    visited.add(key);
    const props = component.properties;
    const field = fieldValueSchemas.get(component.type);
    const list = listAction(props.action);
    const reset = props.action?.functionCall?.["@call"] === resetDraft.name;
    const path = writePath(component);
    function validDefault(value: unknown) {
      // Only the literal arm of the catalog schema is a valid default.
      if (
        field &&
        value != null &&
        (isJSONObject(value) || !field.safeParse(value).success)
      ) {
        if (!waiting) throw new InvalidBinding("invalid field default");
        return false;
      }
      return true;
    }
    if (
      field ||
      props.selection ||
      (props.action?.functionCall && !list && !reset)
    ) {
      if (typeof path !== "string" || !path || path === ".") {
        throw new InvalidBinding("expected an editable field");
      }
      if (path.startsWith("/")) {
        if (!isDraftPath(path)) {
          throw new InvalidBinding("editable values must bind below /draft");
        }
        if (keyedLists.has(path.split("/", 3).join("/"))) {
          throw new InvalidBinding("edit keyed items through a list template");
        }
        if (!validDefault(model.get(path))) waiting?.add(id);
        if (waiting) {
          // A numeric position can refer to a different row on the next update.
          for (
            let end = path.indexOf("/", 7);
            end >= 0;
            end = path.indexOf("/", end + 1)
          ) {
            if (Array.isArray(model.get(path.slice(0, end)))) waiting.add(id);
          }
        }
      } else if (
        scope === "root" ||
        scope === "readonly" ||
        (typeof scope === "object" && path.split("/")[0] === "id")
      ) {
        throw new InvalidBinding("expected an editable draft field");
      }
    }

    function allow(at: string) {
      let scopes = ready.get(id);
      if (!scopes) ready.set(id, (scopes = new Set()));
      scopes.add(at);
    }
    const relative = reads.get(id);
    const fields = relative && Array.from(relative);
    const complete =
      !waiting?.has(id) &&
      !list &&
      !reset &&
      (!props.child ||
        (graph.has(props.child) &&
          !waiting?.has(props.child) &&
          !reads.has(props.child)));
    if (waiting && complete && scope === "root" && !relative) allow("/");
    const rowField = field && path && !path.includes("/") ? path : undefined;
    const reading = !field && !props.selection && !props.action;
    if (
      typeof scope === "object" &&
      (rowField || (waiting && complete && reading))
    ) {
      const { list } = scope;
      for (const [key, index] of keyedLists.get(list)!) {
        if (--budget < 0) {
          throw new InterfaceLimit("expanded fields exceed display capacity");
        }
        const at = list + "/" + index;
        if (rowField && !validDefault(model.get(at + "/" + rowField))) continue;
        if (!waiting || !complete || typeof key !== "string") continue;
        const row = { list, id: key };
        if (
          !fields ||
          fields.every(
            (read) =>
              read === "." ||
              model.hasPath(at + "/" + read) ||
              isEdited?.(read, row),
          )
        ) {
          allow(at);
        }
      }
    }

    const template = props.children;
    if (isJSONObject(template) && typeof template.path === "string") {
      const path = template.path;
      if (path.includes("//") || path.endsWith("/")) {
        throw new InvalidBinding("expected a canonical template path");
      }
      if (path.startsWith("/")) {
        const list = path.split("/", 3).join("/");
        if (keyedLists.has(list) && path !== list) {
          throw new InvalidBinding(
            "bind nested lists relative to a keyed item",
          );
        }
        scope = keyedLists.has(path)
          ? { list: path }
          : isDraftPath(path)
            ? "draft"
            : "readonly";
      } else if (scope === "root") {
        scope = "readonly";
      } else if (path !== "." && typeof scope === "object") {
        scope = "draft";
      }
    }
    for (const child of graph.getChildIds(id)) {
      visit(child, scope);
    }
  }

  visit(surface.rootId, "root");
  return {
    keyedLists,
    ready,
    isReady(id: string, scope: string) {
      return !waiting || ready.get(id)?.has(scope) === true;
    },
  };
}
