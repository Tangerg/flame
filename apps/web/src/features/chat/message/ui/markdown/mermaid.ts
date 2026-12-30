import DOMPurify from "dompurify";
import { type TextMeasurer } from "pele/lazy";
import { color, surface } from "@flame/ui/tokens.stylex";
import { type ReadingTypography } from "@/lib/appearance";
import { measureMermaidRender } from "@/lib/metrics";
import { type DiagramSize, keepDiagramSize } from "./diagramSize";

declare const renderedMermaid: unique symbol;
export type RenderedMermaidSvg = string & { readonly [renderedMermaid]: true };

export interface Diagram extends DiagramSize {
  readonly svg: RenderedMermaidSvg;
}

const THEME = new Map([
  ["--pele-bg", surface.default],
  ["--pele-fg", color.foreground],
  ["--pele-line", color.foregroundFaint],
  ["--pele-accent", color.accent],
  ["--pele-muted", color.muted],
  ["--pele-surface", surface.default],
  ["--pele-surface-alt", surface.defaultHover],
  ["--pele-border", surface.border],
]);

function svgRoot(svg: string): Element {
  const root = new DOMParser().parseFromString(svg, "image/svg+xml").documentElement;
  if (root.namespaceURI !== "http://www.w3.org/2000/svg" || root.localName !== "svg") {
    throw new Error("Mermaid renderer returned invalid SVG");
  }
  return root;
}

// Pele filters authored styles. Its remaining paint servers use url(#id),
// including a fallback color after a Sankey gradient. Each SVG owns its targets.
function scopeReferences(root: Element, prefix?: string): void {
  const nodes = [root, ...root.querySelectorAll("*")];
  const ids = new Map<string, string>();
  for (const node of nodes) {
    if (!node.id) continue;
    const id = node.id;
    if (prefix) node.id = `${prefix}-${id}`;
    ids.set(id, node.id);
  }
  for (const node of nodes) {
    for (const attribute of Array.from(node.attributes)) {
      if (attribute.name === "aria-labelledby" || attribute.name === "aria-describedby") {
        if (prefix) {
          attribute.value = attribute.value
            .split(/\s+/)
            .map((id) => ids.get(id) ?? id)
            .join(" ");
        }
      } else if (!attribute.name.startsWith("aria-") && !attribute.name.startsWith("data-")) {
        const value = attribute.value.replace(/\burl\s*\(([^)]*)\)/giu, (_, target: string) => {
          const id = /^#[A-Za-z0-9_.:-]+$/u.test(target) && ids.get(target.slice(1));
          return id ? `url(#${id})` : "none";
        });
        if (value !== attribute.value) attribute.value = value;
      }
    }
  }
}

// Pele's style flags and the scale it applies to subscripts and superscripts.
const BOLD = 1;
const ITALIC = 2;
const MONO = 4;
const SCRIPT = 8 | 16;
const SCRIPT_SCALE = 1.2;
const MEASURED_LIMIT = 20_000;

const measurers = new Map<string, TextMeasurer>();

// Pele's own measurer confirms each new label with document.fonts.check, which resolves every
// system family again on each call. A width measured while no face is loading is final.
function readingMeasurer({ fontFamily, fontFamilyMono }: ReadingTypography): TextMeasurer {
  const families = `${fontFamily}\n${fontFamilyMono}`;
  const known = measurers.get(families);
  if (known) return known;
  const context = document.createElement("canvas").getContext("2d");
  if (!context) throw new Error("Mermaid text measurement needs a 2D canvas");
  const widths = new Map<string, number>();
  let font = "";
  const measurer: TextMeasurer = {
    width(text, size, style) {
      const next =
        (style & ITALIC ? "italic " : "") +
        (style & BOLD ? "bold " : "") +
        `${style & SCRIPT ? size / SCRIPT_SCALE : size}px ` +
        (style & MONO ? fontFamilyMono : fontFamily);
      const key = `${next}\n${text}`;
      let width = widths.get(key);
      if (width === undefined) {
        if (next !== font) context.font = font = next;
        width = context.measureText(text).width;
        if (document.fonts.status === "loaded") {
          if (widths.size >= MEASURED_LIMIT) widths.clear();
          widths.set(key, width);
        }
      }
      return width;
    },
  };
  measurers.set(families, measurer);
  return measurer;
}

const DRAWN_LIMIT = 100;
const drawn = new WeakMap<ReadingTypography, Map<string, Diagram>>();

/** A diagram drawn before, for a block that comes back into view. */
export function drawnMermaid(code: string, typography: ReadingTypography): Diagram | undefined {
  return drawn.get(typography)?.get(code);
}

export async function renderMermaid(code: string, typography: ReadingTypography): Promise<Diagram> {
  const known = drawn.get(typography) ?? new Map<string, Diagram>();
  drawn.set(typography, known);
  const before = known.get(code);
  if (before) return before;
  const start = performance.now();
  const [{ renderAsync }] = await Promise.all([
    import(/* @flame-lazy:diagram-rendering */ "pele/lazy"),
    // Measure with the same loaded faces the generated SVG will use.
    Promise.allSettled([
      document.fonts.load(`${typography.fontSize}px ${typography.fontFamily}`),
      document.fonts.load(`${typography.fontSize}px ${typography.fontFamilyMono}`),
    ]),
  ]);
  const { svg } = await renderAsync(code, {
    ...typography,
    measurer: readingMeasurer(typography),
    autoDirection: false,
    // Keep the same layout when the Dock opens. Spend the width on labels first.
    config: {
      flowchart: { rankSpacing: 20, nodeSpacing: 12 },
      sequence: { actorMargin: 20 },
    },
    links: false,
    images: false,
  });
  // Pele's disabled links and images are the only output that uses href.
  const root = svgRoot(
    DOMPurify.sanitize(svg, {
      USE_PROFILES: { svg: true, svgFilters: true },
      FORBID_TAGS: ["a", "image", "feImage", "foreignObject", "script", "style"],
      FORBID_ATTR: ["href", "xlink:href"],
    }),
  );
  scopeReferences(root);
  const theme = Array.from(THEME, ([name, value]) => `${name}:${value}`).join(";");
  root.setAttribute("style", `${root.getAttribute("style") ?? ""};${theme};background:transparent`);
  const diagram = {
    svg: new XMLSerializer().serializeToString(root) as RenderedMermaidSvg,
    width: Number(root.getAttribute("width")),
    height: Number(root.getAttribute("height")),
  };
  if (known.size >= DRAWN_LIMIT) known.clear();
  known.set(code, diagram);
  keepDiagramSize(code, typography, diagram);
  measureMermaidRender(performance.now() - start);
  return diagram;
}

// Several copies coexist on the page, so each needs its own SVG fragment IDs.
export function copyMermaidSvg(svg: RenderedMermaidSvg, prefix: string): RenderedMermaidSvg {
  const root = svgRoot(svg);
  scopeReferences(root, prefix);
  return new XMLSerializer().serializeToString(root) as RenderedMermaidSvg;
}
