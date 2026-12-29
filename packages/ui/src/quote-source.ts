export type QuoteSource =
  | { readonly kind: "file"; readonly path: string }
  | { readonly kind: "message" }
  | { readonly kind: "tool-output" };

type QuoteKind = QuoteSource["kind"];

const SOURCE = "data-quote-source";
const PATH = "data-quote-path";
const LINE = "data-quote-line";
const END_LINE = "data-quote-end-line";
const KINDS: ReadonlySet<string> = new Set<QuoteKind>([
  "file",
  "message",
  "tool-output",
]);

function isQuoteKind(value: string): value is QuoteKind {
  return KINDS.has(value);
}

/**
 * Readers in the host and in installed components declare where quoted text came
 * from; the quote command reads the same attributes back from the selection.
 */
export function quoteSourceProps(source: QuoteSource): Record<string, string> {
  if (source.kind !== "file") return { [SOURCE]: source.kind };
  if (!source.path) {
    throw new Error("quote source: a file reader requires its path");
  }
  return { [SOURCE]: source.kind, [PATH]: source.path };
}

export function markQuoteLine(
  element: Element,
  line: number,
  endLine?: number,
): void {
  element.setAttribute(LINE, String(line));
  if (endLine !== undefined) element.setAttribute(END_LINE, String(endLine));
}

export function quoteLineRangeProps(startLine: number, endLine: number) {
  return { [LINE]: startLine, [END_LINE]: endLine };
}

interface QuotedReader {
  readonly host: HTMLElement;
  readonly source: QuoteSource;
}

// A composed selection can end inside a reader's shadow root; its host carries
// the declaration.
function closestQuoteMarker(node: Node, attribute: string): HTMLElement | null {
  const element = node instanceof Element ? node : node.parentElement;
  const marker = element?.closest<HTMLElement>(`[${attribute}]`);
  if (marker) return marker;
  const root = node.getRootNode();
  return root instanceof ShadowRoot
    ? closestQuoteMarker(root.host, attribute)
    : null;
}

export function quotedReaderOf(node: Node): QuotedReader | null {
  const host = closestQuoteMarker(node, SOURCE);
  if (!host) return null;
  const kind = host.getAttribute(SOURCE)!;
  if (!isQuoteKind(kind)) {
    throw new Error(`quote source: unknown reader kind ${kind}`);
  }
  if (kind !== "file") return { host, source: { kind } };
  const path = host.getAttribute(PATH);
  if (!path) throw new Error("quote source: a file reader requires its path");
  return { host, source: { kind, path } };
}

export function quotedLineRangeOf(
  node: Node,
): [startLine: number, endLine: number] | null {
  const marker = closestQuoteMarker(node, LINE);
  if (!marker) return null;
  const startLine = Number(marker.getAttribute(LINE));
  const endLine = Number(marker.getAttribute(END_LINE) ?? startLine);
  return Number.isSafeInteger(startLine) &&
    startLine > 0 &&
    Number.isSafeInteger(endLine) &&
    endLine >= startLine
    ? [startLine, endLine]
    : null;
}
