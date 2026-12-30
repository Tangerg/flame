import {
  Children,
  cloneElement,
  isValidElement,
  type ReactElement,
  type ReactNode,
} from "react";
import type { Blockquote, Root } from "mdast";
import { visit } from "unist-util-visit";

export const CALLOUT_KINDS = [
  "note",
  "tip",
  "important",
  "warning",
  "caution",
] as const;

export type CalloutKind = (typeof CALLOUT_KINDS)[number];

const MARKER = /^\[!([a-z]+)\](?:[ \t]+|\r?\n|$)(?:\r?\n)?/i;

function readCalloutMarker(
  text: string,
): { kind: CalloutKind; rest: string } | null {
  const match = MARKER.exec(text);
  const kind = CALLOUT_KINDS.find(
    (known) => known === match?.[1]?.toLowerCase(),
  );
  return match && kind ? { kind, rest: text.slice(match[0].length) } : null;
}

function authoredMarker(quote: Blockquote, source: string) {
  const lead = quote.children[0];
  if (lead?.type !== "paragraph") return null;
  const start = lead.position?.start.offset;
  const end = lead.position?.end.offset;
  if (start === undefined || end === undefined) return null;
  return readCalloutMarker(source.slice(start, end));
}

function claimCallout(quote: Blockquote, source: string): void {
  const authored = authoredMarker(quote, source);
  if (!authored) return;
  const lead = quote.children[0];
  if (lead?.type !== "paragraph") return;
  const text = lead.children[0];
  if (text?.type !== "text") return;
  const marker = readCalloutMarker(text.value);
  if (marker?.kind !== authored.kind) return;
  if (marker.rest) {
    text.value = marker.rest;
  } else {
    lead.children.splice(0, lead.children[1]?.type === "break" ? 2 : 1);
  }
  if (lead.children.length === 0) quote.children.shift();
  quote.data = { ...quote.data, hProperties: { dataCallout: marker.kind } };
}

export function remarkCallouts() {
  return (tree: Root, file: { value: unknown }): void => {
    const source = String(file.value);
    visit(tree, "blockquote", (quote) => claimCallout(quote, source));
  };
}

const HOLDS_BLOCKS = new Set([
  "root",
  "blockquote",
  "listItem",
  "footnoteDefinition",
]);

/** What a fence says after its language would be lost where HTML is parsed again. */
export function remarkFenceNotes() {
  return (tree: Root): void => {
    visit(tree, "code", (code) => {
      if (code.meta) {
        code.data = { ...code.data, hProperties: { dataNote: code.meta } };
      }
    });
  };
}

/** The file a fence names, as in `title="totals.ts"`, says more than its language. */
export function fenceCaption(language = "", note = "") {
  const named = /\b(?:title|file(?:name)?)=(?:"([^"]+)"|'([^']+)'|(\S+))/.exec(
    note,
  );
  return named
    ? (named[1] ?? named[2] ?? named[3])
    : `${language} ${note}`.trim();
}

/** A block of HTML that is read as text keeps its lines. */
export function remarkLiteralHtml() {
  return (tree: Root): void => {
    visit(tree, "html", (html, index, parent) => {
      if (!parent || index === undefined || !HOLDS_BLOCKS.has(parent.type)) {
        return;
      }
      parent.children[index] = {
        type: "paragraph",
        position: html.position,
        data: { hProperties: { dataLiteral: "" } },
        children: [
          { type: "text", value: html.value, position: html.position },
        ],
      };
    });
  };
}

/** One line has no blocks, so a number or a dash at its start is part of it, and so is HTML. */
export function remarkOneLine(this: { data(): object }) {
  const syntax = this.data() as { micromarkExtensions?: object[] };
  (syntax.micromarkExtensions ??= []).push({
    disable: {
      null: [
        "blockQuote",
        "codeFenced",
        "codeIndented",
        "definition",
        "headingAtx",
        "htmlFlow",
        "htmlText",
        "list",
        "setextUnderline",
        "thematicBreak",
      ],
    },
  });
}

export function visibleText(children: ReactNode): string {
  return Children.toArray(children)
    .map((child) => {
      if (typeof child === "string" || typeof child === "number") {
        return String(child);
      }
      return isValidElement<{ children?: ReactNode }>(child)
        ? visibleText(child.props.children)
        : "";
    })
    .join("");
}

const WHITESPACE_ONLY = /^\s*$/;

type MarkdownElementProps = {
  children?: ReactNode;
  node?: { tagName?: string };
  checked?: boolean;
  type?: string;
};

function markdownTag(element: ReactElement<MarkdownElementProps>): string {
  return (
    element.props.node?.tagName ??
    (typeof element.type === "string" ? element.type : "")
  );
}

const BLOCK_TAGS = new Set([
  "p",
  "ul",
  "ol",
  "blockquote",
  "pre",
  "table",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "hr",
]);

export function taskListContent(
  children: ReactNode,
): { checked: boolean; label: string; children: ReactNode } | null {
  const items = Children.toArray(children).filter(
    (child) => !(typeof child === "string" && WHITESPACE_ONLY.test(child)),
  );
  const lead = items[0];
  const paragraph =
    isValidElement<MarkdownElementProps>(lead) && markdownTag(lead) === "p"
      ? lead
      : null;
  const [checkbox, ...content] = paragraph
    ? Children.toArray(paragraph.props.children)
    : items;
  if (
    !isValidElement<MarkdownElementProps>(checkbox) ||
    markdownTag(checkbox) !== "input" ||
    checkbox.props.type !== "checkbox"
  ) {
    return null;
  }

  const blockIndex = content.findIndex(
    (child) =>
      isValidElement<MarkdownElementProps>(child) &&
      BLOCK_TAGS.has(markdownTag(child)),
  );
  return {
    checked: checkbox.props.checked === true,
    label: visibleText(
      paragraph || blockIndex < 0 ? content : content.slice(0, blockIndex),
    ).trim(),
    children: paragraph
      ? [cloneElement(paragraph, { children: content }), ...items.slice(1)]
      : content,
  };
}
