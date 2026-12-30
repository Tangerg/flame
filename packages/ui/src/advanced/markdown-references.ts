import { visit } from "unist-util-visit";

export function isMarkdownFragment(value: string): boolean {
  return value.startsWith("#");
}

type Tree = Parameters<typeof visit>[0];

type ReferenceElement = {
  type: "element";
  tagName: string;
  properties: Record<string, unknown>;
  children: Array<{ type: string; properties?: Record<string, unknown> }>;
};

const isElement = (node: Tree): node is ReferenceElement =>
  node.type === "element";

type Text = Tree & { value: string };

const isText = (node: Tree): node is Text => node.type === "text";

function textOf(tree: Tree): string {
  let text = "";
  visit(tree, isText, ({ value }) => {
    text += value;
  });
  return text;
}

/** The name GitHub gives a heading, which tables of contents are written with. */
const slugOf = (heading: string) =>
  heading
    .toLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, "")
    .replaceAll(" ", "-");

function decoded(fragment: string): string {
  try {
    return decodeURIComponent(fragment);
  } catch {
    return fragment;
  }
}

/**
 * Makes the names in a text its own, since several texts can share a page, and
 * leads its links to them. A link to a place that is not in the text keeps its
 * label alone.
 */
export function rehypePlaces(prefix: string) {
  return (tree: Tree): void => {
    const places = new Set<string>();
    const slugs = new Map<string, number>();
    visit(tree, isElement, (node) => {
      const { properties } = node;
      let name = properties.id ?? properties.name;
      delete properties.name;
      if (!name && /^h[1-6]$/.test(node.tagName)) {
        const slug = slugOf(textOf(node));
        const earlier = slugs.get(slug) ?? 0;
        slugs.set(slug, earlier + 1);
        name = earlier ? `${slug}-${earlier}` : slug;
      }
      if (name) {
        properties.id = `${prefix}${name}`;
        places.add(`${prefix}${name}`);
      }
      if (Array.isArray(properties.ariaDescribedBy)) {
        properties.ariaDescribedBy = properties.ariaDescribedBy.map(
          (id) => `${prefix}${id}`,
        );
      }
    });
    visit(tree, isElement, ({ tagName, properties }) => {
      const { href } = properties;
      if (tagName !== "a" || typeof href !== "string") return;
      if (!isMarkdownFragment(href)) return;
      const name = decoded(href.slice(1));
      const place = [name, name.toLowerCase()]
        .map((name) => prefix + name)
        .find((id) => places.has(id));
      if (place) {
        properties.href = `#${place}`;
      } else {
        delete properties.href;
      }
    });
  };
}

export function rehypeFootnoteLabels(prefix: string) {
  const labelId = `${prefix}footnote-label`;
  return (tree: Tree): void => {
    visit(tree, isElement, (node) => {
      // mdast-util-to-hast scopes fn/fnref but leaves the supporting label global.
      if (
        node.tagName === "section" &&
        Object.hasOwn(node.properties, "dataFootnotes")
      ) {
        for (const child of node.children) {
          if (
            child.type === "element" &&
            child.properties?.id === "footnote-label"
          ) {
            child.properties.id = labelId;
          }
        }
      }
      if (
        node.tagName === "a" &&
        Object.hasOwn(node.properties, "dataFootnoteRef")
      ) {
        node.properties.ariaDescribedBy = [labelId];
      }
    });
  };
}
