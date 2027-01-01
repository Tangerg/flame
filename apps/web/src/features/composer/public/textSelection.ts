import { DIFFS_TAG_NAME } from "@pierre/diffs";
import { quotedLineRangeOf, quotedReaderOf, isConcealed } from "@flame/ui";
import type { TextSelectionAction, TextSelectionInvocation } from "@flame/component-sdk";
import { withReferenceSource } from "@flame/component-sdk/view-reference";
import { defineExtensionPoint } from "@/extensions/contracts";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { formatFileRef } from "@/features/agent/public/fileRefs";
import type { ComposerAccess } from "./composer";
import { selectedSource } from "@/lib/highlight/sourceSelection";
import { excerptText, isOfMarkdown, selectedExcerpt } from "@/ui/atoms/excerpt";
import { transcriptSourceAt, transcriptSourceHref } from "@/ui/agent/transcript-source";
import {
  capturedFileReference,
  fileReferenceHref,
} from "@/features/workspace/public/fileReference";

export const TEXT_SELECTION_ACTION = defineExtensionPoint<TextSelectionAction>({
  id: "flame.composer.textSelectionAction",
  keying: "single",
  keyOf: (action) => action.id,
});

export function useTextSelectionActions() {
  return useExtensionPoint(TEXT_SELECTION_ACTION);
}

export interface CapturedTextSelection {
  readonly range: StaticRange;
  readonly invocation: TextSelectionInvocation;
}

export function captureTextSelection(
  captureAddReference: ComposerAccess["captureAddReference"],
  trigger?: Node,
): CapturedTextSelection | null {
  const selection = document.getSelection();
  if (!selection) return null;
  const excerpt = selectedExcerpt(selection);
  const isProse = excerpt && isOfMarkdown(excerpt);
  // WebKit can report a collapsed document selection for selected shadow text.
  const text = isProse ? excerptText(excerpt) : selection.toString();
  if (!text.trim()) return null;
  const shadows = [...document.querySelectorAll(DIFFS_TAG_NAME)].flatMap((element) =>
    element.shadowRoot ? [element.shadowRoot] : [],
  );
  const range = isProse
    ? new StaticRange(excerpt)
    : selection.getComposedRanges({ shadowRoots: shadows })[0];
  if (!range || range.collapsed) return null;
  const reader = quotedReaderOf(range.startContainer);
  if (
    !reader?.host.isConnected ||
    reader.host !== quotedReaderOf(range.endContainer)?.host ||
    (trigger && reader.host !== quotedReaderOf(trigger)?.host) ||
    isConcealed(reader.host)
  ) {
    return null;
  }
  const addReference = captureAddReference();
  const composer = { addReference };
  if (reader.source.kind !== "file") {
    const source = transcriptSourceAt(reader.source.kind === "message" ? "message" : "tool", {
      range,
      text,
    });
    if (source) {
      const href = transcriptSourceHref(source);
      composer.addReference = (reference) =>
        addReference({ ...reference, text: withReferenceSource(reference.text, href) });
    }
    return { range, invocation: { source: reader.source, text, composer } };
  }
  // A reader that draws only a part of its source knows the whole selection.
  const selected = selectedSource(reader.host);
  const first = quotedLineRangeOf(range.startContainer);
  const last = quotedLineRangeOf(range.endContainer);
  const lines: [number, number] | undefined = selected
    ? [selected.startLine, selected.endLine]
    : first && last
      ? [Math.min(first[0], last[0]), Math.max(first[1], last[1])]
      : undefined;
  const path = reader.source.path;
  const reference = lines ? formatFileRef({ path, line: lines[0], column: 0 }, lines[1]) : path;
  const fileSource = lines && capturedFileReference(reader.host, lines);
  if (fileSource) {
    const href = fileReferenceHref(fileSource);
    composer.addReference = (quote) =>
      addReference({ ...quote, text: withReferenceSource(quote.text, href) });
  }
  return {
    range,
    invocation: { source: { kind: "file", reference }, text: selected?.text ?? text, composer },
  };
}
