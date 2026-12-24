import * as stylex from "@stylexjs/stylex";
import { useMemo, useState, type KeyboardEvent } from "react";
import { ButtonPrimitive, CodeFrame, isImeKey, ScrollFrame, vocab } from "@flame/ui";
import { color, face, leading, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { type SearchResult } from "@/features/chat/public/tools/toolResult";
import {
  matchesByFile,
  wordFinder,
  type MatchedLine,
} from "@/features/chat/tools/application/searchMatches";
import { resultFrame } from "@/features/chat/tools/ui/resultFrame";
import { openWorkspaceFile } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { AgentFileRow, fileRow } from "@/ui/agent/index";

const styles = stylex.create({
  list: { padding: space.s1_5 },
  line: {
    gap: space.s3,
    minHeight: "max(var(--control-height-xs), var(--control-target-min))",
    // The numbers start under the name of their file.
    paddingInlineStart: `calc(${space.s2_5} + var(--icon-md) + ${space.s2})`,
    lineHeight: leading.snug,
    color: color.muted,
  },
  number: { flexShrink: 0, textAlign: "end", userSelect: "none", color: color.foregroundFaint },
  found: { color: color.foreground, fontWeight: weight.medium },
  more: { margin: 0, paddingInline: space.s2_5, paddingBlock: space.s1 },
});

const STEP: Partial<Record<string, (at: number, last: number) => number>> = {
  ArrowDown: (at, last) => Math.min(at + 1, last),
  ArrowUp: (at) => Math.max(at - 1, 0),
  Home: () => 0,
  End: (_at, last) => last,
};

const rowsOf = (list: HTMLElement): HTMLElement[] => [...list.querySelectorAll("button")];

/** What a search found, file by file. A press opens the file there. */
export function ToolMatches({
  label,
  pattern,
  result,
}: {
  label: string;
  pattern?: unknown;
  result: SearchResult;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const files = useMemo(() => matchesByFile(result.hits), [result]);
  const words = useMemo(() => wordFinder(pattern), [pattern]);
  // The whole list is one tab stop.
  const [current, setCurrent] = useState(0);
  let row = 0;
  const stop = () => (row++ === current ? 0 : -1);

  const move = (event: KeyboardEvent<HTMLElement>) => {
    const step = STEP[event.key];
    if (!step || isImeKey(event.nativeEvent) || event.metaKey || event.ctrlKey || event.altKey)
      return;
    const rows = rowsOf(event.currentTarget);
    const at = rows.findIndex((candidate) => candidate === event.target);
    if (at < 0) return;
    event.preventDefault();
    event.stopPropagation();
    rows[step(at, rows.length - 1)]?.focus();
  };

  return (
    <CodeFrame styles={resultFrame.size}>
      <ScrollFrame
        role="group"
        aria-label={label}
        tabIndex={-1}
        onKeyDown={move}
        onFocus={({ currentTarget, target }) => {
          const at = rowsOf(currentTarget).findIndex((candidate) => candidate === target);
          if (at >= 0) setCurrent(at);
        }}
        // Lines end at the frame instead of widening it.
        contentElement={<div role="presentation" style={{ minWidth: 0 }} />}
        {...stylex.props(styles.list, typeStep.uiMd)}
      >
        {files.map(({ path, lines }) => {
          const width = `${Math.max(...lines.map(({ number }) => String(number ?? "").length), 1)}ch`;
          return (
            <div key={path}>
              <AgentFileRow
                file={{ path }}
                tabIndex={stop()}
                onOpen={(origin) =>
                  void openWorkspaceFile(workspace, path, lines[0]?.number, origin)
                }
              />
              {lines.map(({ number, text }, index) => (
                <ButtonPrimitive
                  key={index}
                  tabIndex={stop()}
                  title={text}
                  onClick={({ currentTarget }) =>
                    void openWorkspaceFile(workspace, path, number, currentTarget)
                  }
                  {...stylex.props(
                    fileRow.row,
                    fileRow.action,
                    styles.line,
                    face.mono,
                    typeStep.code,
                  )}
                >
                  {number !== undefined && (
                    <span style={{ minWidth: width }} {...stylex.props(styles.number)}>
                      {number}
                    </span>
                  )}
                  <span {...stylex.props(vocab.truncate)}>
                    <FoundText text={text} words={words} />
                  </span>
                </ButtonPrimitive>
              ))}
            </div>
          );
        })}
        {result.more && (
          <p {...stylex.props(styles.more, vocab.muted, typeStep.uiSm)}>
            {t("tool.matches.more", { count: result.hits.length })}
          </p>
        )}
      </ScrollFrame>
    </CodeFrame>
  );
}

const LEAD = 24;

function FoundText({ text, words }: { text: MatchedLine["text"]; words: RegExp | undefined }) {
  if (!words) return text;
  // A word far along a long line would end up past the edge.
  const at = text.search(words);
  const shown = at > 2 * LEAD ? `…${text.slice(at - LEAD)}` : text;
  // A captured separator lands on every odd place.
  return shown.split(words).map((part, index) =>
    index % 2 ? (
      <span key={index} {...stylex.props(styles.found)}>
        {part}
      </span>
    ) : (
      part
    ),
  );
}
