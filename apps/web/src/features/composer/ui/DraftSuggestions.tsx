import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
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
  COMMAND_PRIORITY_BEFORE_LOW,
  KEY_ARROW_DOWN_COMMAND,
  KEY_ARROW_UP_COMMAND,
  mergeRegister,
  type RangeSelection,
  type TextNode,
} from "lexical";
import type { FileKind } from "@flame/runtime-client/wire";
import * as stylex from "@stylexjs/stylex";
import { FileResult, SuggestionPopup, isImeKey } from "@flame/ui";
import { resolvedWorkspaceId, useActiveSessionWorkspace } from "@/features/agent/public/session";
import { $createFileReference } from "@/features/composer/adapters/composerDocument";
import type { SlashCommandSuggestion } from "@/features/composer/public/extensionPoints";
import { useWorkspaceFileSearch } from "@/features/workspace/public/queries";
import { labelText, useT, type Label } from "@/lib/i18n/index";

const styles = stylex.create({
  // Lexical places an anchor of its own, which stays out of the way until it holds the options.
  menuAnchor: { visibility: { default: "hidden", ':has([role="option"])': "visible" } },
});

// More are asked for than are shown, so a longer query narrows them before it is answered.
const MENTION_MATCHES = 50;
const MENTION_ROWS = 8;

// Lexical uses this ID format for keyboard-driven aria-activedescendant.
const optionId = (index: number) => `typeahead-item-${index}`;

function SuggestionStatus({ message }: { message: string }) {
  const [editor] = useLexicalComposerContext();
  useLayoutEffect(() => {
    // Lexical would point aria-activedescendant at option -1 in an empty custom menu.
    const stay = (event: KeyboardEvent) => {
      if (!isImeKey(event)) event.preventDefault();
      return true;
    };
    return mergeRegister(
      editor.registerCommand(KEY_ARROW_UP_COMMAND, stay, COMMAND_PRIORITY_BEFORE_LOW),
      editor.registerCommand(KEY_ARROW_DOWN_COMMAND, stay, COMMAND_PRIORITY_BEFORE_LOW),
    );
  }, [editor]);
  return message;
}

class Candidate extends MenuOption {
  constructor(
    readonly label: string,
    readonly source: { kind: "file"; type: FileKind } | { kind: "slash"; description?: Label },
  ) {
    super(source.kind + ":" + label);
  }
}

/** The commands whose name starts with the query, then those with a later word that does. */
function commandsNamed(query: string, commands: readonly SlashCommandSuggestion[]) {
  const containing = (part: string) =>
    commands.filter(({ command }) => command.toLowerCase().includes(part + query.toLowerCase()));
  return [...new Set([...containing("/"), ...containing("-")])];
}

function suggestionToken(text: string): string | undefined {
  return /(?:^|\s)(@[^\s@]*|\/[^\s/]*)$/.exec(text)?.[1];
}

function $selectSuggestionToken(
  expected: string,
  splitNode: TextNode | null,
): RangeSelection | null {
  const selection = $getSelection();
  if (
    !$isRangeSelection(selection) ||
    !selection.isCollapsed() ||
    selection.anchor.type !== "text"
  ) {
    return null;
  }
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
          : commandsNamed(query, commands).map(
              ({ command, description }) => new Candidate(command, { kind: "slash", description }),
            ),
    [query, kind, mentions, commands],
  );
  const renderMenu: MenuRenderFn<Candidate> = (
    anchor,
    { selectedIndex, setHighlightedIndex, selectOptionAndCleanUp, options: items },
    matchingString,
  ) => {
    const owner = editor.getRootElement();
    if (!anchor.current || !owner) return null;
    return (
      <SuggestionPopup
        owner={owner}
        listbox={anchor.current}
        label={t(kind === "file" ? "composer.mention.heading" : "composer.slash.heading")}
        tokenLength={1 + matchingString.length}
        wide={kind === "file"}
        selectedIndex={selectedIndex}
        onHighlight={setHighlightedIndex}
        options={items.map((option, index) => ({
          id: optionId(index),
          label:
            option.source.kind === "file" ? (
              <FileResult path={option.label} type={option.source.type} />
            ) : (
              option.label
            ),
          description:
            option.source.kind === "slash" && option.source.description
              ? labelText(option.source.description, t)
              : undefined,
          select: () => selectOptionAndCleanUp(option),
        }))}
        empty={
          <SuggestionStatus
            message={
              workspaceId === undefined
                ? t("composer.mention.status.no-workspace")
                : files.isPending
                  ? t("common.loading")
                  : files.error
                    ? files.error.message
                    : t("composer.mention.status.empty")
            }
          />
        }
        retry={
          workspaceId !== undefined && files.error && !files.isPending
            ? {
                label: t("common.retry"),
                run: () => {
                  void files.refetch();
                  editor.focus();
                },
              }
            : undefined
        }
      />
    );
  };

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
