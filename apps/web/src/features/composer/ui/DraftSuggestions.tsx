import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";
import { autoUpdate, flip, offset, shift, size, useFloating } from "@floating-ui/react-dom";
import { useLexicalComposerContext } from "@lexical/react/LexicalComposerContext";
import {
  LexicalTypeaheadMenuPlugin,
  MenuOption,
  type MenuRenderFn,
  type MenuTextMatch,
} from "@lexical/react/LexicalTypeaheadMenuPlugin";
import {
  $createTextNode,
  $getSelection,
  $isRangeSelection,
  $isTextNode,
  type RangeSelection,
  type TextNode,
} from "lexical";
import type { FileKind } from "@flame/runtime-client/wire";
import * as stylex from "@stylexjs/stylex";
import { Button, ButtonPrimitive, FileIcon, FileName, MENU_SURFACE } from "@flame/ui";
import { FLOATING_PANEL } from "@flame/ui/floating-surface";
import { color, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { resolvedWorkspaceId, useActiveSessionWorkspace } from "@/features/agent/public/session";
import { $createFileReference } from "@/features/composer/adapters/composerDocument";
import { type SlashCommandSuggestion } from "@/features/composer/public/extensionPoints";
import { useWorkspaceFileSearch } from "@/features/workspace/public/queries";
import { labelText, useT, type Label } from "@/lib/i18n/index";

const styles = stylex.create({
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
    paddingBlock: space.s1_5,
    paddingInline: space.s2,
    borderRadius: radius.menu,
    color: color.foreground,
    backgroundColor: "transparent",
    borderWidth: 0,
  },
  fileOption: { alignItems: "center" },
  selected: { backgroundColor: surface.hover },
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
// More are asked for than are shown, so a longer query narrows them before it is answered.
const MENTION_MATCHES = 50;
const MENTION_ROWS = 8;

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

/** Offers what can follow an `@` or a `/` while it is typed. */
export function DraftSuggestions({ commands }: { commands: readonly SlashCommandSuggestion[] }) {
  const t = useT();
  const [editor] = useLexicalComposerContext();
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
  const files = useWorkspaceFileSearch(
    workspaceId,
    kind === "file" && query !== null ? query : undefined,
    MENTION_MATCHES,
  );
  const mentions = useMemo(() => files.entries?.slice(0, MENTION_ROWS) ?? [], [files.entries]);
  const options = useMemo(
    () =>
      query === null
        ? []
        : kind === "file"
          ? mentions.map((entry) => new Candidate(entry.path, { kind: "file", type: entry.kind }))
          : commands
              .filter(({ command }) => command.toLowerCase().startsWith("/" + query.toLowerCase()))
              .map(
                ({ command, description }) =>
                  new Candidate(command, { kind: "slash", description }),
              ),
    [query, kind, mentions, commands],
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
                    <>
                      <FileIcon path={option.label} type={option.source.type} />
                      <FileName path={option.label} />
                    </>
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
                ) : files.isPending ? (
                  t("common.loading")
                ) : files.error ? (
                  <>
                    <span>{files.error.message}</span>
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        void files.refetch();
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
