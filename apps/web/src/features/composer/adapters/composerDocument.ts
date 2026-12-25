import * as stylex from "@stylexjs/stylex";
import { color } from "@flame/ui/tokens.stylex";
import {
  $applyNodeReplacement,
  $createLineBreakNode,
  $createParagraphNode,
  $createTextNode,
  $getRoot,
  $isElementNode,
  $isLineBreakNode,
  $isTextNode,
  DecoratorNode,
  SKIP_DOM_SELECTION_TAG,
  type DOMExportOutput,
  type EditorState,
  type LexicalEditor,
  type LexicalNode,
  type NodeKey,
  type SerializedLexicalNode,
} from "lexical";
import { DraftContent, type DraftSegment } from "@/features/composer/domain/draft";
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
    if (typeof value.filePath !== "string" || !value.filePath)
      throw new Error("invalid serialized file reference");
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
      if (node instanceof FileReferenceNode) segments.push({ kind: "file", path: node.__filePath });
      else if ($isLineBreakNode(node)) segments.push({ kind: "text", text: "\n" });
      else if ($isTextNode(node)) segments.push({ kind: "text", text: node.getTextContent() });
      else if ($isElementNode(node)) node.getChildren().forEach(visit);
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

/** Gives a mounted editor another text. Its focus stays where it is. */
export function restoreEditor(editor: LexicalEditor, content: DraftContent): void {
  if (readContent(editor.getEditorState()).equals(content)) return;
  const root = editor.getRootElement();
  // Updating a retained DOM selection can move focus back into the editor in WebKit.
  const focused = root?.contains(root.ownerDocument.activeElement);
  editor.update(() => $restoreContent(content), {
    discrete: true,
    tag: focused ? undefined : SKIP_DOM_SELECTION_TAG,
  });
}
