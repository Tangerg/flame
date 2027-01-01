import * as stylex from "@stylexjs/stylex";
import { color } from "@flame/ui/tokens.stylex";
import {
  $applyNodeReplacement,
  $createLineBreakNode,
  $createParagraphNode,
  $createRangeSelectionFromDom,
  $createTextNode,
  $getNodeByKey,
  $getPreviousSelection,
  $getRoot,
  $getSelection,
  $getState,
  $isElementNode,
  $isLineBreakNode,
  $isRangeSelection,
  $isTextNode,
  $setSelection,
  $setState,
  CLEAR_HISTORY_COMMAND,
  createState,
  DecoratorNode,
  HISTORY_PUSH_TAG,
  isSelectionWithinEditor,
  SKIP_DOM_SELECTION_TAG,
  SKIP_SCROLL_INTO_VIEW_TAG,
  type DOMExportOutput,
  type EditorState,
  type LexicalEditor,
  type LexicalNode,
  type NodeKey,
  type PointType,
  type RangeSelection,
  type SerializedLexicalNode,
} from "lexical";
import { DraftContent, type DraftSegment } from "@/features/composer/domain/draft";
import type { ComposerDraft, DraftTextBlocks } from "@/features/composer/domain/composerDraft";
import {
  formatWorkspaceFileMention,
  workspaceFileMentionLabel,
} from "@/features/agent/public/fileRefs";

type SerializedFileReference = SerializedLexicalNode & { filePath: string };

const styles = stylex.create({
  mention: {
    color: color.accentSoftForeground,
    overflowWrap: "anywhere",
  },
});

class FileReferenceNode extends DecoratorNode<null> {
  readonly __filePath: string;
  static override getType() {
    return "file-reference";
  }
  static override clone(node: FileReferenceNode) {
    return new FileReferenceNode(node.__filePath, node.__key);
  }
  constructor(path: string, key?: NodeKey) {
    super(key);
    this.__filePath = path;
  }
  static override importJSON(value: SerializedFileReference) {
    if (typeof value.filePath !== "string" || !value.filePath) {
      throw new Error("invalid serialized file reference");
    }
    return $createFileReference(value.filePath);
  }
  override exportJSON(): SerializedFileReference {
    return { ...super.exportJSON(), filePath: this.__filePath };
  }
  override getTextContent(): string {
    return formatWorkspaceFileMention(this.__filePath);
  }
  override createDOM(): HTMLElement {
    const label = document.createElement("span");
    label.className = stylex.props(styles.mention).className ?? "";
    label.dir = "auto";
    label.textContent = workspaceFileMentionLabel(this.__filePath);
    label.title = this.__filePath;
    return label;
  }
  override updateDOM(): boolean {
    return false;
  }
  override exportDOM(): DOMExportOutput {
    return { element: document.createTextNode(this.getTextContent()) };
  }
  override isKeyboardSelectable(): boolean {
    return false;
  }
}

export const COMPOSER_NODES = [FileReferenceNode];

// The editor owns undo, including a paste that adds no visible text to the field.
// Blocks stay on its root, out of selections, clipboard data and serialized nodes.
const pastedText = createState("flamePastedText", {
  parse: (): DraftTextBlocks => ({ beforeEditor: [], afterEditor: [] }),
  unparse: () => undefined,
});

export function $setTextBlocks(blocks: DraftTextBlocks): void {
  $setState($getRoot(), pastedText, blocks);
}

export function readTextBlocks(state: EditorState): DraftTextBlocks {
  return state.read(() => $getState($getRoot(), pastedText));
}

export function readRange(editor: LexicalEditor): RangeSelection | null {
  return editor.read("pending", () => {
    // Blur can beat the selectionchange for the last arrow key.
    const dom = editor.getRootElement()?.ownerDocument.getSelection();
    if (dom && isSelectionWithinEditor(editor, dom.anchorNode, dom.focusNode)) {
      const range = $createRangeSelectionFromDom(dom, editor);
      if (range) return range;
    }
    const selection = $getSelection() ?? $getPreviousSelection();
    return $isRangeSelection(selection) ? selection.clone() : null;
  });
}

function $pointStillExists(point: PointType): boolean {
  const node = $getNodeByKey(point.key);
  if (!node?.isAttached()) return false;
  return point.type === "text"
    ? $isTextNode(node) && point.offset <= node.getTextContentSize()
    : $isElementNode(node) && point.offset <= node.getChildrenSize();
}

export function $restoreRange(range: RangeSelection | null): RangeSelection | null {
  if (!range || !$pointStillExists(range.anchor) || !$pointStillExists(range.focus)) return null;
  const selection = range.clone();
  $setSelection(selection);
  return selection;
}

export function restoreEditorFocus(
  editor: LexicalEditor,
  range: RangeSelection | null | "end",
): boolean {
  const root = editor.getRootElement();
  if (!root) return false;
  root.focus({ preventScroll: true });
  if (root.ownerDocument.activeElement !== root) return false;
  if (!editor.isEditable() || editor.isComposing()) return true;
  if (range === "end") {
    editor.update(() => $getRoot().selectEnd(), { discrete: true });
    return true;
  }
  let restored = false;
  if (range) {
    editor.update(
      () => {
        restored = $restoreRange(range) !== null;
      },
      { discrete: true, tag: SKIP_SCROLL_INTO_VIEW_TAG },
    );
  }
  if (!restored) editor.focus();
  return true;
}

export function $createFileReference(path: string): FileReferenceNode {
  return $applyNodeReplacement(new FileReferenceNode(path));
}

// Plain text is one paragraph: Lexical joins sibling paragraphs with a blank line.
export function $restoreContent(content: DraftContent): void {
  const paragraph = $createParagraphNode();
  for (const segment of content.segments) {
    if (segment.kind === "file") {
      paragraph.append($createFileReference(segment.path));
      continue;
    }
    segment.text.split("\n").forEach((line, index) => {
      if (index > 0) paragraph.append($createLineBreakNode());
      if (line) paragraph.append($createTextNode(line));
    });
  }
  const root = $getRoot();
  root.clear();
  root.append(paragraph);
  root.selectEnd();
}

export function readContent(state: EditorState): DraftContent {
  return state.read(() => {
    const segments: DraftSegment[] = [];
    const visit = (node: LexicalNode) => {
      if (node instanceof FileReferenceNode) {
        segments.push({ kind: "file", path: node.__filePath });
      } else if ($isLineBreakNode(node)) {
        segments.push({ kind: "text", text: "\n" });
      } else if ($isTextNode(node)) {
        segments.push({ kind: "text", text: node.getTextContent() });
      } else if ($isElementNode(node)) {
        node.getChildren().forEach(visit);
      }
    };
    $getRoot()
      .getChildren()
      .forEach((paragraph, index) => {
        if (index > 0) segments.push({ kind: "text", text: "\n" });
        visit(paragraph);
      });
    return DraftContent.of(segments);
  });
}

/** Gives a mounted editor another draft. Its focus stays where it is. */
export function restoreEditor(
  editor: LexicalEditor,
  draft: ComposerDraft,
  newHistory = false,
): void {
  const state = editor.getEditorState();
  const replaceText = !readContent(state).equals(draft.content);
  const replaceBlocks =
    newHistory || draft.withContent(draft.content, readTextBlocks(state)) !== draft;
  if (!replaceText && !replaceBlocks) return;
  const root = editor.getRootElement();
  // Updating a retained DOM selection can move focus back into the editor in WebKit.
  const focused = root?.contains(root.ownerDocument.activeElement);
  editor.update(
    () => {
      // Delivery owns the detached input until the receipt arrives. Undoing
      // the handoff would restore it twice if the request is refused.
      if (newHistory) editor.dispatchCommand(CLEAR_HISTORY_COMMAND, undefined);
      if (replaceText) $restoreContent(draft.content);
      if (replaceBlocks) $setTextBlocks(draft.textBlocks);
    },
    {
      discrete: true,
      tag: focused ? HISTORY_PUSH_TAG : [HISTORY_PUSH_TAG, SKIP_DOM_SELECTION_TAG],
    },
  );
}
