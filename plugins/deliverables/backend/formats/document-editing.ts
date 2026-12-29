import {
  DEFAULT_PARAGRAPH_STYLE,
  type DocumentOperation,
} from "../../contracts/content";
import { MAIN_PARTS, OfficePackage, relationshipsPath } from "./archive";
import { bodyBlocks, documentBody, type BodyBlock } from "./document-blocks";
import { textPatches } from "./text-edits";
import {
  attribute,
  escapeXML,
  namespaces,
  openTag,
  patchXML,
  tagName,
  type XmlDocument,
  type XmlNode,
  type XmlPatch,
} from "./xml";

type Of<T extends DocumentOperation["type"]> = Extract<
  DocumentOperation,
  { type: T }
>;

const isWord = (node: XmlNode, local: string) =>
  node.uri === namespaces.word && node.local === local;

function assertStylesDefined(archive: OfficePackage, styles: Set<string>) {
  styles.delete(DEFAULT_PARAGRAPH_STYLE);
  if (!styles.size) return;
  const defined = new Set(
    archive.parts.has("word/styles.xml")
      ? archive
          .xml("word/styles.xml")
          .nodes.filter(
            (node) =>
              isWord(node, "style") &&
              attribute(node, namespaces.word, "type") === "paragraph",
          )
          .map((node) => attribute(node, namespaces.word, "styleId"))
      : [],
  );
  for (const style of styles) {
    if (!defined.has(style)) {
      throw new Error(
        `paragraph style ${style} is not defined in this document`,
      );
    }
  }
}

function paragraphMarkup(
  body: XmlNode,
  text: string,
  style: string | undefined,
  link: string | undefined,
): string {
  const p = tagName(body, "p");
  const pPr = tagName(body, "pPr");
  const pStyle = tagName(body, "pStyle");
  const r = tagName(body, "r");
  const rPr = tagName(body, "rPr");
  const rStyle = tagName(body, "rStyle");
  const hyperlink = tagName(body, "hyperlink");
  const t = tagName(body, "t");
  const val = tagName(body, "val");
  // An empty run keeps the new paragraph's text editable with replaceText.
  const run = `<${r}>${link ? `<${rPr}><${rStyle} ${val}="Hyperlink"/></${rPr}>` : ""}<${t} xml:space="preserve">${escapeXML(text)}</${t}></${r}>`;
  const content = link
    ? `<${hyperlink} xmlns:r="${namespaces.officeRelationships}" r:id="${escapeXML(link)}">${run}</${hyperlink}>`
    : run;
  return `<${p}>${style ? `<${pPr}><${pStyle} ${val}="${style}"/></${pPr}>` : ""}${content}</${p}>`;
}

function addHyperlinks(
  archive: OfficePackage,
  operations: DocumentOperation[],
) {
  const targets = new Set(
    operations.flatMap((operation) =>
      "url" in operation && operation.url !== undefined ? [operation.url] : [],
    ),
  );
  const links = new Map<string, string>();
  if (!targets.size) return links;
  const part = relationshipsPath(MAIN_PARTS.docx);
  const document = archive.parts.has(part) ? archive.xml(part) : undefined;
  const type = `${namespaces.officeRelationships}/hyperlink`;
  const used = new Set<string>();
  for (const relation of document?.root.children ?? []) {
    const { Id, Type, Target, TargetMode } = relation.attributes;
    if (!Id) continue;
    used.add(Id);
    if (Type === type && TargetMode === "External" && Target) {
      links.set(Target, Id);
    }
  }
  const added: string[] = [];
  const name = document
    ? tagName(document.root, "Relationship")
    : "Relationship";
  let next = 1;
  for (const target of targets) {
    if (links.has(target)) continue;
    let id = `rIdFlameLink${next++}`;
    while (used.has(id)) {
      id = `rIdFlameLink${next++}`;
    }
    links.set(target, id);
    added.push(
      `<${name} Id="${id}" Type="${type}" Target="${escapeXML(target)}" TargetMode="External"/>`,
    );
  }
  if (added.length) {
    const entries = added.join("");
    if (!document) {
      archive.setXML(
        part,
        `<Relationships xmlns="${namespaces.relationships}">${entries}</Relationships>`,
      );
    } else {
      const root = document.root;
      archive.setXML(
        part,
        patchXML(document.source, [
          root.selfClosing
            ? {
                start: root.start,
                end: root.end,
                value: `${openTag(root)}${entries}</${root.name}>`,
              }
            : { start: root.closeStart, end: root.closeStart, value: entries },
        ]),
      );
    }
  }
  return links;
}

function stylePatch(paragraph: XmlNode, style: string): XmlPatch[] {
  const pPr = paragraph.children.find((node) => isWord(node, "pPr"));
  const pStyle = pPr?.children.find((node) => isWord(node, "pStyle"));
  const markup = `<${tagName(paragraph, "pStyle")} ${tagName(paragraph, "val")}="${style}"/>`;
  if (pStyle) {
    return [
      {
        start: pStyle.start,
        end: pStyle.end,
        value: style === DEFAULT_PARAGRAPH_STYLE ? "" : markup,
      },
    ];
  }
  if (style === DEFAULT_PARAGRAPH_STYLE) return [];
  if (pPr && !pPr.selfClosing) {
    return [{ start: pPr.openEnd, end: pPr.openEnd, value: markup }];
  }
  const properties = `<${tagName(paragraph, "pPr")}>${markup}</${tagName(paragraph, "pPr")}>`;
  if (pPr) return [{ start: pPr.start, end: pPr.end, value: properties }];
  if (paragraph.selfClosing) {
    return [
      {
        start: paragraph.start,
        end: paragraph.end,
        value: `<${paragraph.name}>${properties}</${paragraph.name}>`,
      },
    ];
  }
  return [
    { start: paragraph.openEnd, end: paragraph.openEnd, value: properties },
  ];
}

// Every block operation names the block it read by position and exact XML, so
// a block that changed or moved since that read is refused.
function blockPatches(
  document: XmlDocument,
  operations: DocumentOperation[],
  links: Map<string, string>,
): XmlPatch[] {
  const body = documentBody(document);
  const blocks = new Map(
    bodyBlocks(document).map((block) => [block.id, block]),
  );
  const target = (id: string, expect: string): BodyBlock => {
    const block = blocks.get(id);
    if (!block) {
      throw new Error("block identifier does not belong to this document");
    }
    if (block.expect !== expect) {
      throw new Error("block precondition does not match the exact revision");
    }
    return block;
  };
  const section = body.children.find((node) => isWord(node, "sectPr"));
  // Paragraphs inserted at one position keep their operation order.
  const inserted = new Map<number, string[]>();
  const insert = (
    position: number,
    text: string,
    style?: string,
    url?: string,
  ) =>
    inserted.set(position, [
      ...(inserted.get(position) ?? []),
      paragraphMarkup(body, text, style, url ? links.get(url) : undefined),
    ]);
  const patches: XmlPatch[] = [];
  for (const operation of operations) {
    switch (operation.type) {
      case "appendParagraph":
        insert(
          section?.start ?? body.closeStart,
          operation.text,
          operation.style,
          operation.url,
        );
        break;
      case "insertParagraph":
        insert(
          operation.after === undefined
            ? body.openEnd
            : target(operation.after, operation.expect!).node.end,
          operation.text,
          operation.style,
          operation.url,
        );
        break;
      case "deleteBlock": {
        const { node } = target(operation.id, operation.expect);
        patches.push({ start: node.start, end: node.end, value: "" });
        break;
      }
      case "setParagraphStyle": {
        const { node } = target(operation.id, operation.expect);
        if (!isWord(node, "p")) {
          throw new Error("paragraph styles apply only to paragraphs");
        }
        patches.push(...stylePatch(node, operation.style));
        break;
      }
    }
  }
  for (const [position, markup] of inserted) {
    patches.push({ start: position, end: position, value: markup.join("") });
  }
  return patches;
}

export function editDocument(
  archive: OfficePackage,
  operations: DocumentOperation[],
): Uint8Array {
  assertStylesDefined(
    archive,
    new Set(
      operations.flatMap((operation) =>
        "style" in operation && operation.style ? [operation.style] : [],
      ),
    ),
  );
  const edits = textPatches(
    archive,
    operations.filter(
      (operation): operation is Of<"replaceText"> =>
        operation.type === "replaceText",
    ),
  );
  const document = archive.xml(MAIN_PARTS.docx);
  // One patch set per part, so a block edit overlapping a text edit is refused.
  edits.set(MAIN_PARTS.docx, [
    ...(edits.get(MAIN_PARTS.docx) ?? []),
    ...blockPatches(
      document,
      operations.filter((operation) => operation.type !== "replaceText"),
      addHyperlinks(archive, operations),
    ),
  ]);
  for (const [part, patches] of edits) {
    archive.patch(part, patches);
  }
  return archive.save();
}
