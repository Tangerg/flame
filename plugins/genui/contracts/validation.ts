import {
  computed,
  createFunctionImplementation,
  extractRefFields,
  getValue,
  isComponentNode,
  peekValue,
  setValue,
  signal,
  type ComponentContext,
  type ComponentNode,
  type DataModel,
} from "@a2ui/web_core";
import { z } from "zod3";

function fieldKey(id: string, scope: string) {
  return JSON.stringify([id, scope]);
}

// Read the renderer's own nodes, including fields in unmounted tab panels.
// Following schema references keeps arbitrary row data out of the traversal.
function indexNodes(root: ComponentNode | undefined) {
  const nodes = new Map<string, ComponentNode>();
  function visit(value: unknown) {
    if (isComponentNode(value)) {
      if (value.isPlaceholder) return;
      nodes.set(fieldKey(value.componentId, value.dataPath), value);
      for (const key of extractRefFields(value.impl?.schema).keys())
        visit(getValue(value.props)[key]);
    } else if (Array.isArray(value)) value.forEach(visit);
    else if (value && typeof value === "object")
      Object.values(value).forEach(visit);
  }
  visit(root);
  return nodes;
}

function createValidation() {
  const root = signal<ComponentNode | undefined>(undefined);
  return {
    root,
    nodes: computed(() => indexNodes(getValue(root))),
    invalidEdits: signal<readonly { field: string; scope: string }[]>([]),
  };
}

const validation = new WeakMap<
  DataModel,
  ReturnType<typeof createValidation>
>();

function form(model: DataModel) {
  let state = validation.get(model);
  if (!state) {
    state = createValidation();
    validation.set(model, state);
  }
  return state;
}

export function bindFields(model: DataModel, node: ComponentNode) {
  const { root } = form(model);
  setValue(root, node);
  return () => setValue(root, undefined);
}

// A browser can hold unfinished input while the model still holds the last
// accepted value. Each editor owns just its own pending rejection.
export function rejectEdit({ dataContext, componentModel }: ComponentContext) {
  const { invalidEdits } = form(dataContext.dataModel);
  const edit = {
    field: fieldKey(componentModel.id, dataContext.path),
    scope: dataContext.path,
  };
  setValue(invalidEdits, [...peekValue(invalidEdits), edit]);
  return () =>
    setValue(
      invalidEdits,
      peekValue(invalidEdits).filter((item) => item !== edit),
    );
}

export function hasUnfinishedEdit(model: DataModel, list: string) {
  return peekValue(form(model).invalidEdits).some(({ scope }) =>
    scope.startsWith(list + "/"),
  );
}

export const groupValidation = createFunctionImplementation(
  {
    name: "areComponentsValid",
    returnType: "boolean",
    description:
      "Check the named inputs in the current data scope, including unfinished edits. Use their IDs as strings.",
    schema: z.object({ componentIds: z.array(z.string()).min(1) }).strict(),
  },
  ({ componentIds }, context) => {
    const { nodes, invalidEdits } = form(context.dataModel);
    const fields = componentIds.map((id) => fieldKey(id, context.path));
    return computed(() =>
      fields.every((field) => {
        const node = getValue(nodes).get(field);
        return (
          node !== undefined &&
          getValue(node.props).isValid !== false &&
          !getValue(invalidEdits).some((edit) => edit.field === field)
        );
      }),
    );
  },
);
