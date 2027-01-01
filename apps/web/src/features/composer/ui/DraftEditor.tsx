import {
  useEffect,
  useEffectEvent,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { LexicalComposer } from "@lexical/react/LexicalComposer";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import { ContentEditable } from "@lexical/react/LexicalContentEditable";
import { PlainTextPlugin } from "@lexical/react/LexicalPlainTextPlugin";
import {
  createEmptyHistoryState,
  HistoryPlugin,
  type HistoryState,
} from "@lexical/react/LexicalHistoryPlugin";
import { OnChangePlugin } from "@lexical/react/LexicalOnChangePlugin";
import { LexicalErrorBoundary } from "@lexical/react/LexicalErrorBoundary";
import {
  $addUpdateTag,
  $setSelection,
  BEFORE_INPUT_COMMAND,
  COMMAND_PRIORITY_BEFORE_EDITOR,
  COMMAND_PRIORITY_LOW,
  CONTROL_OR_META,
  HISTORY_PUSH_TAG,
  KEY_DOWN_COMMAND,
  KEY_ENTER_COMMAND,
  KEY_ESCAPE_COMMAND,
  PASTE_COMMAND,
  isExactShortcutMatch,
  mergeRegister,
  type LexicalEditor,
  type PasteCommandType,
} from "lexical";
import * as stylex from "@stylexjs/stylex";
import { DraftFrame, draftText, isImeKey, useContentVisible } from "@flame/ui";
import { type as typeStep } from "@flame/ui/tokens.stylex";
import {
  $restoreContent,
  $setTextBlocks,
  COMPOSER_NODES,
  readContent,
  readRange,
  readTextBlocks,
  restoreEditor,
  restoreEditorFocus,
} from "@/features/composer/adapters/composerDocument";
import { imageFiles } from "@/features/composer/adapters/imageFiles";
import {
  composerKeyBindingKey,
  composerPasteIntent,
} from "@/features/composer/application/composerInputEvents";
import type { DraftContent } from "@/features/composer/domain/draft";
import type { ComposerDraft, DraftTextBlocks } from "@/features/composer/domain/composerDraft";
import type { SlashCommandSuggestion } from "@/features/composer/public/extensionPoints";
import { DraftSuggestions } from "@/features/composer/ui/DraftSuggestions";
import { useNotifications } from "@/features/notifications/public/notifier";
import { useT } from "@/lib/i18n/index";
import { draftTextMark } from "@/ui/agent/index";
import { clsx } from "clsx";

const TEXT_FORMAT_KEYS = ["b", "i", "u"];

const styles = stylex.create({
  // A finished line keeps its break while the next one is typed.
  paragraph: { textWrap: "stable" },
});

const theme = { paragraph: stylex.props(styles.paragraph).className };

export interface DraftEditorHandle {
  editText(id: string, text: string): void;
  /** Puts the caret after the text. */
  moveTextToEditor(id: string, text: string): void;
  removeText(id: string): void;
  captureFocusReturn(): (() => void) | null;
}

interface DraftInput {
  ref?: Ref<DraftEditorHandle>;
  currentDraft(): ComposerDraft;
  onChange(content: DraftContent, blocks?: DraftTextBlocks): void;
  /** Takes a key before the editor does. False leaves it there. */
  onKey(key: string, event: KeyboardEvent): boolean;
  onAddImages(files: File[]): void;
  acceptsImages: boolean;
}

export interface DraftEditorProps extends DraftInput {
  /** Whether a new editor starts with the caret, and so with the focus. Read once. */
  startsSelected: () => boolean;
  inputRef: RefObject<HTMLDivElement | null>;
  label: string;
  placeholder: string;
  describedBy?: string;
  commands?: readonly SlashCommandSuggestion[];
  /** Says how far the text grows before it scrolls. */
  className?: string;
  children?: ReactNode;
}

const NO_COMMANDS: readonly SlashCommandSuggestion[] = [];

/** The text of a draft: files it mentions, undo, and the pasted things that become attachments. */
export function DraftEditor({
  startsSelected,
  inputRef,
  label,
  placeholder,
  describedBy,
  commands = NO_COMMANDS,
  className,
  children,
  ...input
}: DraftEditorProps) {
  const visible = useContentVisible();
  return (
    <LexicalComposer
      initialConfig={{
        namespace: "FlameComposer",
        nodes: COMPOSER_NODES,
        theme,
        onError: (error) => {
          throw error;
        },
        editorState: () => {
          const draft = input.currentDraft();
          $restoreContent(draft.content);
          $setTextBlocks(draft.textBlocks);
          if (!startsSelected()) $setSelection(null);
        },
      }}
    >
      <DraftFrame editor={inputRef}>
        <PlainTextPlugin
          // WebKit needs an editable DOM target when the workspace restores focus.
          // Lexical's editable listener updates its rendered prop one commit later.
          contentEditable={
            <ContentEditable
              ref={inputRef}
              contentEditable={visible}
              ariaAutoComplete="list"
              aria-label={label}
              aria-describedby={describedBy}
              aria-placeholder={placeholder}
              placeholder={() => (
                <span aria-hidden="true" {...stylex.props(draftText.placeholder, typeStep.prose)}>
                  {placeholder}
                </span>
              )}
              {...draftTextMark}
              className={clsx(stylex.props(draftText.text, typeStep.prose).className, className)}
            />
          }
          ErrorBoundary={LexicalErrorBoundary}
        />
      </DraftFrame>
      {children}
      <Input {...input} />
      <DraftSuggestions commands={commands} />
    </LexicalComposer>
  );
}

/** Lexical's first update needs an existing entry to make it undoable. */
function recordStart(history: HistoryState, editor: LexicalEditor) {
  const editorState = editor.getEditorState();
  if (history.current === null && !editorState.isEmpty()) {
    history.current = { editor, editorState };
  }
}

function Input({ ref, currentDraft, onChange, onKey, onAddImages, acceptsImages }: DraftInput) {
  const [editor] = useLexicalComposerContext();
  useImperativeHandle(
    ref,
    () => ({
      editText: (id, text) =>
        restoreEditor(
          editor,
          currentDraft().editText(id, text, () => crypto.randomUUID()),
        ),
      moveTextToEditor: (id, text) => {
        restoreEditor(editor, currentDraft().moveTextToEditor(id, text));
        restoreEditorFocus(editor, "end");
      },
      removeText: (id) => restoreEditor(editor, currentDraft().removeAttachment(id)),
      captureFocusReturn: () => {
        const root = editor.getRootElement();
        if (!root || root.ownerDocument.activeElement !== root || editor.isComposing()) return null;
        const range = readRange(editor);
        return () => {
          if (editor.getRootElement() === root) restoreEditorFocus(editor, range);
        };
      },
    }),
    [editor, currentDraft],
  );
  const visible = useContentVisible();
  const { messages } = useNotifications();
  const t = useT();
  const lastContent = useRef<DraftContent | null>(null);
  const lastBlocks = useRef(readTextBlocks(editor.getEditorState()));
  const [history] = useState(createEmptyHistoryState);
  useEffect(() => recordStart(history, editor), [editor, history]);
  // Return focus in the reveal commit. On hide Lexical still needs to observe
  // blur from the workspace's focus handoff before it stops listening.
  useLayoutEffect(() => {
    if (visible) editor.setEditable(true);
  }, [editor, visible]);
  useEffect(() => {
    if (!visible) editor.setEditable(false);
  }, [editor, visible]);
  useEffect(
    () =>
      editor.registerCommand(
        BEFORE_INPUT_COMMAND,
        (event) => {
          const root = editor.getRootElement();
          // WebKit can send a line break to the retained editor selection after focus leaves.
          if (
            !root ||
            (event.inputType !== "insertParagraph" && event.inputType !== "insertLineBreak") ||
            root.contains(root.ownerDocument.activeElement) ||
            event.isComposing ||
            editor.isComposing()
          ) {
            return false;
          }
          event.preventDefault();
          return true;
        },
        COMMAND_PRIORITY_LOW,
      ),
    [editor],
  );
  const takeKey = useEffectEvent(
    (event: KeyboardEvent | null, commandKey: "Enter" | "Escape" | null) => {
      if (!event || !visible || event.defaultPrevented || editor.isComposing() || isImeKey(event)) {
        return false;
      }

      const key = composerKeyBindingKey(event);
      if ((key === "Enter" || key === "Escape" ? key : null) !== commandKey) return false;
      if (onKey(key, event)) {
        event.preventDefault();
        return true;
      }

      // Lexical reserves these formatting keys even in PlainTextPlugin.
      // Leave the DOM event uncancelled for the app keymap.
      return (
        commandKey === null &&
        TEXT_FORMAT_KEYS.some((format) => isExactShortcutMatch(event, format, CONTROL_OR_META))
      );
    },
  );
  const takePaste = useEffectEvent((event: PasteCommandType) => {
    if (!(event instanceof ClipboardEvent)) return false;
    const files = imageFiles(event.clipboardData?.files);
    const intent = composerPasteIntent(
      files,
      event.clipboardData?.getData("text/plain") ?? "",
      acceptsImages,
    );
    if (files.length && !acceptsImages) {
      messages.notify("error", t("composer.attachImage.unsupported"));
    }
    if (intent.kind === "native") return false;
    event.preventDefault();
    if (intent.kind === "images") onAddImages(intent.files);
    if (intent.kind === "large-text") {
      $addUpdateTag(HISTORY_PUSH_TAG);
      $setTextBlocks(currentDraft().appendText(intent.text, crypto.randomUUID()).textBlocks);
    }
    return true;
  });
  useEffect(
    () =>
      mergeRegister(
        editor.registerCommand(
          KEY_DOWN_COMMAND,
          (event) => takeKey(event, null),
          COMMAND_PRIORITY_LOW,
        ),
        // Typeahead accepts or dismisses its menu before these reach the draft.
        editor.registerCommand(
          KEY_ENTER_COMMAND,
          (event) => takeKey(event, "Enter"),
          COMMAND_PRIORITY_BEFORE_EDITOR,
        ),
        editor.registerCommand(
          KEY_ESCAPE_COMMAND,
          (event) => takeKey(event, "Escape"),
          COMMAND_PRIORITY_BEFORE_EDITOR,
        ),
        editor.registerCommand(PASTE_COMMAND, (event) => takePaste(event), COMMAND_PRIORITY_LOW),
      ),
    [editor],
  );
  return (
    <>
      <HistoryPlugin externalHistoryState={history} />
      <OnChangePlugin
        ignoreSelectionChange
        ignoreHistoryMergeTagChange={false}
        onChange={(state) => {
          const content = readContent(state);
          const blocks = readTextBlocks(state);
          const changedBlocks = lastBlocks.current !== blocks;
          if (!changedBlocks && lastContent.current?.equals(content)) return;
          lastBlocks.current = blocks;
          lastContent.current = content;
          onChange(content, changedBlocks ? blocks : undefined);
        }}
      />
    </>
  );
}
