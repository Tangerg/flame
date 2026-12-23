import {
  use,
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { createPortal } from "react-dom";
import { useIsCurrentRootRunning } from "@/features/agent/public/run";
import { autoUpdate, flip, offset, shift, size, useFloating } from "@floating-ui/react-dom";
import { LexicalComposer } from "@lexical/react/LexicalComposer";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import { ContentEditable } from "@lexical/react/LexicalContentEditable";
import { PlainTextPlugin } from "@lexical/react/LexicalPlainTextPlugin";
import { createEmptyHistoryState, HistoryPlugin } from "@lexical/react/LexicalHistoryPlugin";
import { OnChangePlugin } from "@lexical/react/LexicalOnChangePlugin";
import { LexicalErrorBoundary } from "@lexical/react/LexicalErrorBoundary";
import {
  LexicalTypeaheadMenuPlugin,
  MenuOption,
  type MenuRenderFn,
  type MenuTextMatch,
} from "@lexical/react/LexicalTypeaheadMenuPlugin";
import {
  $createTextNode,
  $getNodeByKey,
  $getPreviousSelection,
  $getRoot,
  $getSelection,
  $isElementNode,
  $isRangeSelection,
  $isTextNode,
  $setSelection,
  BEFORE_INPUT_COMMAND,
  BLUR_COMMAND,
  COMMAND_PRIORITY_BEFORE_EDITOR,
  COMMAND_PRIORITY_LOW,
  CONTROL_OR_META,
  HISTORY_PUSH_TAG,
  KEY_DOWN_COMMAND,
  KEY_ENTER_COMMAND,
  KEY_ESCAPE_COMMAND,
  PASTE_COMMAND,
  SKIP_DOM_SELECTION_TAG,
  SKIP_SCROLL_INTO_VIEW_TAG,
  isExactShortcutMatch,
  mergeRegister,
  type PointType,
  type RangeSelection,
  type TextNode,
} from "lexical";
import type { FileKind } from "@flame/runtime-client/wire";
import {
  FileIcon,
  isImeKey,
  useContentVisible,
  Button,
  ButtonPrimitive,
  MENU_SURFACE,
} from "@flame/ui";
import { FLOATING_PANEL } from "@flame/ui/floating-surface";
import { workspaceLabels } from "@flame/ui/workspace-labels";
import { useComposer } from "@/features/composer/public/composer";
import { resolvedWorkspaceId, useActiveSessionWorkspace } from "@/features/agent/public/session";
import { useWorkspaceListFiles } from "@/features/workspace/public/queries";
import { workspaceViewOwnsInitialFocus } from "@/features/workspace/public/viewReloadFocus";
import {
  useSlashCommandSuggestions,
  COMPOSER_KEY_BINDING,
} from "@/features/composer/public/extensionPoints";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { useSubmitComposer } from "@/features/composer/ui/useSubmitComposer";
import { ComposerCapabilities } from "@/features/composer/ui/composerCapabilities";
import {
  composerKeyBindingKey,
  composerPasteIntent,
} from "@/features/composer/application/composerInputEvents";
import { imageFiles } from "@/features/composer/adapters/imageFiles";
import { labelText, useT, type Label } from "@/lib/i18n/index";
import { useNotifications } from "@/features/notifications/public/notifier";
import * as stylex from "@stylexjs/stylex";
import { splitFilePath } from "@/lib/path";
import { color, motion, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";

import {
  $createFileReference,
  $restoreContent,
  COMPOSER_NODES,
  readContent,
} from "@/features/composer/adapters/composerDocument";
import { type DraftContent } from "@/features/composer/domain/draft";

const TEXT_FORMAT_KEYS = ["b", "i", "u"];

const styles = stylex.create({
  host: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    justifyContent: "center",
    flexShrink: 0,
    // Limit travel to the surrounding padding, even across a paste or a quick reversal.
    height: "var(--draft-height, auto)",
    minHeight: "calc(var(--draft-height) - 2 * var(--draft-travel))",
    maxHeight: "calc(var(--draft-height) + 2 * var(--draft-travel))",
    marginInlineStart: "calc(-1 * var(--composer-editor-start))",
    marginInlineEnd: "calc(-1 * var(--composer-editor-end))",
    transitionProperty: "height",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  // The overlay does not size the editor, so a wrapped placeholder would run into the toolbar.
  placeholder: {
    position: "absolute",
    insetBlockStart: 0,
    insetInlineStart: "var(--composer-editor-start)",
    insetInlineEnd: "var(--composer-editor-end)",
    overflow: "hidden",
    whiteSpace: "nowrap",
    textOverflow: "ellipsis",
    pointerEvents: "none",
    color: color.foregroundFaint,
    opacity: "var(--composer-placeholder-opacity, 1)",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
  editor: {
    flexShrink: 0,
    paddingInlineStart: "var(--composer-editor-start)",
    paddingInlineEnd: "var(--composer-editor-end)",
    minHeight: "var(--composer-editor-min-height)",
    maxHeight: "8lh",
    overflowY: "auto",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  menuAnchor: { visibility: { default: "hidden", ":has(> *)": "visible" } },
  // Lexical owns the caret anchor, not the visible menu's collision geometry.
  menuHost: { position: "relative", width: 0, height: 0 },
  menu: {
    zIndex: "var(--layer-floating)",
    overflow: "auto",
    overscrollBehavior: "contain",
    boxSizing: "border-box",
    width: "max-content",
    minWidth: "min(14rem, var(--composer-menu-width, 90vw))",
    maxWidth: "min(30rem, 90vw, var(--composer-menu-width, 90vw))",
    maxHeight: "min(18rem, var(--composer-menu-height, 100dvh))",
  },
  fileMenu: { width: "min(22rem, 90vw, var(--composer-menu-width, 90vw))" },
  option: {
    display: "flex",
    alignItems: "baseline",
    gap: space.s2,
    width: "100%",
    textAlign: "start",
    padding: space.s2,
    borderRadius: radius.menu,
    color: color.foreground,
    backgroundColor: "transparent",
    borderWidth: 0,
  },
  fileOption: {
    display: "grid",
    gridTemplateColumns: "auto minmax(0, 1fr)",
    alignItems: "center",
    rowGap: space.s0_5,
  },
  fileIcon: { gridRow: "span 2", color: color.muted },
  selected: { backgroundColor: surface.hover },
  fileName: { overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" },
  optionDescription: {
    minWidth: 0,
    overflow: "hidden",
    color: color.muted,
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  feedback: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s2,
    padding: space.s2,
    color: color.muted,
    overflowWrap: "anywhere",
  },
});
const MENU_GAP = 4;

// Lexical uses this ID format for keyboard-driven aria-activedescendant.
const optionId = (index: number) => `typeahead-item-${index}`;

function MenuPlacement({
  anchor,
  label,
  kind,
  tokenLength,
  selectedIndex,
  children,
}: {
  anchor: HTMLElement;
  label: string;
  kind: "file" | "slash";
  tokenLength: number;
  selectedIndex: number | null;
  children: ReactNode;
}) {
  const [editor] = useLexicalComposerContext();
  const editorRoot = editor.getRootElement();
  const labelId = useId();
  useLayoutEffect(() => {
    anchor.setAttribute("aria-labelledby", labelId);
    return () => anchor.removeAttribute("aria-labelledby");
  }, [anchor, labelId]);
  useEffect(() => {
    const root = editor.getRootElement();
    if (!root) return;
    const activeOption =
      selectedIndex !== null && selectedIndex >= 0 ? optionId(selectedIndex) : null;
    // Selection can also move on hover or when the result list shrinks.
    if (activeOption) root.setAttribute("aria-activedescendant", activeOption);
    else root.removeAttribute("aria-activedescendant");
    return () => {
      if (root.getAttribute("aria-activedescendant") === activeOption)
        root.removeAttribute("aria-activedescendant");
    };
  }, [editor, selectedIndex]);

  const reference = useMemo(
    () => ({
      contextElement: editorRoot ?? anchor,
      getBoundingClientRect() {
        const selection = editorRoot?.ownerDocument.getSelection();
        const node = selection?.anchorNode;
        if (
          !selection?.isCollapsed ||
          !selection.rangeCount ||
          !node ||
          !editorRoot?.contains(node)
        )
          return (editorRoot ?? anchor).getBoundingClientRect();

        const range = selection.getRangeAt(0).cloneRange();
        const start = selection.anchorOffset - tokenLength;
        if (node.nodeType === Node.TEXT_NODE && start >= 0) range.setStart(node, start);
        const token = range.getClientRects()[0] ?? range.getBoundingClientRect();
        // Follow the token across but open beyond the composer's edge, not over its frame.
        const surface = editorRoot.closest('[data-slot="composer-root"]')?.getBoundingClientRect();
        if (!surface || surface.top > token.top) return token;
        return DOMRect.fromRect({
          x: token.left,
          y: surface.top,
          width: token.width,
          height: token.bottom - surface.top,
        });
      },
    }),
    [anchor, editorRoot, tokenLength],
  );
  const { refs, floatingStyles, isPositioned, update } = useFloating({
    elements: { reference },
    strategy: "fixed",
    placement: "top-start",
    whileElementsMounted: autoUpdate,
    middleware: [
      offset(MENU_GAP),
      flip({ padding: MENU_GAP }),
      shift({ padding: MENU_GAP }),
      size({
        padding: MENU_GAP,
        apply({ availableWidth, availableHeight, elements }) {
          elements.floating.style.setProperty(
            "--composer-menu-width",
            `${Math.max(0, availableWidth)}px`,
          );
          elements.floating.style.setProperty(
            "--composer-menu-height",
            `${Math.max(0, availableHeight)}px`,
          );
        },
      }),
    ],
  });
  useEffect(() => editor.registerUpdateListener(update), [editor, update]);
  return (
    <div {...stylex.props(styles.menuHost)}>
      <span id={labelId} hidden>
        {label}
      </span>
      <div
        ref={refs.setFloating}
        {...stylex.props(
          FLOATING_PANEL,
          MENU_SURFACE.content,
          styles.menu,
          kind === "file" && styles.fileMenu,
          typeStep.uiSm,
        )}
        style={{ ...floatingStyles, visibility: isPositioned ? "visible" : "hidden" }}
      >
        {children}
      </div>
    </div>
  );
}
class Candidate extends MenuOption {
  constructor(
    readonly label: string,
    readonly source: { kind: "file"; type: FileKind } | { kind: "slash"; description?: Label },
  ) {
    super(source.kind + ":" + label);
  }
}

function suggestionToken(text: string): string | undefined {
  return /(?:^|\s)(@[^\s@]*|\/[^\s/]*)$/.exec(text)?.[1];
}

function $selectSuggestionToken(
  expected: string,
  splitNode: TextNode | null,
): RangeSelection | null {
  const selection = $getSelection();
  if (!$isRangeSelection(selection) || !selection.isCollapsed() || selection.anchor.type !== "text")
    return null;
  const caret = selection.anchor.getNode();
  if (!$isTextNode(caret) || !caret.isSimpleText()) return null;
  const end = selection.anchor.offset;
  const text = caret.getTextContent().slice(0, end);
  if (suggestionToken(text) === expected) {
    selection.setTextNodeRange(caret, end - expected.length, caret, end);
    return selection;
  }

  // Lexical can split the preceding match while the current options are already visible.
  const previous = splitNode === caret ? caret.getPreviousSibling() : null;
  if (!$isTextNode(previous) || !previous.isSimpleText()) return null;
  const preceding = previous.getTextContent();
  if (suggestionToken(preceding + text) !== expected) return null;
  selection.setTextNodeRange(previous, preceding.length + end - expected.length, caret, end);
  return selection;
}

function Suggestions() {
  const t = useT();
  const [editor] = useLexicalComposerContext();
  const commands = useSlashCommandSuggestions();
  const [match, setMatch] = useState<{ query: string; kind: "file" | "slash" } | null>(null);
  const pendingKind = useRef<"file" | "slash">("file");
  const query = match?.query ?? null;
  const kind = match?.kind ?? "file";
  const setQuery = useCallback(
    (query: string | null) =>
      setMatch((previous) =>
        query === null
          ? null
          : previous?.query === query && previous.kind === pendingKind.current
            ? previous
            : { query, kind: pendingKind.current },
      ),
    [],
  );
  const trigger = useCallback((text: string): MenuTextMatch | null => {
    const token = suggestionToken(text);
    if (!token) return null;
    pendingKind.current = token.startsWith("@") ? "file" : "slash";
    return {
      leadOffset: text.length - token.length,
      matchingString: token.slice(1),
      replaceableString: token,
    };
  }, []);
  const workspaceId = resolvedWorkspaceId(useActiveSessionWorkspace());
  const listing = useWorkspaceListFiles(
    query !== null && kind === "file" && workspaceId !== undefined
      ? { workspaceId, recursive: true, nameQuery: query, limit: 8 }
      : undefined,
  );
  // Prefix slash-separated paths so backslashes inside relative names stay literal.
  const fileLocations = useMemo(
    () =>
      workspaceLabels(
        (listing.data?.items ?? []).map(({ path }) => `/${splitFilePath(path).directory}`),
      ),
    [listing.data],
  );
  const options = useMemo(
    () =>
      query === null
        ? []
        : kind === "file"
          ? (listing.data?.items ?? []).map(
              (entry) => new Candidate(entry.path, { kind: "file", type: entry.kind }),
            )
          : commands
              .filter(({ command }) => command.toLowerCase().startsWith("/" + query.toLowerCase()))
              .map(
                ({ command, description }) =>
                  new Candidate(command, { kind: "slash", description }),
              ),
    [query, kind, listing.data, commands],
  );
  const renderMenu: MenuRenderFn<Candidate> = (
    anchor,
    { selectedIndex, setHighlightedIndex, selectOptionAndCleanUp, options: items },
    matchingString,
  ) =>
    anchor.current
      ? createPortal(
          <MenuPlacement
            anchor={anchor.current}
            label={t(kind === "file" ? "composer.mention.heading" : "composer.slash.heading")}
            kind={kind}
            tokenLength={1 + matchingString.length}
            selectedIndex={selectedIndex}
          >
            <div>
              {items.map((option, index) => (
                <ButtonPrimitive
                  type="button"
                  role="option"
                  id={optionId(index)}
                  aria-selected={selectedIndex === index}
                  aria-label={option.source.kind === "file" ? option.label : undefined}
                  title={option.source.kind === "file" ? option.label : undefined}
                  tabIndex={-1}
                  key={option.key}
                  ref={(node) => option.setRefElement(node)}
                  onMouseDown={(event) => event.preventDefault()}
                  onMouseEnter={() => setHighlightedIndex(index)}
                  onClick={() => selectOptionAndCleanUp(option)}
                  {...stylex.props(
                    styles.option,
                    kind === "file" && styles.fileOption,
                    selectedIndex === index && styles.selected,
                  )}
                >
                  {option.source.kind === "file" ? (
                    <FileOption
                      path={option.label}
                      type={option.source.type}
                      locations={fileLocations}
                      rootLabel={t("composer.mention.root")}
                    />
                  ) : (
                    <>
                      <span>{option.label}</span>
                      {option.source.description && (
                        <span {...stylex.props(styles.optionDescription)}>
                          {labelText(option.source.description, t)}
                        </span>
                      )}
                    </>
                  )}
                </ButtonPrimitive>
              ))}
            </div>
            {kind === "file" && items.length === 0 && (
              <div role="status" {...stylex.props(styles.feedback)}>
                {workspaceId === undefined ? (
                  t("composer.mention.status.no-workspace")
                ) : listing.isPending ? (
                  t("common.loading")
                ) : listing.isError ? (
                  <>
                    <span>{listing.error.message}</span>
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        void listing.refetch();
                        editor.focus();
                      }}
                    >
                      {t("common.retry")}
                    </Button>
                  </>
                ) : (
                  t("composer.mention.status.empty")
                )}
              </div>
            )}
          </MenuPlacement>,
          anchor.current,
        )
      : null;

  // Keep the caret match while command hints load. Lexical's empty default menu leaves the keys to the editor.
  const showMenu = kind === "file" || options.length > 0;
  return (
    <LexicalTypeaheadMenuPlugin<Candidate>
      anchorClassName={stylex.props(styles.menuAnchor).className}
      options={options}
      preselectFirstItem={options.length > 0}
      onQueryChange={setQuery}
      triggerFn={trigger}
      onSelectOption={(option, node, close) => {
        const prefix = option.source.kind === "file" ? "@" : "/";
        const selection = query !== null ? $selectSuggestionToken(prefix + query, node) : null;
        if (selection) {
          const replacement =
            option.source.kind === "file"
              ? $createFileReference(option.label)
              : $createTextNode(option.label);
          selection.insertNodes([replacement]);
          const suffix = option.source.kind === "file" ? replacement.getNextSibling() : null;
          if (
            $isTextNode(suffix) &&
            suffix.isSimpleText() &&
            /^[^\S\r\n]/.test(suffix.getTextContent())
          ) {
            suffix.select(1, 1);
          } else {
            const after = $getSelection();
            if ($isRangeSelection(after)) after.insertText(" ");
          }
        }
        close();
      }}
      menuRenderFn={showMenu ? renderMenu : undefined}
    />
  );
}
function FileOption({
  path,
  type,
  locations,
  rootLabel,
}: {
  path: string;
  type: FileKind;
  locations: ReadonlyMap<string, string>;
  rootLabel: string;
}) {
  const { directory, name } = splitFilePath(path);
  const location = directory
    ? (locations.get(`/${directory}`) ?? directory).replace(/^\//, "")
    : rootLabel;
  return (
    <>
      <FileIcon path={path} type={type} size="lg" {...stylex.props(styles.fileIcon)} />
      <span dir="auto" {...stylex.props(styles.fileName)}>
        {name}
      </span>
      <span
        dir={directory ? "ltr" : undefined}
        {...stylex.props(styles.optionDescription, typeStep.uiXs)}
      >
        {location}
      </span>
    </>
  );
}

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

function Commands({ draftKey, onAddImages, onAddPaste, acceptsImages }: CommandProps) {
  const [editor] = useLexicalComposerContext();
  const access = useComposer();
  const submit = useSubmitComposer();
  const visible = useContentVisible();
  const { messages } = useNotifications();
  const t = useT();
  const revision = useRef<object>({});
  const lastContent = useRef<DraftContent | null>(null);
  const [history] = useState(createEmptyHistoryState);
  useEffect(() => {
    const initial = editor.getEditorState();
    // Lexical's first update needs an existing entry to make it undoable.
    if (history.current === null && !initial.isEmpty())
      history.current = { editor, editorState: initial };
  }, [editor, history]);
  // Return focus in the reveal commit. On hide Lexical still needs to observe
  // blur from the workspace's focus handoff before it stops listening.
  useLayoutEffect(() => {
    if (visible) editor.setEditable(true);
  }, [editor, visible]);
  useEffect(() => {
    if (!visible) editor.setEditable(false);
  }, [editor, visible]);
  useEffect(() => {
    let release = () => {};
    const stop = editor.registerRootListener((root) => {
      release();
      if (!root) return;
      let blurredSelection: { range: RangeSelection; revision: object } | null = null;
      const releaseBreak = editor.registerCommand(
        BEFORE_INPUT_COMMAND,
        (event) => {
          // WebKit can send a line break to the retained editor selection after focus leaves.
          if (
            (event.inputType !== "insertParagraph" && event.inputType !== "insertLineBreak") ||
            root.contains(root.ownerDocument.activeElement) ||
            event.isComposing ||
            editor.isComposing()
          )
            return false;
          event.preventDefault();
          return true;
        },
        COMMAND_PRIORITY_LOW,
      );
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
        restore: (content) => {
          if (readContent(editor.getEditorState()).equals(content)) return;
          // Updating a retained DOM selection can move focus back into the editor in WebKit.
          const focused = root.contains(root.ownerDocument.activeElement);
          editor.update(() => $restoreContent(content), {
            discrete: true,
            tag: focused ? undefined : SKIP_DOM_SELECTION_TAG,
          });
        },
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
        releaseBreak();
      };
    });
    return () => {
      stop();
      release();
    };
  }, [editor, access, draftKey]);
  useEffect(() => {
    const dispatchKeyBinding = (
      event: KeyboardEvent | null,
      commandKey: "Enter" | "Escape" | null,
    ) => {
      if (!event || !visible || event.defaultPrevented || editor.isComposing() || isImeKey(event))
        return false;

      const key = composerKeyBindingKey(event);
      const editorCommandKey = key === "Enter" || key === "Escape" ? key : null;
      if (editorCommandKey !== commandKey) return false;

      const binding = lookupExtensionByKey(COMPOSER_KEY_BINDING, key);
      if (binding?.handler) {
        const handled = (commandKey !== null && event.repeat) || binding.handler({ submit, event });
        if (handled) {
          event.preventDefault();
          return true;
        }
      }

      // Lexical reserves these formatting keys even in PlainTextPlugin.
      // Leave the DOM event uncancelled for the app keymap.
      return (
        commandKey === null &&
        TEXT_FORMAT_KEYS.some((key) => isExactShortcutMatch(event, key, CONTROL_OR_META))
      );
    };

    return mergeRegister(
      editor.registerCommand(
        KEY_DOWN_COMMAND,
        (event) => dispatchKeyBinding(event, null),
        COMMAND_PRIORITY_LOW,
      ),
      // Typeahead accepts or dismisses its menu before sending or stopping a Run.
      editor.registerCommand(
        KEY_ENTER_COMMAND,
        (event) => dispatchKeyBinding(event, "Enter"),
        COMMAND_PRIORITY_BEFORE_EDITOR,
      ),
      editor.registerCommand(
        KEY_ESCAPE_COMMAND,
        (event) => dispatchKeyBinding(event, "Escape"),
        COMMAND_PRIORITY_BEFORE_EDITOR,
      ),
    );
  }, [editor, visible, submit]);
  useEffect(
    () =>
      editor.registerCommand(
        PASTE_COMMAND,
        (event) => {
          if (!(event instanceof ClipboardEvent)) return false;
          const files = imageFiles(event.clipboardData?.files);
          const intent = composerPasteIntent(
            files,
            event.clipboardData?.getData("text/plain") ?? "",
            acceptsImages,
          );
          if (files.length && !acceptsImages)
            messages.notify("error", t("composer.attachImage.unsupported"));
          if (intent.kind === "native") return false;
          event.preventDefault();
          if (intent.kind === "images") onAddImages(intent.files);
          if (intent.kind === "large-text") onAddPaste(intent.text);
          return true;
        },
        COMMAND_PRIORITY_LOW,
      ),
    [editor, onAddImages, onAddPaste, acceptsImages, messages, t],
  );
  return (
    <>
      <HistoryPlugin externalHistoryState={history} />
      <OnChangePlugin
        ignoreSelectionChange
        ignoreHistoryMergeTagChange={false}
        onChange={(state) => {
          const content = readContent(state);
          if (lastContent.current?.equals(content)) return;
          lastContent.current = content;
          revision.current = {};
          access.checkpoint(content);
        }}
      />
    </>
  );
}
interface CommandProps {
  draftKey: string;
  onAddImages(files: File[]): void;
  onAddPaste(text: string): void;
  acceptsImages: boolean;
}
export function ComposerEditor({
  inputRef,
  ...commands
}: CommandProps & {
  inputRef: RefObject<HTMLDivElement | null>;
}) {
  const access = useComposer();
  const t = useT();
  const running = useIsCurrentRootRunning();
  const { warningId, waiting } = use(ComposerCapabilities);
  const placeholder = t(
    waiting
      ? "composer.placeholder.waiting"
      : running
        ? "composer.placeholder.steer"
        : "composer.placeholder",
  );
  const [initial] = useState(() => access.initialContent());
  const frame = useRef<HTMLDivElement>(null);
  const visible = useContentVisible();
  useLayoutEffect(() => {
    const host = frame.current;
    const input = inputRef.current;
    if (!visible || !host || !input) return;
    // Only the frame transitions. Lexical keeps its natural line and scroll geometry.
    const resize = new ResizeObserver(([entry]) => {
      if (entry) host.style.setProperty("--draft-height", `${entry.contentRect.height}px`);
    });
    resize.observe(input);
    return () => {
      resize.disconnect();
      host.style.removeProperty("--draft-height");
    };
  }, [inputRef, visible]);
  return (
    <LexicalComposer
      initialConfig={{
        namespace: "FlameComposer",
        nodes: COMPOSER_NODES,
        onError: (error) => {
          throw error;
        },
        editorState: () => {
          $restoreContent(initial);
          if (workspaceViewOwnsInitialFocus()) $setSelection(null);
        },
      }}
    >
      <div ref={frame} {...stylex.props(styles.host)}>
        <PlainTextPlugin
          contentEditable={
            <ContentEditable
              ref={inputRef}
              ariaAutoComplete="list"
              aria-label={t("composer.input.label")}
              aria-describedby={warningId}
              aria-placeholder={placeholder}
              placeholder={() => (
                <span aria-hidden="true" {...stylex.props(styles.placeholder, typeStep.prose)}>
                  {placeholder}
                </span>
              )}
              data-slot="composer-input"
              data-chrome-focus=""
              {...stylex.props(styles.editor, typeStep.prose)}
            />
          }
          ErrorBoundary={LexicalErrorBoundary}
        />
      </div>
      <Commands {...commands} />
      <Suggestions />
    </LexicalComposer>
  );
}
