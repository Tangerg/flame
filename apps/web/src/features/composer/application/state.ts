import type { SessionModel } from "@flame/runtime-client/wire";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import type {
  ComposerAttachment,
  ComposerDraft,
  DraftTextBlocks,
} from "@/features/composer/domain/composerDraft";
import type {
  DraftContent,
  ComposerDraftReference,
  ComposerReference,
  LeadingSlashCommandEdit,
} from "@/features/composer/domain/draft";

/** A send keeps its original draft and model when the scratch page becomes a Session. */
export interface ComposerSubmission {
  readonly sessionId: string;
  readonly draft: ComposerDraft;
  readonly model?: SessionModel;
  /** Moves the original submission and subsequent edits together into the new Session. */
  openIn(sessionId: string): boolean;
  /** Detaches the captured draft, keeping it recoverable until its receipt arrives. */
  beginDelivery(): boolean;
  settle(action: "consume" | "restore"): void;
  /** Keeps a send that came too early. An edit or another page takes it back. */
  hold(): void;
  consume(): boolean;
}

export type ComposerDraftRecovery = (
  input: DraftPart[],
  draftId?: string,
  acknowledge?: () => void,
) => boolean;
export type ComposerFocusPresentation = (focus: () => void, source?: "reference") => void;

export type ComposerPersistenceState =
  | { status: "saved" }
  | { status: "loading" }
  | { status: "pending"; retrying?: boolean }
  | { status: "failed"; operation: "save"; cause: unknown }
  | { status: "failed"; operation: "read"; cause: unknown }
  | { status: "recovery-required"; cause: unknown };

export interface ComposerImageIntake {
  current(): boolean;
  addFiles(files: File[]): void;
}

/** References their author keeps current. Each waits in a draft until it is sent or taken out. */
export interface HeldReferences {
  /** Adds to the draft that was current when captured. False once another draft has replaced it. */
  put(reference: ComposerDraftReference): boolean;
  remove(id: string): void;
  has(id: string): boolean;
  subscribe(listener: () => void): () => void;
}

/** A sent message someone is changing. */
export interface MessageDraft {
  readonly draft: ComposerDraft;
  /** Whether the files go back with the conversation once it is sent. */
  readonly restoresFiles: boolean;
}

/** Each is kept until it is sent or given up. */
export interface MessageDrafts {
  useDraft(messageId: string): MessageDraft | null;
  useEditedMessages(sessionId: string): readonly string[];
  begin(sessionId: string, messageId: string, input: DraftPart[]): void;
  /** Returns what the draft is now. */
  change(
    messageId: string,
    change: (draft: ComposerDraft) => ComposerDraft,
  ): ComposerDraft | undefined;
  setRestoresFiles(messageId: string, restoresFiles: boolean): void;
  addImageFiles(messageId: string, files: File[]): void;
  /** Returns what it was. */
  discard(messageId: string): ComposerDraft | undefined;
}

/** The mounted editor owns the live document; the store keeps its checkpoint. */
export interface ComposerEditor {
  readonly draftKey: string;
  readonly element: HTMLElement;
  restore(draft: ComposerDraft, newHistory: boolean): void;
  focus(): void;
  restoreFocusWithSelection(): boolean;
  captureFileReferenceInsertion(): () => boolean;
}

export interface ComposerStatePort {
  readonly messageDrafts: MessageDrafts;
  focus(): void;
  captureFocus(): () => void;
  /** Without an explicit target, capture only a selection still inside the editor. */
  captureEditorFocusReturn(target?: HTMLElement): (() => boolean) | null;
  registerFocusTarget(element: HTMLElement | null): () => void;
  registerFocusPresentation(present: ComposerFocusPresentation): () => void;
  useDraftKey(): string;
  currentDraft(): ComposerDraft;
  registerEditor(editor: ComposerEditor): () => void;
  checkpoint(content: DraftContent, blocks?: DraftTextBlocks): void;
  /** Whether anything is typed, apart from what is attached. */
  useHasWords(): boolean;
  /** The name of the command the draft runs when sent. */
  useSlashCommand(): string | undefined;
  /** What the draft says, unless it holds more than text. */
  usePlainText(): string | undefined;
  captureInsertion(
    insertion:
      | { kind: "file" }
      | { kind: "reference"; prefix: string }
      | { kind: "command"; command?: string },
  ): (() => boolean) | null;
  editLeadingSlashCommand(command: string, edit: LeadingSlashCommandEdit): boolean;
  useDraftLoading(): boolean;
  usePersistenceState(): ComposerPersistenceState;
  retryPersistence(): void;
  getRecoveryDrafts(): string;
  useInputDeliveryPending(): boolean;
  takeBackSend(): boolean;
  useSendHeld(): boolean;
  captureSubmission(sessionId?: string): ComposerSubmission;
  /** Hands over what was typed when the page turns from one conversation to another. */
  moveDraft(from: string, to: string): void;
  captureDraftRecovery(sessionId: string): ComposerDraftRecovery;
  /**
   * The returned function adds to the draft that was current when it was
   * captured and reports false once another draft has replaced it.
   */
  captureAddReference(): (reference: ComposerReference) => boolean;
  captureAddImage(): (file: File) => boolean;
  captureHeldReferences(): HeldReferences;
  useAttachments(side: "beforeEditor" | "afterEditor"): readonly ComposerAttachment[];
  hasInput(): boolean;
  useHasInput(): boolean;
  /** Sessions still holding something unsent. */
  useSessionsWithInput(): readonly string[];
  useHasImages(): boolean;
  useAttachmentsReady(): boolean;
  useReadingImages(): boolean;
  useAddImageFiles(): (files: File[]) => void;
  useImageIntake(): ComposerImageIntake;
  useRemoveAttachment(): (id: string) => void;
  recallPreviousHistory(): boolean;
  recallNextHistory(): boolean;
  useUnassignedModel(): SessionModel | undefined;
  useSetUnassignedModel(): (model: SessionModel | undefined) => void;
}
