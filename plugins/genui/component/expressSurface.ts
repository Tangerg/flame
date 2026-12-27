import { RendererState, type ResponseStream } from "@a2ui/agent";
import type { ReactCatalogComponent } from "@a2ui/react";
import { STRICT_VALIDATION, MessageProcessor } from "@a2ui/web_core";
import type { AssistantBlockInput } from "@flame/component-sdk";
import { captureJSONInput, equalJSON, isJSONObject } from "@frame/sdk/json";
import { A2UI_VERSION, catalog } from "../contracts/catalog";
import { OPERATION_RESULTS_PATH } from "../contracts/surfaceData";
import type { ViewPreferences } from "./display";
import { displayCatalog } from "./renderingCatalog";
import {
  BUILTIN_ACTIONS,
  admitSurface,
  type SurfaceBindings,
} from "../contracts/policy";
import { diagnostic, expressParser } from "../contracts/express";
import { ExpressSource } from "../contracts/capacity";

const parser = expressParser(catalog);

export type BlockEdits = {
  text: string;
  draft: unknown;
  results: Record<string, unknown>;
  preferences: ViewPreferences;
};

export class ExpressSurface {
  preferences: ViewPreferences = new Map();
  readonly #processor: MessageProcessor<ReactCatalogComponent>;
  #stream: ResponseStream | undefined;
  #initial: unknown;
  readonly #source = new ExpressSource();
  #failure?: ReturnType<typeof diagnostic>;
  #bindings?: SurfaceBindings;

  constructor(locale: string) {
    this.#processor = new MessageProcessor<ReactCatalogComponent>(
      [displayCatalog(locale)],
      (action) => {
        if (action.name !== BUILTIN_ACTIONS.resetDraft) return;
        const surface = this.surface;
        if (this.#stream || surface?.id !== action.surfaceId)
          throw new Error("genui: cannot reset an unfinished interface");
        surface.dataModel.set("/draft", this.#initial);
      },
      { version: A2UI_VERSION, validationConfig: STRICT_VALIDATION },
    );
    this.#stream = parser.openStream({
      wrapped: false,
      state: RendererState.of(this.#processor),
    });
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

  accepts(input: AssistantBlockInput): boolean {
    if (this.#stream || (this.#failure && !input.closed))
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
      this.#bindings = admitSurface(
        this.#processor.model.surfacesMap,
        closed ? text : undefined,
      );
      const surface = this.surface;
      if (!closed || !surface) return;
      this.#initial = captureJSONInput(surface.dataModel.get("/draft") ?? {});
      if (saved?.text === text) {
        this.preferences = saved.preferences;
        surface.dataModel.set("/draft", saved.draft);
        if (Object.keys(saved.results).length)
          surface.dataModel.set(OPERATION_RESULTS_PATH, saved.results);
      }
    } catch (error) {
      this.#failure = diagnostic(error);
      this.#stream = undefined;
      this.#processor.dispose();
    }
  }

  // Release the processor even for a virtualized row. An inert snapshot
  // cannot keep a mount, command, or Runtime capability alive.
  edits(): BlockEdits | undefined {
    const data = this.surface?.dataModel;
    if (!data || this.#stream || this.#failure) return;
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
    if (
      !this.preferences.size &&
      !Object.keys(results).length &&
      equalJSON(draft, this.#initial)
    )
      return;
    return {
      text: this.#source.text,
      draft,
      results,
      preferences: this.preferences,
    };
  }

  dispose() {
    this.#processor.dispose();
  }
}
