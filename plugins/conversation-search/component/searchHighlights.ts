import type { TranscriptSearchInput } from "@flame/component-sdk";
import { color, surface } from "@flame/ui/tokens.stylex";

const HIGHLIGHTS_AVAILABLE =
  typeof CSS !== "undefined" &&
  "highlights" in CSS &&
  typeof Highlight === "function";
const SVG_NAMESPACE = "http://www.w3.org/2000/svg";
const diagramMarkers = new WeakSet<Node>();

type MatchRect = { left: number; top: number; right: number; bottom: number };

function matchFragments(range: Range, label: SVGTextElement): MatchRect[] {
  const piece = range.cloneRange();
  const texts = label.ownerDocument.createTreeWalker(
    label,
    NodeFilter.SHOW_TEXT,
  );
  const fragments: MatchRect[] = [];
  for (let node = texts.nextNode(); node; node = texts.nextNode()) {
    if (!range.intersectsNode(node)) continue;
    const run = node.parentElement;
    if (!(run instanceof SVGTextContentElement)) continue;
    const { top, bottom, height } = run.getBoundingClientRect();
    if (!(height > 0)) continue;

    // WebKit gives SVG ranges the substring width but can put their top below the glyphs.
    piece.setStart(node, node === range.startContainer ? range.startOffset : 0);
    piece.setEnd(
      node,
      node === range.endContainer ? range.endOffset : (node as Text).length,
    );
    for (const { left, right, width } of piece.getClientRects()) {
      if (width > 0) fragments.push({ left, right, top, bottom });
    }
  }
  return fragments;
}

// Stroke joined runs as one outline so styling boundaries inside a match stay invisible.
function joinedRuns(fragments: MatchRect[]): MatchRect[] {
  fragments.sort(
    (a, b) => a.top - b.top || a.bottom - b.bottom || a.left - b.left,
  );
  const joined: MatchRect[] = [];
  for (const fragment of fragments) {
    const last = joined.at(-1);
    const continues =
      last?.top === fragment.top &&
      last.bottom === fragment.bottom &&
      fragment.left <= last.right;
    if (continues) {
      last.right = Math.max(last.right, fragment.right);
    } else {
      joined.push(fragment);
    }
  }
  return joined;
}

function outlinePath(
  { left, right, top, bottom }: MatchRect,
  toDiagram: DOMMatrix,
) {
  const corners = [
    { x: left, y: top },
    { x: right, y: top },
    { x: right, y: bottom },
    { x: left, y: bottom },
  ].map((point) => toDiagram.transformPoint(point));
  if (!corners.every(({ x, y }) => Number.isFinite(x) && Number.isFinite(y))) {
    return undefined;
  }
  return `M ${corners.map(({ x, y }) => `${x} ${y}`).join(" L ")} Z`;
}

function diagramMatchOutlines(
  range: Range,
  label: SVGTextElement,
  toDiagram: DOMMatrix,
): string[] {
  return joinedRuns(matchFragments(range, label)).flatMap((rect) => {
    const path = outlinePath(rect, toDiagram);
    return path === undefined ? [] : [path];
  });
}

function paintDiagramMatch(
  range: Range,
  isDiagramText: TranscriptSearchInput["isDiagramText"],
): SVGPathElement | null {
  const label = range.startContainer.parentElement?.closest("text");
  if (
    !label ||
    !isDiagramText(label) ||
    !label.contains(range.endContainer) ||
    !(label.parentElement instanceof SVGGraphicsElement)
  ) {
    return null;
  }

  const toScreen = label.parentElement.getScreenCTM();
  if (!toScreen) return null;
  // WebKit still returns a legacy SVGMatrix at this boundary.
  const toDiagram = DOMMatrix.fromMatrix(toScreen).inverse();
  if (!toDiagram.is2D) return null;
  const outlines = diagramMatchOutlines(range, label, toDiagram);
  if (outlines.length === 0) return null;

  const marker = label.ownerDocument.createElementNS(SVG_NAMESPACE, "path");
  marker.setAttribute("d", outlines.join(" "));
  marker.setAttribute("aria-hidden", "true");
  marker.setAttribute("vector-effect", "non-scaling-stroke");
  marker.style.pointerEvents = "none";
  marker.style.fill = surface.accentSoft;
  marker.style.stroke = color.accentSoftForeground;
  marker.style.strokeWidth = "1.5px";
  marker.style.strokeLinejoin = "round";
  diagramMarkers.add(marker);
  // The SVG paints the label after the marker, keeping the glyphs above the wash.
  label.before(marker);
  return marker;
}

export function isChatSearchHighlightMarker(node: Node): boolean {
  return diagramMarkers.has(node);
}

export class SearchHighlights {
  readonly #all: string;
  readonly #active: string;
  readonly #rules: Readonly<Record<string, string>>;
  readonly #styleCode: (ranges: readonly Range[]) => void;
  #diagram: SVGPathElement | null = null;

  constructor(id: string, source: TranscriptSearchInput["literalSource"]) {
    this.#all = "flame-search-" + id.replace(/[^a-zA-Z0-9_-]/g, "");
    this.#active = this.#all + "-active";
    this.#rules = {
      [this.#all]:
        `background-color: ${surface.match}; color: ${color.foreground};`,
      [this.#active]:
        `background-color: ${color.accent}; color: ${color.accentForeground}; text-decoration-line: underline; text-decoration-style: double;`,
    };
    this.#styleCode = source.styleHighlights(this.#rules);
  }

  stylesheet(): string {
    return Object.entries(this.#rules)
      .map(([name, declarations]) => `::highlight(${name}) { ${declarations} }`)
      .join("\n");
  }

  paint(
    ranges: Range[],
    activeIndex: number,
    isDiagramText: TranscriptSearchInput["isDiagramText"],
  ): void {
    this.#clearRanges();
    const active = ranges[activeIndex];
    if (active) this.#diagram = paintDiagramMatch(active, isDiagramText);
    if (!HIGHLIGHTS_AVAILABLE) return;
    this.#styleCode(ranges);

    const inactive = ranges.filter((_, index) => index !== activeIndex);
    if (inactive.length > 0) {
      CSS.highlights.set(this.#all, new Highlight(...inactive));
    }
    if (active) CSS.highlights.set(this.#active, new Highlight(active));
  }

  clear(): void {
    this.#clearRanges();
    this.#styleCode([]);
  }

  #clearRanges(): void {
    this.#diagram?.remove();
    this.#diagram = null;
    if (!HIGHLIGHTS_AVAILABLE) return;
    CSS.highlights.delete(this.#all);
    CSS.highlights.delete(this.#active);
  }
}
