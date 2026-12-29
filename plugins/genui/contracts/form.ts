import {
  A2uiExpressionError,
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
import { captureJSONInput, equalJSON } from "@frame/sdk/json";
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
      for (const key of extractRefFields(value.impl?.schema).keys()) {
        visit(getValue(value.props)[key]);
      }
    } else if (Array.isArray(value)) {
      value.forEach(visit);
    } else if (value && typeof value === "object") {
      Object.values(value).forEach(visit);
    }
  }
  visit(root);
  return nodes;
}

type RejectedEdit = { field: string; scope: string; discard(): void };

class Form {
  readonly root = signal<ComponentNode | undefined>(undefined);
  readonly nodes = computed(() => indexNodes(getValue(this.root)));
  readonly invalidEdits = signal<readonly RejectedEdit[]>([]);
  defaults?: unknown;
}

const forms = new WeakMap<DataModel, Form>();

function form(model: DataModel) {
  let state = forms.get(model);
  if (!state) {
    state = new Form();
    forms.set(model, state);
  }
  return state;
}

/**
 * Only the closed source knows the defaults. The live draft may already
 * contain edits made while the answer was streaming.
 */
export function sealDraft(model: DataModel, defaults: unknown) {
  form(model).defaults = captureJSONInput(defaults);
}

export function hasDraftEdits(model: DataModel) {
  return !equalJSON(model.get("/draft") ?? {}, form(model).defaults);
}

export function restoreDraft(model: DataModel) {
  const { defaults, invalidEdits } = form(model);
  if (defaults === undefined) {
    throw new A2uiExpressionError("cannot reset an unfinished interface");
  }
  model.set("/draft", defaults);
  for (const edit of peekValue(invalidEdits)) {
    edit.discard();
  }
}

export function bindFields(model: DataModel, node: ComponentNode) {
  const { root } = form(model);
  setValue(root, node);
  return () => setValue(root, undefined);
}

/**
 * A browser can hold unfinished input while the model still holds the last
 * accepted value. Each editor owns just its own pending rejection.
 */
export function rejectEdit(
  { dataContext, componentModel }: ComponentContext,
  discard: () => void,
) {
  const { invalidEdits } = form(dataContext.dataModel);
  const edit = {
    field: fieldKey(componentModel.id, dataContext.path),
    scope: dataContext.path,
    discard,
  };
  setValue(invalidEdits, [...peekValue(invalidEdits), edit]);
  return () =>
    setValue(
      invalidEdits,
      peekValue(invalidEdits).filter((item) => item !== edit),
    );
}

export function hasUnfinishedEdit(model: DataModel, list: string) {
  return getValue(form(model).invalidEdits).some(({ scope }) =>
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
