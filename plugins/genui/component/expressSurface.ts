import {
  A2uiError,
  ExpressParser,
  RendererState,
  type ResponseStream,
} from "@a2ui/agent";
import type { ReactCatalogComponent } from "@a2ui/react";
import { STRICT_VALIDATION, MessageProcessor } from "@a2ui/web_core";
import type { AssistantBlockInput } from "@flame/component-sdk";
import { captureJSONInput, equalJSON, isJSONObject } from "@frame/sdk/json";
import { A2UI_VERSION } from "../contracts/catalog";
import { OPERATION_RESULTS_PATH } from "../contracts/surfaceData";
import { displayCatalog } from "./renderingCatalog";
import {
  BUILTIN_ACTIONS,
  admitSurface,
  type SurfaceBindings,
} from "../contracts/policy";
import { ExpressSource, InvalidInterface } from "../contracts/capacity";

const parser = new ExpressParser(displayCatalog);

export type BlockEdits = {
  text: string;
  draft: unknown;
  results: Record<string, unknown>;
};

export class ExpressSurface {
  readonly #processor = new MessageProcessor<ReactCatalogComponent>(
    [displayCatalog],
    (action) => {
      if (action.name !== BUILTIN_ACTIONS.resetDraft) return;
      const surface = this.surface;
      if (this.#stream || surface?.id !== action.surfaceId)
        throw new Error("genui: cannot reset an unfinished interface");
      surface.dataModel.set("/draft", this.#initial);
    },
    { version: A2UI_VERSION, validationConfig: STRICT_VALIDATION },
  );
  #stream: ResponseStream | undefined = parser.openStream({
    wrapped: false,
    state: RendererState.of(this.#processor),
  });
  #initial: unknown;
  readonly #source = new ExpressSource();
  #invalid = false;
  #bindings?: SurfaceBindings;

  get surface() {
    return this.#processor.model.surfacesMap.values().next().value;
  }
  get bindings() {
    return this.#bindings;
  }
  get invalid() {
    return this.#invalid;
  }

  accepts(input: AssistantBlockInput): boolean {
    if (this.#stream || (this.#invalid && !input.closed))
      return input.text.startsWith(this.#source.text);
    return input.closed && input.text === this.#source.text;
  }

  update({ text, closed }: AssistantBlockInput, saved?: BlockEdits) {
    if (!this.#stream || (!closed && this.#source.text === text)) return;
    try {
      const suffix = this.#source.extend(text);
      if (suffix && !this.#stream.feed(suffix).length && !closed) return;
      if (closed) {
        this.#stream.close();
        this.#stream = undefined;
      }
      this.#bindings = admitSurface(this.#processor.model.surfacesMap, closed);
      const surface = this.surface;
      if (!closed || !surface) return;
      this.#initial = captureJSONInput(surface.dataModel.get("/draft") ?? {});
      if (saved?.text === text) {
        surface.dataModel.set("/draft", saved.draft);
        if (Object.keys(saved.results).length)
          surface.dataModel.set(OPERATION_RESULTS_PATH, saved.results);
      }
    } catch (error) {
      if (!(error instanceof A2uiError || error instanceof InvalidInterface))
        throw error;
      this.#invalid = true;
      this.#stream = undefined;
      this.#processor.dispose();
    }
  }

  // Release the processor even for a virtualized row. An inert snapshot
  // cannot keep a mount, command, or Runtime capability alive.
  edits(): BlockEdits | undefined {
    const data = this.surface?.dataModel;
    if (!data || this.#stream || this.#invalid) return;
    const draft = data.get<unknown>("/draft") ?? {};
    const results = Object.fromEntries(
      Object.entries(
        data.get<Record<string, unknown>>(OPERATION_RESULTS_PATH) ?? {},
      ).filter(
        ([, result]) =>
          isJSONObject(result) &&
          (result.status === "success" || result.status === "error"),
      ),
    );
    if (!Object.keys(results).length && equalJSON(draft, this.#initial)) return;
    return { text: this.#source.text, draft, results };
  }

  dispose() {
    this.#processor.dispose();
  }
}
