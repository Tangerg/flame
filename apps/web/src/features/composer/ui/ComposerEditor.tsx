import * as stylex from "@stylexjs/stylex";
import { use, useEffect, type Ref, type RefObject } from "react";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import {
  $getRoot,
  $isElementNode,
  BLUR_COMMAND,
  COMMAND_PRIORITY_LOW,
  HISTORY_PUSH_TAG,
  type RangeSelection,
} from "lexical";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import type { WordsUse } from "@/features/agent/public/hitl";
import { useTurnTakesSupplements } from "@/features/agent/public/run";
import {
  $restoreRange,
  readRange,
  restoreEditor,
  restoreEditorFocus,
} from "@/features/composer/adapters/composerDocument";
import { useComposer } from "@/features/composer/public/composer";
import { draftRoom } from "@/features/composer/public/draftRoom.stylex";
import {
  COMPOSER_KEY_BINDING,
  useSlashCommandSuggestions,
} from "@/features/composer/public/extensionPoints";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { DraftEditor, type DraftEditorHandle } from "@/features/composer/ui/DraftEditor";
import { useSubmitComposer } from "@/features/composer/ui/useSubmitComposer";
import { workspaceViewOwnsInitialFocus } from "@/features/workspace/public/viewReloadFocus";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  text: { minHeight: draftRoom.text, maxHeight: "8lh" },
});

const ANSWERING = {
  answer: "question.freetext.placeholder",
  changes: "plan.review.changes",
} as const satisfies Record<WordsUse, string>;

function $insertFileReferenceTrigger(selection: RangeSelection): void {
  const start = selection.isBackward() ? selection.focus : selection.anchor;
  const node = start.getNode();
  let before: string | undefined;
  if (start.type === "text" && start.offset > 0) {
    before = node.getTextContent()[start.offset - 1];
  } else {
    const previous = $isElementNode(node)
      ? node.getChildAtIndex(start.offset - 1)
      : node.getPreviousSibling();
    before = previous?.getTextContent().at(-1);
  }
  selection.insertText(before && /\S/.test(before) ? " @" : "@");
}

/** Hands the mounted editor to the composer. A new revision retires the ranges of the last one. */
function ComposerBinding({ draftKey }: { draftKey: string }) {
  const [editor] = useLexicalComposerContext();
  const access = useComposer();
  useEffect(() => {
    let release = () => {};
    const stop = editor.registerRootListener((root) => {
      release();
      if (!root) return;
      let revision = 0;
      let blurredSelection: RangeSelection | null = null;
      // An attachment-only change leaves the editor's ranges intact.
      const releaseText = editor.registerTextContentListener(() => {
        revision += 1;
        blurredSelection = null;
      });
      const releaseBlur = editor.registerCommand(
        BLUR_COMMAND,
        (event) => {
          if (event.target !== root) return false;
          blurredSelection = editor.isComposing() ? null : readRange(editor);
          return false;
        },
        COMMAND_PRIORITY_LOW,
      );
      const releaseEditor = access.registerEditor({
        draftKey,
        element: root,
        restore: (draft, newHistory) => restoreEditor(editor, draft, newHistory),
        focus: () => editor.focus(),
        restoreFocusWithSelection: () => restoreEditorFocus(editor, blurredSelection),
        captureFileReferenceInsertion: () => {
          const capturedRevision = revision;
          const range =
            root === root.ownerDocument.activeElement
              ? readRange(editor)
              : (blurredSelection ?? readRange(editor));
          return () => {
            if (!editor.isEditable() || editor.isComposing() || capturedRevision !== revision) {
              return false;
            }
            root.focus({ preventScroll: true });
            if (root.ownerDocument.activeElement !== root) return false;
            editor.update(
              () => $insertFileReferenceTrigger($restoreRange(range) ?? $getRoot().selectEnd()),
              { discrete: true, tag: HISTORY_PUSH_TAG },
            );
            return true;
          };
        },
      });
      const releaseFocus = access.registerFocusTarget(root);
      release = () => {
        releaseFocus();
        releaseEditor();
        releaseBlur();
        releaseText();
      };
    });
    return () => {
      stop();
      release();
    };
  }, [editor, access, draftKey]);
  return null;
}

export function ComposerEditor({
  draftKey,
  ...input
}: {
  draftKey: string;
  ref: Ref<DraftEditorHandle>;
  inputRef: RefObject<HTMLDivElement | null>;
  onAddImages(files: File[]): void;
  acceptsImages: boolean;
}) {
  const t = useT();
  const access = useComposer();
  const submit = useSubmitComposer();
  const supplements = useTurnTakesSupplements();
  const commands = useSlashCommandSuggestions();
  const { warningId, waiting, wordsUse } = use(ComposerCapabilities);
  const onKey = (key: string, event: KeyboardEvent) => {
    const handler = lookupExtensionByKey(COMPOSER_KEY_BINDING, key)?.handler;
    if (!handler) return false;
    const once = key === "Enter" || key === "Escape";
    return Boolean((once && event.repeat) || handler({ submit, event }));
  };
  return (
    <DraftEditor
      {...input}
      currentDraft={access.currentDraft}
      startsSelected={() => !workspaceViewOwnsInitialFocus()}
      label={t("composer.input.label")}
      placeholder={t(
        wordsUse
          ? ANSWERING[wordsUse]
          : waiting
            ? "composer.placeholder.waiting"
            : supplements
              ? "composer.placeholder.steer"
              : "composer.placeholder",
      )}
      describedBy={warningId}
      commands={wordsUse ? undefined : commands}
      onChange={access.checkpoint}
      onKey={onKey}
      className={stylex.props(styles.text).className}
    >
      <ComposerBinding draftKey={draftKey} />
    </DraftEditor>
  );
}
