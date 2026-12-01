import type { TranscriptSearchInput } from "@flame/component-sdk";
import { transcriptTextPresentation } from "@flame/component-sdk/transcript-search";
import { isChatSearchHighlightMarker } from "./searchHighlights";

export interface MessageMatch {
  readonly range: Range;
  readonly message: HTMLElement;
  readonly occurrence: number;
}
function escapeRegExp(value: string): string {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

function isHidden(element: Element, style: CSSStyleDeclaration): boolean {
  return (
    element.matches("[hidden], [inert]") ||
    style.display === "none" ||
    style.visibility === "hidden" ||
    style.visibility === "collapse"
  );
}

function collapsesHorizontalSpace(style: CSSStyleDeclaration): boolean {
  const mode = style.getPropertyValue("white-space-collapse");
  if (mode) return mode === "collapse" || mode === "preserve-breaks";
  return (
    style.whiteSpace === "normal" ||
    style.whiteSpace === "nowrap" ||
    style.whiteSpace === "pre-line"
  );
}

function hasHiddenAncestor(
  element: Element,
  reader: TranscriptSearchInput,
): boolean {
  for (
    let ancestor = element.parentElement;
    ancestor;
    ancestor = ancestor.parentElement
  ) {
    const style = getComputedStyle(ancestor);
    if (
      isHidden(ancestor, style) ||
      transcriptTextPresentation(reader, ancestor) === "assistive"
    )
      return true;
  }
  return false;
}

type FlowText = { node: Text; collapseSpace: boolean };

function collectTextFlows(
  messageRoot: HTMLElement,
  reader: TranscriptSearchInput,
): FlowText[][] {
  const flows: FlowText[][] = [];
  let flow: FlowText[] = [];

  const endFlow = () => {
    if (flow.length > 0) flows.push(flow);
    flow = [];
  };

  // Positioned SVG runs can share a baseline across inline formatting.
  const followDiagramLine = (element: Element, line: { y: string | null }) => {
    if (!element.matches("tspan[x][y]")) return;
    const y = element.getAttribute("y");
    if (line.y !== y) endFlow();
    line.y = y;
  };

  const visit = (
    node: Node,
    collapseSpace = false,
    diagramLine?: { y: string | null },
  ) => {
    if (node.nodeType === Node.TEXT_NODE) {
      flow.push({ node: node as Text, collapseSpace });
      return;
    }
    if (
      node.nodeType !== Node.ELEMENT_NODE ||
      isChatSearchHighlightMarker(node)
    )
      return;

    const element = node as Element;
    const style = getComputedStyle(element);
    const presentation = transcriptTextPresentation(reader, element);
    if (isHidden(element, style) || presentation === "assistive") return;
    if (element.nodeName === "BR" || presentation === "action") {
      endFlow();
      return;
    }

    const sourceLines = reader.literalSource?.linesAt(element);
    if (sourceLines !== undefined) {
      endFlow();
      for (const sourceLine of sourceLines) {
        const texts = sourceLine.ownerDocument.createTreeWalker(
          sourceLine,
          NodeFilter.SHOW_TEXT,
        );
        for (let text = texts.nextNode(); text; text = texts.nextNode())
          flow.push({ node: text as Text, collapseSpace: false });
        endFlow();
      }
      return;
    }

    const line = reader.isDiagramText(element)
      ? { y: element.getAttribute("y") }
      : diagramLine;
    if (line) followDiagramLine(element, line);

    // Formatting splits text nodes without splitting a phrase.
    const inline = element !== messageRoot && inlineDisplay(style);
    const collapseChildren =
      collapsesHorizontalSpace(style) && !element.closest("code, pre");
    if (!inline) endFlow();
    for (const child of element.childNodes)
      visit(child, collapseChildren, line);
    if (!inline) endFlow();
  };

  visit(messageRoot);
  return flows;
}

function inlineDisplay(style: CSSStyleDeclaration): boolean {
  return style.display === "contents" || style.display.startsWith("inline");
}

function findFlowRanges(
  flow: FlowText[],
  pattern: RegExp,
  ranges: Range[],
): void {
  const adjustments: { offset: number; removed: number }[] = [];
  let text = "";
  let sourceLength = 0;
  let previousSpaceEnd = -1;
  let removed = 0;
  const segments = flow.map(({ node, collapseSpace }) => {
    const start = sourceLength;
    sourceLength += node.length;
    if (collapseSpace) {
      text += node.data.replace(/[ \t]+/g, (spaces, offset: number) => {
        const continuesRun = start + offset === previousSpaceEnd;
        previousSpaceEnd = start + offset + spaces.length;
        const hidden = spaces.length - (continuesRun ? 0 : 1);
        if (hidden > 0) {
          removed += hidden;
          adjustments.push({ offset: previousSpaceEnd - removed, removed });
        }
        return continuesRun ? "" : " ";
      });
    } else {
      text += node.data;
    }
    return { node, start, end: sourceLength };
  });

  // Match boundaries advance in order, and the end of a projected space includes its full source run.
  let nextAdjustment = 0;
  const toSourceOffset = (offset: number): number => {
    while (
      nextAdjustment < adjustments.length &&
      adjustments[nextAdjustment]!.offset <= offset
    ) {
      nextAdjustment++;
    }
    return offset + (adjustments[nextAdjustment - 1]?.removed ?? 0);
  };

  for (const match of text.matchAll(pattern)) {
    const start = toSourceOffset(match.index);
    const end = toSourceOffset(match.index + match[0].length);
    // Every non-empty match lies within this flow, so both character offsets have a segment.
    const first = segments.find((segment) => segment.end > start)!;
    const last = segments.find((segment) => segment.end >= end)!;

    const range = document.createRange();
    range.setStart(first.node, start - first.start);
    range.setEnd(last.node, end - last.start);
    ranges.push(range);
  }
}

// Virtual rows are not kept in document order, so the reader's row order decides.
export function findMessageMatches(
  query: string,
  reader: TranscriptSearchInput,
): MessageMatch[] {
  if (!query) return [];

  const pattern = new RegExp(escapeRegExp(query), "gi");
  const matches: MessageMatch[] = [];
  const messageRoots = [
    ...reader.scrollport.querySelectorAll<HTMLElement>(reader.messageSelector),
  ].flatMap((element) => {
    const index = reader.indexOf(element);
    return index === undefined ? [] : [{ element, index }];
  });
  messageRoots.sort((a, b) => a.index - b.index);

  for (const { element: messageRoot } of messageRoots) {
    if (hasHiddenAncestor(messageRoot, reader)) continue;
    const ranges: Range[] = [];
    for (const flow of collectTextFlows(messageRoot, reader)) {
      findFlowRanges(flow, pattern, ranges);
    }
    matches.push(
      ...ranges.map((range, occurrence) => ({
        range,
        message: messageRoot,
        occurrence,
      })),
    );
  }

  return matches;
}

export function observeMessageChanges(
  reader: TranscriptSearchInput,
  changed: () => void,
): () => void {
  const observer = new MutationObserver((records) => {
    if (
      records.some((record) => changesMessage(record, reader.messageSelector))
    )
      changed();
  });
  observer.observe(reader.scrollport, {
    childList: true,
    characterData: true,
    subtree: true,
    attributes: true,
    attributeFilter: ["hidden", "inert", "class", "style"],
  });
  const unsubscribe = reader.literalSource?.subscribe(changed);
  return () => {
    observer.disconnect();
    unsubscribe?.();
  };
}

function changesMessage(record: MutationRecord, selector: string): boolean {
  const changedNodes = [...record.addedNodes, ...record.removedNodes];
  if (
    changedNodes.length > 0 &&
    changedNodes.every(isChatSearchHighlightMarker)
  )
    return false;
  const target =
    record.target instanceof Element
      ? record.target
      : record.target.parentElement;
  if (target?.closest(selector)) return true;
  if (record.type === "attributes" && target?.querySelector(selector))
    return true;
  return changedNodes.some(
    (node) =>
      node instanceof Element &&
      (node.matches(selector) || node.querySelector(selector)),
  );
}
