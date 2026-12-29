import {
  A2uiCompilationError,
  A2uiCompilationParseError,
  A2uiDataError,
  A2uiError,
  DEFAULT_EXPRESS_PROGRESSIVE_KEYS,
  ExpressCompiler,
  ExpressParseError,
  ExpressParser,
  ParseError,
  type ResponseStream,
  type CatalogApi,
} from "@a2ui/agent";
import type { ComponentModel, SurfaceModel } from "@a2ui/web_core";
import { fieldValueSchemas, catalog } from "./catalog.ts";
import { resetDraft } from "./functions.ts";
import { genuiTiming } from "./timing.ts";
import { ExpressSource, InterfaceLimit, InvalidInterface } from "./capacity.ts";
import { admitSurface, inspectSurface } from "./policy.ts";
import {
  InvalidBinding,
  type Edited,
  type SurfaceBindings,
} from "./bindings.ts";

const grammars = new WeakMap<
  CatalogApi,
  { parser: ExpressParser; compiler: ExpressCompiler }
>();

function grammarFor(catalog: CatalogApi) {
  const existing = grammars.get(catalog);
  if (existing) return existing;
  const timing = genuiTiming();
  const parser = new ExpressParser(catalog, undefined, undefined, {
    progressiveKeys: [
      ...DEFAULT_EXPRESS_PROGRESSIVE_KEYS,
      "label",
      "description",
    ],
  });
  const grammar = { parser, compiler: new ExpressCompiler(catalog) };
  grammars.set(catalog, grammar);
  timing?.("grammar");
  return grammar;
}

/**
 * The SDK may include the whole answer in an error. Keep only the category
 * and location for diagnostics. The exact source stays in the message.
 */
export function diagnostic(error: unknown) {
  if (error instanceof InvalidInterface) {
    const kind =
      error instanceof InterfaceLimit
        ? "capacity"
        : error instanceof InvalidBinding
          ? "binding"
          : "policy";
    return { kind, detail: error.message };
  }
  if (!(error instanceof A2uiError)) throw error;
  const kind =
    error instanceof ExpressParseError ||
    error instanceof A2uiCompilationParseError ||
    error instanceof ParseError
      ? "syntax"
      : error instanceof A2uiDataError
        ? "binding"
        : "catalog";
  const position =
    error instanceof A2uiCompilationError && error.line !== undefined
      ? [error.line, error.column]
          .filter((value) => value !== undefined)
          .join(":")
      : undefined;
  return {
    kind,
    detail: [error.code, position ?? error.path].filter(Boolean).join(" · "),
    position,
  };
}

// A later declaration can turn a previously resolved expression into a
// component ID. The compiled graph no longer records the overwritten name.
function recordNames(
  compiler: ExpressCompiler,
  source: string,
  names: Set<string>,
) {
  const statements = compiler.parseStatements(source, true, false);
  for (const [kind, name] of statements) {
    if (kind !== "ASSIGN" || name.startsWith("$")) continue;
    if (names.has(name)) {
      throw new InvalidBinding(
        "components and expressions must have distinct names",
      );
    }
    names.add(name);
  }
}

/** Only a prefix with resolved bindings can expose new edits. */
export type Presentation = (
  surface: SurfaceModel,
  through: number,
  bindings?: SurfaceBindings,
) => void;

/**
 * feed() combines complete statements and automatically healed strings.
 * Only a strict parse of the actual bytes can authorize new interactions.
 */
export class ExpressBlock {
  readonly #timing = genuiTiming();
  readonly #compiler: ExpressCompiler;
  readonly #stream: ResponseStream;
  readonly #source = new ExpressSource();
  readonly #names = new Set<string>();
  #lineStart = 0;

  constructor(allowed: CatalogApi = catalog) {
    const { compiler, parser } = grammarFor(allowed);
    this.#compiler = compiler;
    this.#timing?.();
    this.#stream = parser.openStream({ wrapped: false });
    this.#timing?.("stream");
  }

  update(
    text: string,
    closed: boolean,
    present: Presentation,
    isEdited?: Edited,
  ) {
    const timing = this.#timing;
    const stream = this.#stream;
    function publish(
      through: number,
      stage: "provisional" | "declared" | "closed",
    ) {
      timing?.("compile");
      const final = stage === "closed";
      const surface = inspectSurface(stream.state, final);
      if (!surface) return;
      const bindings =
        stage === "provisional"
          ? undefined
          : admitSurface(surface, final, final ? undefined : isEdited);
      timing?.("policy");
      present(surface, through, bindings);
      timing?.("project");
    }

    timing?.();
    const suffix = this.#source.extend(text);
    if (closed) {
      if (suffix) stream.feed(suffix);
      stream.close();
      recordNames(this.#compiler, text.slice(this.#lineStart), this.#names);
      publish(text.length, "closed");
      return;
    }
    if (!suffix) return;
    const start = text.length - suffix.length;
    const end = this.#checkpoint(text, suffix, start);
    if (end > start) {
      stream.feed(text.slice(start, end));
      publish(end, "declared");
    }
    if (end < text.length && stream.feed(text.slice(end)).length) {
      publish(text.length, "provisional");
    }
  }

  #checkpoint(text: string, suffix: string, start: number) {
    const lineEnd = start + suffix.lastIndexOf("\n") + 1;
    if (lineEnd > start && !this.#confirm(text, lineEnd)) {
      // A chunk can finish a field and start a multiline drawing. Keep
      // complete lines before the first unfinished statement interactive.
      let end = start;
      while (end < lineEnd) {
        end = text.indexOf("\n", end) + 1;
        if (end === lineEnd || !this.#confirm(text, end)) break;
      }
    }
    const through = Math.max(start, this.#lineStart);
    const end =
      start + Math.max(suffix.lastIndexOf(";"), suffix.lastIndexOf(")")) + 1;
    return end > through && this.#confirm(text, end) ? end : through;
  }

  #confirm(text: string, end: number) {
    // A ')' or ';' can occur in a line comment. Only a newline lets
    // the next parse start with a fresh lexical context.
    const newline = text[end - 1] === "\n";
    try {
      recordNames(
        this.#compiler,
        text.slice(this.#lineStart, end),
        newline ? this.#names : new Set(this.#names),
      );
      if (newline) this.#lineStart = end;
      return true;
    } catch (error) {
      if (error instanceof ExpressParseError) return false;
      throw error;
    }
  }
}

/** Identifies potential local edits before checking whether their bindings are ready. */
export function declaresEdit({ type, properties }: ComponentModel): boolean {
  return (
    properties.visible !== false &&
    properties.disabled !== true &&
    (fieldValueSchemas.has(type) ||
      !!properties.selection ||
      (!!properties.action?.functionCall &&
        properties.action.functionCall["@call"] !== resetDraft.name))
  );
}

/**
 * Authoring and offline capture review use the renderer's admission path,
 * without installing views or action handlers.
 */
export function validateBlock(source: string, allowed: typeof catalog) {
  const components: string[] = [];
  const capabilities = new Set<string>();
  let surface: SurfaceModel;
  new ExpressBlock(allowed).update(source, true, (accepted) => {
    surface = accepted;
    for (const component of surface.componentsModel.values) {
      const { type, properties } = component;
      components.push(type);
      if (properties.visible === false || properties.disabled === true) {
        continue;
      }
      if (declaresEdit(component)) capabilities.add("edit");
      if (properties.playback) capabilities.add("playback");
      if (properties.handle) capabilities.add("drag");
    }
  });
  return { components, capabilities, surface: surface! };
}
