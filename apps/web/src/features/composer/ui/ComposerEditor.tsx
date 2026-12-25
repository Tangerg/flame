import { use, useCallback, useEffect, useRef, type RefObject } from "react";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import {
  $getNodeByKey,
  $getPreviousSelection,
  $getRoot,
  $getSelection,
  $isElementNode,
  $isRangeSelection,
  $isTextNode,
  $setSelection,
  BLUR_COMMAND,
  COMMAND_PRIORITY_LOW,
  HISTORY_PUSH_TAG,
  SKIP_SCROLL_INTO_VIEW_TAG,
  type PointType,
  type RangeSelection,
} from "lexical";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { useTurnTakesSupplements } from "@/features/agent/public/run";
import { restoreEditor } from "@/features/composer/adapters/composerDocument";
import { type DraftContent } from "@/features/composer/domain/draft";
import { useComposer } from "@/features/composer/public/composer";
import {
  COMPOSER_KEY_BINDING,
  useSlashCommandSuggestions,
} from "@/features/composer/public/extensionPoints";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import { DraftEditor } from "@/features/composer/ui/DraftEditor";
import { useSubmitComposer } from "@/features/composer/ui/useSubmitComposer";
import { workspaceViewOwnsInitialFocus } from "@/features/workspace/public/viewReloadFocus";
import { useT } from "@/lib/i18n/index";

function $pointStillExists(point: PointType): boolean {
  const node = $getNodeByKey(point.key);
  if (!node?.isAttached()) return false;
  return point.type === "text"
    ? $isTextNode(node) && point.offset <= node.getTextContentSize()
    : $isElementNode(node) && point.offset <= node.getChildrenSize();
}

function $restoreRange(range: RangeSelection | null): RangeSelection | null {
  if (!range || !$pointStillExists(range.anchor) || !$pointStillExists(range.focus)) return null;
  const selection = range.clone();
  $setSelection(selection);
  return selection;
}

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
function ComposerBinding({
  draftKey,
  revision,
}: {
  draftKey: string;
  revision: RefObject<object>;
}) {
  const [editor] = useLexicalComposerContext();
  const access = useComposer();
  useEffect(() => {
    let release = () => {};
    const stop = editor.registerRootListener((root) => {
      release();
      if (!root) return;
      let blurredSelection: { range: RangeSelection; revision: object } | null = null;
      const releaseBlur = editor.registerCommand(
        BLUR_COMMAND,
        (event) => {
          if (event.target !== root) return false;
          const selection = $getSelection() ?? $getPreviousSelection();
          blurredSelection =
            $isRangeSelection(selection) && !editor.isComposing()
              ? { range: selection.clone(), revision: revision.current }
              : null;
          return false;
        },
        COMMAND_PRIORITY_LOW,
      );
      const releaseEditor = access.registerEditor({
        draftKey,
        element: root,
        restore: (content) => restoreEditor(editor, content),
        focus: () => editor.focus(),
        restoreFocusWithSelection: () => {
          root.focus({ preventScroll: true });
          if (root.ownerDocument.activeElement !== root) return false;
          if (!editor.isEditable() || editor.isComposing()) return true;
          const snapshot = blurredSelection;
          let restored = false;
          if (snapshot) {
            editor.update(
              () => {
                if (snapshot.revision === revision.current)
                  restored = $restoreRange(snapshot.range) !== null;
              },
              { discrete: true, tag: SKIP_SCROLL_INTO_VIEW_TAG },
            );
          }
          if (!restored) editor.focus();
          return true;
        },
        captureFileReferenceInsertion: () => {
          const capturedRevision = revision.current;
          const range =
            blurredSelection?.revision === capturedRevision
              ? blurredSelection.range
              : editor.getEditorState().read(() => {
                  const selection = $getSelection();
                  return $isRangeSelection(selection) ? selection.clone() : null;
                });
          return () => {
            if (
              !editor.isEditable() ||
              editor.isComposing() ||
              capturedRevision !== revision.current
            )
              return false;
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
      };
    });
    return () => {
      stop();
      release();
    };
  }, [editor, access, draftKey, revision]);
  return null;
}

export function ComposerEditor({
  draftKey,
  ...input
}: {
  draftKey: string;
  inputRef: RefObject<HTMLDivElement | null>;
  onAddImages(files: File[]): void;
  onAddPaste(text: string): void;
  acceptsImages: boolean;
}) {
  const t = useT();
  const access = useComposer();
  const submit = useSubmitComposer();
  const supplements = useTurnTakesSupplements();
  const commands = useSlashCommandSuggestions();
  const { warningId, waiting } = use(ComposerCapabilities);
  const revision = useRef<object>({});
  const onChange = useCallback(
    (content: DraftContent) => {
      revision.current = {};
      access.checkpoint(content);
    },
    [access],
  );
  const onKey = useCallback(
    (key: string, event: KeyboardEvent) => {
      const handler = lookupExtensionByKey(COMPOSER_KEY_BINDING, key)?.handler;
      if (!handler) return false;
      const once = key === "Enter" || key === "Escape";
      return Boolean((once && event.repeat) || handler({ submit, event }));
    },
    [submit],
  );
  return (
    <DraftEditor
      {...input}
      initialContent={access.initialContent}
      startsSelected={() => !workspaceViewOwnsInitialFocus()}
      label={t("composer.input.label")}
      placeholder={t(
        waiting
          ? "composer.placeholder.waiting"
          : supplements
            ? "composer.placeholder.steer"
            : "composer.placeholder",
      )}
      describedBy={warningId}
      commands={commands}
      onChange={onChange}
      onKey={onKey}
    >
      <ComposerBinding draftKey={draftKey} revision={revision} />
    </DraftEditor>
  );
}
