import { DIFFS_TAG_NAME } from "@pierre/diffs";
import { quotedLineRangeOf, quotedReaderOf, isConcealed } from "@flame/ui";
import type { TextSelectionAction, TextSelectionInvocation } from "@flame/component-sdk";
import { withReferenceSource } from "@flame/component-sdk/view-reference";
import { defineExtensionPoint } from "@/extensions/contracts";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { formatFileRef } from "@/features/agent/public/fileRefs";
import type { ComposerAccess } from "./composer";
import { fileContentRows } from "@/lib/highlight/pierreMarkup";
import { transcriptSourceAt, transcriptSourceHref } from "@/ui/agent/transcript-source";
import { capturedFileReference, fileReferenceHref } from "@/features/workspace/public/fileReference";

export const TEXT_SELECTION_ACTION = defineExtensionPoint<TextSelectionAction>({
  id: "flame.composer.textSelectionAction",
  keying: "single",
  keyOf: (action) => action.id,
});

export function useTextSelectionActions() {
  return useExtensionPoint(TEXT_SELECTION_ACTION);
}

export function captureTextSelection(
  captureAddReference: ComposerAccess["captureAddReference"],
  trigger?: Node,
): TextSelectionInvocation | null {
  const selection = document.getSelection();
  if (!selection) return null;
  // WebKit can report a collapsed document selection for selected shadow text.
  const text = selection.toString();
  if (!text.trim()) return null;
  const shadows = [...document.querySelectorAll(DIFFS_TAG_NAME)].flatMap((element) =>
    element.shadowRoot ? [element.shadowRoot] : [],
  );
  const range = selection.getComposedRanges({ shadowRoots: shadows })[0];
  if (!range || range.collapsed) return null;
  const reader = quotedReaderOf(range.startContainer);
  if (
    !reader?.host.isConnected ||
    reader.host !== quotedReaderOf(range.endContainer)?.host ||
    (trigger && reader.host !== quotedReaderOf(trigger)?.host) ||
    isConcealed(reader.host)
  )
    return null;
  const addReference = captureAddReference();
  const composer = { addReference };
  if (reader.source.kind !== "file") {
    const source = transcriptSourceAt(
      reader.source.kind === "message" ? "message" : "tool",
      range.startContainer,
      range.endContainer,
    );
    if (source) {
      const href = transcriptSourceHref(source);
      composer.addReference = (reference) =>
        addReference({ ...reference, text: withReferenceSource(reference.text, href) });
    }
    return { source: reader.source, text, composer };
  }
  const first = quotedLineRangeOf(range.startContainer);
  const last = quotedLineRangeOf(range.endContainer);
  const lines: [number, number] | null =
    first !== null && last !== null
      ? [Math.min(first[0], last[0]), Math.max(first[1], last[1])]
      : wholeSourceLineRange(range);
  const path = reader.source.path;
  const reference = lines ? formatFileRef({ path, line: lines[0], column: 0 }, lines[1]) : path;
  const fileSource = lines && capturedFileReference(reader.host, lines);
  if (fileSource) {
    const href = fileReferenceHref(fileSource);
    composer.addReference = (quote) =>
      addReference({ ...quote, text: withReferenceSource(quote.text, href) });
  }
  return { source: { kind: "file", reference }, text, composer };
}

function wholeSourceLineRange(range: StaticRange): [number, number] | null {
  const { startContainer: content, endContainer, startOffset, endOffset } = range;
  if (
    content !== endContainer ||
    startOffset !== 0 ||
    endOffset !== content.childNodes.length ||
    !(content instanceof HTMLElement)
  )
    return null;
  const rows = fileContentRows(content);
  const root = content.getRootNode();
  if (!rows || !(root instanceof ShadowRoot) || root.host.localName !== DIFFS_TAG_NAME) return null;

  // Select All addresses the source column; its marked rows carry the served bounds.
  let first: number | null = null;
  let last: number | null = null;
  for (const row of rows) {
    const line = quotedLineRangeOf(row);
    if (line === null) continue;
    first ??= line[0];
    last = line[1];
  }
  return first !== null && last !== null ? [first, last] : null;
}
