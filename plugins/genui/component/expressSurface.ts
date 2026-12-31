import { RendererState } from "@a2ui/agent";
import type { ReactCatalogComponent } from "@a2ui/react";
import {
  DataModel,
  STRICT_VALIDATION,
  MessageProcessor,
  type Catalog,
  type ComponentContext,
  type SurfaceModel,
} from "@a2ui/web_core";
import type { AssistantBlockInput } from "@flame/component-sdk";
import { equalJSON, isJSONObject } from "@frame/sdk/json";
import { A2UI_VERSION, CATALOG_ID } from "../contracts/catalog";
import { OPERATION_RESULTS_PATH } from "../contracts/surfaceData";
import type { ViewPreferences } from "./display";
import { hasDraftEdits, sealDraft } from "../contracts/form";
import {
  type DraftRow,
  InvalidBinding,
  writePath,
  type SurfaceBindings,
} from "../contracts/bindings";
import { diagnostic, ExpressBlock } from "../contracts/express";

type Writer = {
  id: string;
  type: string;
  shape: string;
  field: string;
  row?: DraftRow;
  path: string;
};

function editKey(field: string, row?: DraftRow) {
  return row ? JSON.stringify([row.list, row.id, field]) : field;
}

type Edits = {
  text: string;
  preferences: ViewPreferences;
  draft: Record<string, unknown>;
};
/** Only a closed block can restore operation results. An open block retains its admitted writers. */
export type BlockEdits = Edits &
  (
    | { closed: false; through: number; writers: Map<string, Writer> }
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
  bindings: SurfaceBindings,
) {
  const next = new DataModel({ draft: source.dataModel.get("/draft") ?? {} });
  const edits = new DataModel({ draft });
  const projected = new Map<string, Writer>();
  for (const [key, writer] of writers) {
    const { field, row } = writer;
    const component = source.componentsModel.get(writer.id);
    let path = field;
    if (row) {
      const index = bindings.keyedLists.get(row.list)?.get(row.id);
      if (index === undefined) {
        throw new InvalidBinding("edited record lost its stable id");
      }
      path = row.list + "/" + index + "/" + field;
    }
    if (
      component?.type !== writer.type ||
      writePath(component) !== field ||
      (next.hasPath(path) && shape(next.get(path)) !== writer.shape)
    ) {
      throw new InvalidBinding("edited field changed its binding or type");
    }
    next.set(path, edits.get(writer.path));
    projected.set(key, { ...writer, path });
  }
  return {
    draft: next.get<Record<string, unknown>>("/draft"),
    writers: projected,
  };
}

export type SurfaceView = ReturnType<ExpressSurface["view"]>;

/** Owns the renderer, model and edited fields for one append-only fence. */
export class ExpressSurface {
  #preferences: ViewPreferences = new Map();
  readonly #processor: MessageProcessor<ReactCatalogComponent>;
  readonly #renderer: RendererState;
  readonly #catalog: Catalog<ReactCatalogComponent>;
  #block?: ExpressBlock;
  #text = "";
  #through = 0;
  #writers = new Map<string, Writer>();
  #failure?: ReturnType<typeof diagnostic>;
  #bindings?: SurfaceBindings;
  #saved?: BlockEdits;

  constructor(catalog: Catalog<ReactCatalogComponent>) {
    this.#catalog = catalog;
    this.#block = new ExpressBlock(catalog);
    this.#processor = new MessageProcessor<ReactCatalogComponent>(
      [catalog],
      undefined,
      { version: A2UI_VERSION, validationConfig: STRICT_VALIDATION },
    );
    this.#renderer = RendererState.of(this.#processor);
  }

  get #surface() {
    return this.#processor.model.surfacesMap.values().next().value;
  }

  /** What to draw after an update. What stands behind it changes in place. */
  view() {
    const surface = this.#surface;
    const isDrawable =
      surface &&
      !surface.disposed &&
      surface.componentsModel.has(surface.rootId);
    return {
      surface: isDrawable ? surface : undefined,
      bindings: this.#bindings,
      failure: this.#failure,
      preferences: this.#preferences,
      edit: this.#edit,
      unsent: this.#block ? undefined : this.#unsent(),
    };
  }

  readonly #edit = ({ componentModel, dataContext }: ComponentContext) => {
    const surface = this.#surface;
    if (!surface || surface.disposed || dataContext.surface !== surface) {
      return false;
    }
    const bindings = this.#bindings;
    if (bindings?.closed) return true;
    const { id, type } = componentModel;
    const scope = dataContext.path;
    if (!this.#block || !bindings?.isReady(id, scope)) return false;
    const field = writePath(componentModel);
    if (!field) return false;
    let row: DraftRow | undefined;
    if (scope !== "/") {
      const list = scope.slice(0, scope.lastIndexOf("/"));
      const key = surface.dataModel.get(scope + "/id");
      if (
        typeof key !== "string" ||
        list + "/" + bindings.keyedLists.get(list)?.get(key) !== scope
      ) {
        return false;
      }
      row = { list, id: key };
    }
    const key = editKey(field, row);
    if (!this.#writers.has(key)) {
      const path = dataContext.resolvePath(field);
      this.#writers.set(key, {
        id,
        type,
        field,
        row,
        path,
        shape: shape(surface.dataModel.get(path)),
      });
    }
    return true;
  };

  #unsent() {
    const saved = this.edits();
    if (!saved || saved.closed || !saved.writers.size) return;
    const fields = new DataModel({ draft: saved.draft });
    return Array.from(saved.writers.values(), ({ row, field, path }) => ({
      ...(row ? { ...row, field } : { path }),
      value: fields.get(path) ?? null,
    }));
  }

  accepts(input: AssistantBlockInput): boolean {
    if (this.#block || this.#failure) return input.text.startsWith(this.#text);
    if (!this.#bindings?.closed) {
      return (
        input.status !== "running" && !input.closed && input.text === this.#text
      );
    }
    return input.closed && input.text === this.#text;
  }

  update({ text, closed, status }: AssistantBlockInput, saved?: BlockEdits) {
    if (
      !this.#block ||
      (!closed && status === "running" && this.#text === text)
    ) {
      return;
    }
    this.#text = text;
    if (
      saved &&
      (saved.closed
        ? closed && text === saved.text
        : text.startsWith(saved.text))
    ) {
      this.#saved = saved;
      this.#preferences = saved.preferences;
      if (!saved.closed) {
        this.#writers = saved.writers;
        this.#through = saved.through;
      }
    }
    const edited = (field: string, row?: DraftRow) =>
      this.#writers.has(editKey(field, row));
    try {
      this.#block.update(
        text,
        closed,
        (source, through, bindings) => {
          this.#present(source, bindings);
          if (bindings && source.componentsModel.has(source.rootId)) {
            this.#through = through;
          }
        },
        // Replacing /draft can omit an edited field. Its current value,
        // including a deliberate clear, is still initialized for the reader.
        edited,
      );
      if (closed) this.#block = undefined;
      if (closed || status === "running") return;
    } catch (error) {
      this.#failure = diagnostic(error);
    }
    this.#block = undefined;
    this.#saved = this.edits();
    if (
      !this.#through ||
      this.#failure?.kind === "capacity" ||
      this.#failure?.kind === "policy"
    ) {
      this.dispose();
      return;
    }
    // Discard SDK-healed text. Only the exact prefix previously admitted on
    // this fence may be displayed after interruption, with no write authority.
    const prefix = text.slice(0, this.#through);
    let restored = false;
    new ExpressBlock(this.#catalog).update(
      prefix,
      false,
      (source, through, bindings) => {
        if (!bindings || through !== prefix.length) return;
        this.#present(source, bindings);
        restored = true;
      },
      edited,
    );
    if (!restored) this.dispose();
  }

  // The parser's state owns declarations and defaults. Project changed
  // definitions onto one long-lived renderer, including removal of provisional
  // IDs which the SDK does not include in the returned wire deltas.
  #present(source: SurfaceModel, bindings?: SurfaceBindings) {
    const current = this.#surface;
    if (current && current.id !== source.id) {
      throw new InvalidBinding("a block cannot replace its surface");
    }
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
      ) {
        continue;
      }
      if (
        !existing ||
        !equalJSON(existing.componentTree, component.componentTree)
      ) {
        components.push(component.componentTree);
      }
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
    let projected: ReturnType<typeof editedDraft> | undefined;
    if (bindings) {
      const data = source.dataModel.get("/data");
      if (!equalJSON(model?.get("/data") ?? null, data ?? null)) {
        messages.push({
          version,
          updateDataModel: { surfaceId, path: "/data", value: data ?? null },
        });
      }
      const initial =
        source.dataModel.get<Record<string, unknown>>("/draft") ?? {};
      const saved = this.#saved;
      if (!saved?.closed && this.#writers.size) {
        projected = editedDraft(
          source,
          saved?.draft ?? model?.get("/draft") ?? {},
          this.#writers,
          bindings,
        );
      }
      const draft = saved?.closed ? saved.draft : (projected?.draft ?? initial);
      if (!equalJSON(model?.get("/draft") ?? {}, draft)) {
        messages.push({
          version,
          updateDataModel: { surfaceId, path: "/draft", value: draft },
        });
      }
    }
    if (components.length) {
      messages.push({ version, updateComponents: { surfaceId, components } });
    }
    this.#renderer.transaction((state) => {
      if (bindings && current) {
        for (const id of current.componentsModel.keys) {
          if (!declarations.has(id)) {
            state.dropProvisionalComponent(surfaceId, id);
          }
        }
      }
      if (messages.length) state.apply(messages);
      if (bindings?.closed) state.checkTopology([surfaceId]);
    });
    if (bindings) {
      this.#bindings = bindings;
      if (projected) this.#writers = projected.writers;
      if (bindings.closed) {
        sealDraft(
          this.#surface!.dataModel,
          source.dataModel.get("/draft") ?? {},
        );
      }
    }
    if (bindings && this.#saved) {
      if (this.#saved.closed && Object.keys(this.#saved.results).length) {
        this.#surface!.dataModel.set(
          OPERATION_RESULTS_PATH,
          this.#saved.results,
        );
      }
      this.#saved = undefined;
    }
  }

  // Unmounted rows may retain values, never the processor or capabilities.
  edits(): BlockEdits | undefined {
    if (this.#saved) return this.#saved;
    const data = this.#surface?.dataModel;
    if (!data) return;
    const draft = data.get<Record<string, unknown>>("/draft") ?? {};
    const snapshot = {
      text: this.#text,
      draft,
      preferences: this.#preferences,
    };
    if (!this.#bindings?.closed || this.#failure) {
      if (!this.#preferences.size && !this.#writers.size && !this.#through) {
        return;
      }
      return {
        ...snapshot,
        closed: false,
        through: this.#through,
        writers: this.#writers,
      };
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
      !this.#preferences.size &&
      !Object.keys(results).length &&
      !hasDraftEdits(data)
    ) {
      return;
    }
    return { ...snapshot, closed: true, results };
  }

  dispose() {
    this.#block = undefined;
    this.#processor.dispose();
  }
}
