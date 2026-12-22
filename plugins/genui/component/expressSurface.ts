import {
  A2uiError,
  ExpressParser,
  RendererState,
  type ResponseStream,
} from "@a2ui/agent";
import type { ReactCatalogComponent } from "@a2ui/react";
import {
  STRICT_VALIDATION,
  MessageProcessor,
  type ActionPayload,
} from "@a2ui/web_core";
import type { AssistantBlockInput } from "@flame/component-sdk";
import { A2UI_VERSION } from "../contracts/catalog";
import { operationResultPath } from "../contracts/surfaceData";
import type {
  InteractionController,
  InteractionState,
  OperationObservation,
} from "./interactionController";
import { displayCatalog } from "./renderingCatalog";
import {
  BUILTIN_ACTIONS,
  admitSurface,
  InvalidInterface,
  limits,
} from "./policy";

const parser = new ExpressParser(displayCatalog);

export class ExpressSurface implements InteractionState {
  readonly #operations = new Map<string, () => void>();
  #action: ((action: ActionPayload) => Promise<void>) | undefined;
  readonly #processor = new MessageProcessor<ReactCatalogComponent>(
    [displayCatalog],
    (action) => {
      if (
        action.name === BUILTIN_ACTIONS.resetDraft &&
        !this.#stream &&
        this.surface?.id === action.surfaceId
      ) {
        this.surface.dataModel.set("/draft", structuredClone(this.#draft));
        return;
      }
      if (!this.#action) throw new Error("genui: interface is not interactive");
      return this.#action(action);
    },
    { version: A2UI_VERSION, validationConfig: STRICT_VALIDATION },
  );
  #stream: ResponseStream | undefined = parser.openStream({
    wrapped: false,
    state: RendererState.of(this.#processor),
  });
  #draft: unknown;
  #text = "";
  #invalid = false;
  #ids: ReadonlySet<string> = new Set();

  get surface() {
    return this.#processor.model.surfacesMap.values().next().value;
  }
  get surfaceId() {
    if (!this.surface) throw new Error("genui: missing interface");
    return this.surface.id;
  }
  get operationIds() {
    return this.#ids;
  }
  get invalid() {
    return this.#invalid;
  }

  accepts(input: AssistantBlockInput): boolean {
    if (
      this.#stream ||
      (this.#invalid && !input.closed && this.#text.length > 0)
    )
      return input.text.startsWith(this.#text);
    return input.closed && input.text === this.#text;
  }

  // Snapshots can skip deltas while the block is offscreen. The stream and
  // React share a processor so an update is applied exactly once.
  update({ text, closed }: AssistantBlockInput) {
    if (!this.#stream || (!closed && this.#text === text)) return;
    const suffix = text.slice(this.#text.length);
    this.#text = text;
    try {
      if (
        text.length > limits.bytes ||
        new TextEncoder().encode(text).length > limits.bytes
      )
        throw new InvalidInterface("interface exceeds content capacity");
      if (suffix) this.#stream.feed(suffix);
      if (closed) {
        this.#stream.close();
        this.#stream = undefined;
      }
      const surface = this.surface;
      if (this.#processor.model.surfacesMap.size > 1 || (closed && !surface))
        throw new InvalidInterface("expected one surface per block");
      if (!surface) return;
      this.#ids = admitSurface(surface, closed);
      if (closed)
        this.#draft = structuredClone(surface.dataModel.get("/draft") ?? {});
    } catch (error) {
      if (!(error instanceof A2uiError || error instanceof InvalidInterface))
        throw error;
      this.#invalid = true;
      this.#stream = undefined;
      this.#processor.dispose();
    }
  }

  mount(controller: InteractionController) {
    const action = (event: ActionPayload) => controller.execute(event);
    this.#action = action;
    return () => {
      if (this.#action === action) this.#action = undefined;
    };
  }
  beginOperation(id: string, signal: AbortSignal): OperationObservation {
    signal.throwIfAborted();
    this.#operations.get(id)?.();
    const finish: OperationObservation["finish"] = (result) => {
      signal.removeEventListener("abort", cancel);
      if (this.#operations.get(id) !== cancel) return;
      this.#operations.delete(id);
      this.#writeOperation(id, result);
    };
    const cancel = () => finish();
    this.#operations.set(id, cancel);
    signal.addEventListener("abort", cancel, { once: true });
    this.#writeOperation(id, { status: "loading" });
    return {
      finish,
      progress: (chunk) => {
        if (this.#operations.get(id) === cancel)
          this.#writeOperation(id, { status: "loading", chunk });
      },
    };
  }
  #writeOperation(id: string, value: unknown) {
    const path = operationResultPath(id);
    this.surface?.dataModel.set(path, value);
  }

  dispose() {
    this.#action = undefined;
    for (const cancel of this.#operations.values()) cancel();
    this.#processor.dispose();
  }
}
