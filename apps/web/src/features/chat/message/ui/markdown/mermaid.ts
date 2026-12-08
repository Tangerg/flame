import DOMPurify from "dompurify";
import { color, surface } from "@flame/ui/tokens.stylex";
import { type ReadingTypography } from "@/lib/appearance";

declare const renderedMermaid: unique symbol;
export type RenderedMermaidSvg = string & { readonly [renderedMermaid]: true };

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

export async function renderMermaid(
  code: string,
  idPrefix: string,
  typography: ReadingTypography,
): Promise<RenderedMermaidSvg> {
  const [{ renderAsync }] = await Promise.all([
    import(/* @flame-lazy:diagram-rendering */ "pele/lazy"),
    // Measure with the same loaded faces the generated SVG will use.
    Promise.allSettled([
      document.fonts.load(`${typography.fontSize}px ${typography.fontFamily}`),
      document.fonts.load(`${typography.fontSize}px ${typography.fontFamilyMono}`),
    ]),
  ]);
  const { svg } = await renderAsync(code, {
    idPrefix,
    ...typography,
    autoDirection: false,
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
  return new XMLSerializer().serializeToString(root) as RenderedMermaidSvg;
}

// The lightbox and transcript coexist, so each copy needs its own SVG fragment IDs.
export function copyMermaidSvg(svg: RenderedMermaidSvg, prefix: string): RenderedMermaidSvg {
  const root = svgRoot(svg);
  scopeReferences(root, prefix);
  return new XMLSerializer().serializeToString(root) as RenderedMermaidSvg;
}
