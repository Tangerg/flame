import {
  A2uiCompilationError,
  A2uiCompilationParseError,
  A2uiDataError,
  A2uiError,
  DEFAULT_EXPRESS_PROGRESSIVE_KEYS,
  ExpressParser,
  ParseError,
  RendererState,
  type CatalogApi,
} from "@a2ui/agent";
import { MessageProcessor, STRICT_VALIDATION } from "@a2ui/web_core";
import { A2UI_VERSION, fieldNames, type catalog } from "./catalog.ts";
import { ExpressSource, InterfaceLimit, InvalidInterface } from "./capacity.ts";
import { admitSurface, InvalidBinding } from "./policy.ts";

export function expressParser(catalog: CatalogApi) {
  return new ExpressParser(catalog, undefined, undefined, {
    progressiveKeys: [
      ...DEFAULT_EXPRESS_PROGRESSIVE_KEYS,
      "label",
      "description",
    ],
  });
}

// The SDK may include the whole answer in an error. Keep only the category
// and location for diagnostics. The exact source stays in the message.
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
    error instanceof A2uiCompilationParseError || error instanceof ParseError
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

// Authoring and offline capture review use the same strict, single-block
// admission as the renderer, without installing UI or action handlers.
export function validateBlock(source: string, allowed: typeof catalog) {
  new ExpressSource().extend(source);
  const processor = new MessageProcessor([allowed], undefined, {
    version: A2UI_VERSION,
    validationConfig: STRICT_VALIDATION,
  });
  try {
    const stream = expressParser(allowed).openStream({
      wrapped: false,
      state: RendererState.of(processor),
    });
    stream.feed(source);
    stream.close();
    const surfaces = processor.model.surfacesMap;
    admitSurface(surfaces, source);
    // Keep review data structural. Never retain a model, field value or label.
    const surface = surfaces.values().next().value!;
    const components: string[] = [];
    const capabilities = new Set<string>();
    for (const { type, properties } of surface.componentsModel.values) {
      components.push(type);
      if (properties.visible === false || properties.disabled === true)
        continue;
      if (
        fieldNames.has(type) ||
        properties.selection ||
        properties.action?.functionCall
      )
        capabilities.add("edit");
      if (properties.playback) capabilities.add("playback");
      if (properties.handle) capabilities.add("drag");
    }
    return { components, capabilities };
  } finally {
    processor.dispose();
  }
}
