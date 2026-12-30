import type { DraftFile, DraftPart } from "@/features/agent/public/contentBlock";
import {
  DraftContent,
  parseComposerSlashCommand,
  type ComposerDraftReference,
  type ComposerImageAttachment,
  type ImageReadResult,
} from "./draft";

type DraftImage = ComposerImageAttachment & { readonly kind: "image"; readonly revision?: string };
type FileAttachment = DraftFile & { readonly id: string; readonly revision?: string };
type DraftReference = ComposerDraftReference & { readonly kind: "reference" };
export interface DraftTextAttachment {
  readonly kind: "text";
  readonly id: string;
  readonly revision: string;
  readonly text: string;
}

export type DurableDraftAttachment =
  | DraftReference
  | DraftTextAttachment
  | ((Extract<DraftImage, { status: "ready" }> | FileAttachment) & {
      readonly revision: string;
      readonly data: string;
    });
export type ComposerAttachment = DraftReference | DraftTextAttachment | DraftImage | FileAttachment;

// A paste participates in the editor's undo history. Keep the other attachments'
// places, never their payloads or the state of a file read.
type TextOrder = readonly (DraftTextAttachment | string)[];
export interface DraftTextBlocks {
  readonly beforeEditor: TextOrder;
  readonly afterEditor: TextOrder;
}

function textOrder(parts: readonly ComposerAttachment[]): TextOrder {
  return parts.map((part) => (part.kind === "text" ? part : part.id));
}

function placeText(
  parts: readonly ComposerAttachment[],
  order: TextOrder,
): readonly ComposerAttachment[] {
  const others = new Map(
    parts.filter((part) => part.kind !== "text").map((part) => [part.id, part]),
  );
  const next: ComposerAttachment[] = [];
  for (const slot of order) {
    if (typeof slot !== "string") {
      next.push(slot);
    } else {
      const part = others.get(slot);
      if (part) next.push(part);
      others.delete(slot);
    }
  }
  // Images and references added since this edit still belong to the draft.
  next.push(...others.values());
  return next.length === parts.length && next.every((part, index) => part === parts[index])
    ? parts
    : next;
}

export interface DurableComposerDraft {
  readonly content: DraftContent;
  readonly beforeEditor: readonly DurableDraftAttachment[];
  readonly afterEditor: readonly DurableDraftAttachment[];
}

function textAttachment(text: string, revision: string, id = revision): DraftTextAttachment {
  return { kind: "text", id, revision, text };
}

const durable = (part: ComposerAttachment): part is DurableDraftAttachment =>
  part.kind === "text" ||
  part.kind === "reference" ||
  (part.revision !== undefined &&
    (part.kind === "attachment" ? part.data !== undefined : part.status === "ready"));
const isImage = (part: ComposerAttachment): part is DraftImage => part.kind === "image";

function sameDurableParts(
  left: readonly ComposerAttachment[],
  right: readonly ComposerAttachment[],
): boolean {
  if (left === right) return true;
  const saved = left.filter(durable);
  const next = right.filter(durable);
  return saved.length === next.length && saved.every((part, index) => part === next[index]);
}

function inputPart(attachment: ComposerAttachment): DraftPart {
  switch (attachment.kind) {
    case "image":
      if (attachment.status !== "ready") throw new Error("draft image is not ready to send");
      return {
        kind: "image",
        mime: attachment.mime,
        data: attachment.data,
        label: attachment.label,
      };
    case "attachment":
      return {
        kind: "attachment",
        content: attachment.content,
        label: attachment.label,
        data: attachment.data,
      };
    case "reference":
      return { kind: "reference", label: attachment.label, text: attachment.text };
    case "text":
      return { kind: "text", text: attachment.text };
  }
}

/**
 * The editor occupies one position in the original input. Later text blocks
 * remain editable attachments so references and images keep their meaning.
 */
export class ComposerDraft {
  private static readonly EMPTY = new ComposerDraft(DraftContent.empty(), [], []);

  private constructor(
    readonly content: DraftContent,
    readonly beforeEditor: readonly ComposerAttachment[],
    readonly afterEditor: readonly ComposerAttachment[],
  ) {}

  static empty(): ComposerDraft {
    return ComposerDraft.EMPTY;
  }

  static fromInput(
    input: DraftPart[],
    newId: () => string,
    checkpointMedia = false,
  ): ComposerDraft {
    let editor: DraftContent | undefined;
    const before: ComposerAttachment[] = [];
    const after: ComposerAttachment[] = [];
    for (const part of input) {
      const side = editor ? after : before;
      switch (part.kind) {
        case "text":
          if (editor) {
            after.push(textAttachment(part.text, newId()));
          } else {
            editor = DraftContent.fromText(part.text);
          }
          break;
        case "reference":
          side.push({ kind: "reference", label: part.label, text: part.text, id: newId() });
          break;
        case "attachment":
          if (checkpointMedia && part.data === undefined) {
            throw new Error("recovered attachment data is missing");
          }
          side.push({ ...part, id: newId(), revision: checkpointMedia ? newId() : undefined });
          break;
        case "image":
          side.push({
            label: part.label,
            name: part.label,
            kind: "image",
            mime: part.mime,
            data: part.data,
            revision: checkpointMedia ? newId() : undefined,
            id: newId(),
            status: "ready",
          });
          break;
      }
    }
    return new ComposerDraft(editor ?? DraftContent.empty(), before, after);
  }

  static restore({ content, beforeEditor, afterEditor }: DurableComposerDraft): ComposerDraft {
    return new ComposerDraft(content, beforeEditor, afterEditor);
  }

  durableContent(): DurableComposerDraft {
    return {
      content: this.content,
      beforeEditor: this.beforeEditor.filter(durable),
      afterEditor: this.afterEditor.filter(durable),
    };
  }

  get value(): string {
    return this.content.text;
  }
  get hasAttachments(): boolean {
    return this.beforeEditor.length > 0 || this.afterEditor.length > 0;
  }
  get hasImages(): boolean {
    return this.beforeEditor.some(isImage) || this.afterEditor.some(isImage);
  }
  get isEmpty(): boolean {
    return this.content.isEmpty && !this.hasAttachments;
  }
  get hasInput(): boolean {
    return Boolean(this.value.trim()) || this.hasAttachments;
  }
  get slashCommand() {
    return this.beforeEditor.length ? null : parseComposerSlashCommand(this.value);
  }
  /** What it says, unless it holds more than text. */
  get plainText(): string | undefined {
    const texts: string[] = [];
    for (const part of [...this.beforeEditor, this.value, ...this.afterEditor]) {
      if (typeof part === "string") {
        if (part) texts.push(part);
      } else if (part.kind === "text") {
        texts.push(part.text);
      } else {
        return undefined;
      }
    }
    return texts.join("\n");
  }

  private get attachments(): readonly ComposerAttachment[] {
    return [...this.beforeEditor, ...this.afterEditor];
  }
  get attachmentsReady(): boolean {
    return this.attachments.every((part) => part.kind !== "image" || part.status === "ready");
  }
  get readingImages(): boolean {
    return this.attachments.some((part) => part.kind === "image" && part.status === "pending");
  }

  toInput(): DraftPart[] {
    const parts = this.beforeEditor.map(inputPart);
    if (this.value) parts.push({ kind: "text", text: this.value });
    return parts.concat(this.afterEditor.map(inputPart));
  }

  hasSameDurableContent(other: ComposerDraft): boolean {
    return (
      this === other ||
      (this.content.equals(other.content) &&
        sameDurableParts(this.beforeEditor, other.beforeEditor) &&
        sameDurableParts(this.afterEditor, other.afterEditor))
    );
  }

  get textBlocks(): DraftTextBlocks {
    return { beforeEditor: textOrder(this.beforeEditor), afterEditor: textOrder(this.afterEditor) };
  }

  withContent(content: DraftContent, blocks?: DraftTextBlocks): ComposerDraft {
    const before = blocks ? placeText(this.beforeEditor, blocks.beforeEditor) : this.beforeEditor;
    const after = blocks ? placeText(this.afterEditor, blocks.afterEditor) : this.afterEditor;
    return before === this.beforeEditor &&
      after === this.afterEditor &&
      this.content.equals(content)
      ? this
      : new ComposerDraft(content, before, after);
  }

  startFileReference(prefix: string): ComposerDraft {
    if (this.hasInput) return this;
    return this.withContent(DraftContent.fromText(`${prefix} @`));
  }

  prependRecoveredInput(original: ComposerDraft, newId: () => string): ComposerDraft {
    if (this.isEmpty) return original;
    if (original.isEmpty) return this;
    if (original.content.isEmpty) {
      return new ComposerDraft(
        this.content,
        [...original.attachments, ...this.beforeEditor],
        this.afterEditor,
      );
    }
    if (this.content.isEmpty) {
      return new ComposerDraft(original.content, original.beforeEditor, [
        ...original.afterEditor,
        ...this.attachments,
      ]);
    }
    if (!original.afterEditor.length && !this.beforeEditor.length) {
      return new ComposerDraft(
        this.content.prepend(original.content),
        original.beforeEditor,
        this.afterEditor,
      );
    }
    const before = [
      ...original.beforeEditor,
      textAttachment(original.value, newId()),
      ...original.afterEditor,
      ...this.beforeEditor,
    ];
    return new ComposerDraft(this.content, before, this.afterEditor);
  }

  hydrate(draft: ComposerDraft): ComposerDraft {
    return new ComposerDraft(
      draft.content,
      [...draft.beforeEditor, ...this.beforeEditor.filter(isImage)],
      [...draft.afterEditor, ...this.afterEditor.filter(isImage)],
    );
  }

  private append(parts: readonly ComposerAttachment[]): ComposerDraft {
    return parts.length
      ? new ComposerDraft(this.content, this.beforeEditor, [...this.afterEditor, ...parts])
      : this;
  }

  beginImageRead(images: readonly { id: string; name: string }[]): ComposerDraft {
    return this.append(images.map((image) => ({ ...image, kind: "image", status: "pending" })));
  }

  settleImageRead(id: string, result: ImageReadResult): ComposerDraft {
    const pending = this.attachment(id);
    if (pending?.kind !== "image" || pending.status !== "pending") return this;
    const settled: DraftImage =
      result.status === "ready"
        ? { kind: "image", ...result.image, id, name: pending.name, status: "ready" }
        : { kind: "image", id, name: pending.name, status: "failed" };
    return this.replaceAttachment(pending, settled);
  }

  private replaceAttachment(
    current: ComposerAttachment,
    replacement?: ComposerAttachment,
  ): ComposerDraft {
    const change = (side: readonly ComposerAttachment[]) => {
      if (!side.includes(current)) return side;
      return replacement
        ? side.map((part) => (part === current ? replacement : part))
        : side.filter((part) => part !== current);
    };
    return new ComposerDraft(this.content, change(this.beforeEditor), change(this.afterEditor));
  }

  removeAttachment(id: string): ComposerDraft {
    const current = this.attachment(id);
    return current ? this.replaceAttachment(current) : this;
  }

  appendText(text: string, id: string): ComposerDraft {
    return this.append([textAttachment(text, id)]);
  }

  attachment(id: string): ComposerAttachment | undefined {
    return (
      this.beforeEditor.find((part) => part.id === id) ??
      this.afterEditor.find((part) => part.id === id)
    );
  }

  editText(id: string, text: string, newId: () => string): ComposerDraft {
    const current = this.attachment(id);
    if (current?.kind !== "text" || current.text === text || !text.trim()) return this;
    return this.replaceAttachment(current, textAttachment(text, newId(), id));
  }

  addReference(reference: ComposerDraftReference): ComposerDraft {
    if (
      this.attachments.some(
        (part) =>
          part.kind === "reference" &&
          part.label === reference.label &&
          part.text === reference.text,
      )
    ) {
      return this;
    }
    return this.append([{ ...reference, kind: "reference" }]);
  }

  /** Adds a reference, or brings the one here with the same id up to date. */
  putReference(reference: ComposerDraftReference): ComposerDraft {
    const current = this.attachment(reference.id);
    if (!current) return this.append([{ ...reference, kind: "reference" }]);
    if (
      current.kind !== "reference" ||
      (current.label === reference.label && current.text === reference.text)
    ) {
      return this;
    }
    return this.replaceAttachment(current, { ...reference, kind: "reference" });
  }

  moveTextToEditor(id: string, text: string): ComposerDraft {
    const current = this.attachment(id);
    if (current?.kind !== "text" || !text.trim()) return this;
    const remaining = this.replaceAttachment(current);
    return remaining.withContent(this.content.append(text));
  }
}
