import { RendererState } from "@a2ui/agent";
import type { ReactCatalogComponent } from "@a2ui/react";
import {
  DataModel,
  STRICT_VALIDATION,
  MessageProcessor,
  type ComponentContext,
  type SurfaceModel,
} from "@a2ui/web_core";
import type { AssistantBlockInput } from "@flame/component-sdk";
import { captureJSONInput, equalJSON, isJSONObject } from "@frame/sdk/json";
import { A2UI_VERSION, CATALOG_ID } from "../contracts/catalog";
import { OPERATION_RESULTS_PATH } from "../contracts/surfaceData";
import type { ViewPreferences } from "./display";
import { displayCatalog } from "./renderingCatalog";
import {
  BUILTIN_ACTIONS,
  InvalidBinding,
  writePath,
  type SurfaceBindings,
} from "../contracts/policy";
import { diagnostic, ExpressBlock } from "../contracts/express";

type Writer = { id: string; type: string; shape: string };
type Edits = {
  text: string;
  preferences: ViewPreferences;
  draft: Record<string, unknown>;
};
export type BlockEdits = Edits &
  (
    | { closed: false; writers: Map<string, Writer> }
    | { closed: true; results: Record<string, unknown> }
  );

function shape(value: unknown) {
  return Array.isArray(value)
    ? "array"
    : value === null
      ? "null"
      : typeof value;
}

// Only values actually edited belong to the reader. A missing value here
// means that the reader cleared the field, even if a later default exists.
function editedDraft(
  source: SurfaceModel,
  draft: Record<string, unknown>,
  writers: ReadonlyMap<string, Writer>,
) {
  const next = new DataModel({ draft: source.dataModel.get("/draft") ?? {} });
  const edits = new DataModel({ draft });
  for (const [path, writer] of writers) {
    const component = source.componentsModel.get(writer.id);
    if (
      component?.type !== writer.type ||
      writePath(component) !== path ||
      (next.hasPath(path) && shape(next.get(path)) !== writer.shape)
    )
      throw new InvalidBinding("edited field changed its binding or type");
    next.set(path, edits.get(path));
  }
  return next.get<Record<string, unknown>>("/draft");
}

export class ExpressSurface {
  preferences: ViewPreferences = new Map();
  readonly #processor: MessageProcessor<ReactCatalogComponent>;
  readonly #renderer: RendererState;
  #block?: ExpressBlock = new ExpressBlock();
  #text = "";
  #initial: unknown = {};
  #writers = new Map<string, Writer>();
  #failure?: ReturnType<typeof diagnostic>;
  #bindings?: SurfaceBindings;
  #saved?: BlockEdits;

  constructor(locale: string) {
    this.#processor = new MessageProcessor<ReactCatalogComponent>(
      [displayCatalog(locale)],
      (action) => {
        if (action.name !== BUILTIN_ACTIONS.resetDraft) return;
        const surface = this.surface;
        if (!this.#bindings?.closed || surface?.id !== action.surfaceId)
          throw new Error("genui: cannot reset an unfinished interface");
        surface.dataModel.set("/draft", this.#initial);
      },
      { version: A2UI_VERSION, validationConfig: STRICT_VALIDATION },
    );
    this.#renderer = RendererState.of(this.#processor);
  }

  get surface() {
    return this.#processor.model.surfacesMap.values().next().value;
  }
  get bindings() {
    return this.#bindings;
  }
  get failure() {
    return this.#failure;
  }

  readonly edit = ({ componentModel, dataContext }: ComponentContext) => {
    const surface = this.surface;
    if (!surface || surface.disposed || dataContext.surface !== surface)
      return false;
    if (this.#bindings?.closed) return true;
    const { id, type } = componentModel;
    if (dataContext.path !== "/" || !this.#bindings?.ready.has(id))
      return false;
    const path = writePath(componentModel);
    if (!path) return false;
    if (!this.#writers.has(path))
      this.#writers.set(path, {
        id,
        type,
        shape: shape(surface.dataModel.get(path)),
      });
    return true;
  };

  get unsent() {
    const saved = this.edits();
    if (!saved || saved.closed || !saved.writers.size) return;
    const fields = new DataModel({ draft: saved.draft });
    return Object.fromEntries(
      Array.from(saved.writers.keys(), (path) => [
        path,
        fields.get(path) ?? null,
      ]),
    );
  }

  accepts(input: AssistantBlockInput): boolean {
    if (this.#block || this.#failure) return input.text.startsWith(this.#text);
    return input.closed && input.text === this.#text;
  }

  update({ text, closed }: AssistantBlockInput, saved?: BlockEdits) {
    if (!this.#block || (!closed && this.#text === text)) return;
    this.#text = text;
    if (
      saved &&
      (saved.closed
        ? closed && text === saved.text
        : text.startsWith(saved.text))
    ) {
      this.#saved = saved;
      this.preferences = saved.preferences;
      if (!saved.closed) this.#writers = saved.writers;
    }
    try {
      this.#block.update(
        text,
        closed,
        (source, bindings) => this.#present(source, bindings),
        // Replacing /draft can omit an edited field. Its current value,
        // including a deliberate clear, is still initialized for the reader.
        (path) => this.#writers.has(path),
      );
      if (closed) this.#block = undefined;
    } catch (error) {
      this.#failure = diagnostic(error);
      this.#saved = this.edits();
      this.dispose();
    }
  }

  // The parser's state owns declarations and defaults. Project changed
  // definitions onto one long-lived renderer, including removal of provisional
  // IDs which the SDK does not include in the returned wire deltas.
  #present(source: SurfaceModel, bindings?: SurfaceBindings) {
    const current = this.surface;
    if (current && current.id !== source.id)
      throw new InvalidBinding("a block cannot replace its surface");
    const surfaceId = source.id;
    const version = A2UI_VERSION;
    const declarations = source.componentsModel;
    const components = [];
    for (const component of declarations.values) {
      const id = component.id;
      const existing = current?.componentsModel.get(id);
      if (!bindings && this.#bindings?.ready.has(id)) continue;
      // Bind checks only after their references exist. A late check must
      // never force a remount of its siblings or of the surface.
      if (
        component.properties["@checks"] &&
        !bindings?.closed &&
        !bindings?.ready.has(id)
      )
        continue;
      if (
        !existing ||
        !equalJSON(existing.componentTree, component.componentTree)
      )
        components.push(component.componentTree);
    }
    const model = current?.dataModel;
    const messages: unknown[] = [];
    if (!current) {
      messages.push({
        version,
        createSurface: {
          surfaceId,
          catalogId: CATALOG_ID,
          ...(source.metadata && { metadata: source.metadata }),
        },
      });
    }
    if (bindings) {
      const data = source.dataModel.get("/data");
      if (!equalJSON(model?.get("/data") ?? null, data ?? null))
        messages.push({
          version,
          updateDataModel: { surfaceId, path: "/data", value: data ?? null },
        });
      const initial =
        source.dataModel.get<Record<string, unknown>>("/draft") ?? {};
      const saved = this.#saved;
      const draft = saved?.closed
        ? saved.draft
        : this.#writers.size
          ? editedDraft(
              source,
              saved?.draft ?? model?.get("/draft") ?? {},
              this.#writers,
            )
          : initial;
      if (!equalJSON(model?.get("/draft") ?? {}, draft))
        messages.push({
          version,
          updateDataModel: { surfaceId, path: "/draft", value: draft },
        });
      if (bindings.closed) this.#initial = captureJSONInput(initial);
      this.#bindings = bindings;
    }
    if (components.length)
      messages.push({ version, updateComponents: { surfaceId, components } });
    this.#renderer.transaction((state) => {
      if (bindings && current)
        for (const id of current.componentsModel.keys)
          if (!declarations.has(id))
            state.dropProvisionalComponent(surfaceId, id);
      if (messages.length) state.apply(messages);
      if (bindings?.closed) state.checkTopology([surfaceId]);
    });
    if (bindings && this.#saved) {
      if (this.#saved.closed && Object.keys(this.#saved.results).length)
        this.surface!.dataModel.set(
          OPERATION_RESULTS_PATH,
          this.#saved.results,
        );
      this.#saved = undefined;
    }
  }

  // Unmounted rows may retain values, never the processor or capabilities.
  edits(): BlockEdits | undefined {
    if (this.#saved) return this.#saved;
    const data = this.surface?.dataModel;
    if (!data) return;
    const draft = data.get<Record<string, unknown>>("/draft") ?? {};
    const snapshot = { text: this.#text, draft, preferences: this.preferences };
    if (!this.#bindings?.closed || this.#failure) {
      if (!this.preferences.size && !this.#writers.size) return;
      return { ...snapshot, closed: false, writers: this.#writers };
    }
    const results = Object.fromEntries(
      Object.entries(
        data.get<Record<string, unknown>>(OPERATION_RESULTS_PATH) ?? {},
      ).filter(
        ([, result]) =>
          isJSONObject(result) &&
          (result.status === "success" || result.status === "error"),
      ),
    );
    if (
      !this.preferences.size &&
      !Object.keys(results).length &&
      equalJSON(draft, this.#initial)
    )
      return;
    return { ...snapshot, closed: true, results };
  }

  dispose() {
    this.#block = undefined;
    this.#processor.dispose();
  }
}
