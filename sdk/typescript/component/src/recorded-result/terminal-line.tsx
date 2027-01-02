import * as token from "@flame/ui/tokens.stylex";
import type { ReactNode } from "react";
import type { TerminalLine, TextInk } from "./terminal-text";

const INK: Readonly<Record<TextInk, string>> = {
  muted: token.color.muted,
  danger: token.color.dangerSoftForeground,
  success: token.color.successSoftForeground,
  warning: token.color.warningSoftForeground,
  accent: token.color.accentSoftForeground,
};

export interface TextMatch {
  readonly start: number;
  readonly end: number;
}

function markMatches(
  text: string,
  offset: number,
  matches: readonly TextMatch[],
  current: TextMatch | undefined,
) {
  const parts: ReactNode[] = [];
  let cursor = 0;
  for (const match of matches) {
    const start = Math.max(match.start - offset, 0);
    const end = Math.min(match.end - offset, text.length);
    if (start >= end) continue;
    parts.push(
      text.slice(cursor, start),
      <mark
        key={start}
        data-current={match === current || undefined}
        style={
          match === current
            ? {
                backgroundColor: token.surface.accent,
                color: token.color.accentForeground,
              }
            : undefined
        }
      >
        {text.slice(start, end)}
      </mark>,
    );
    cursor = end;
  }
  parts.push(text.slice(cursor));
  return parts;
}

export function currentMatch(place: ParentNode) {
  return place.querySelector("mark[data-current]");
}

/**
 * Escapes determine the style of text only; output never becomes markup or links.
 */
export function renderLine(
  { spans }: TerminalLine,
  matches: readonly TextMatch[] = [],
  current?: TextMatch,
): ReactNode {
  let offset = 0;
  return spans.map(({ text, style }, index) => {
    const start = offset;
    offset += text.length;
    return (
      <span
        key={index}
        style={{
          color: style.ink && INK[style.ink],
          fontWeight: style.bold ? "bold" : undefined,
          opacity: style.dim ? 0.7 : undefined,
          textDecoration: style.underline ? "underline" : undefined,
        }}
      >
        {matches.length ? markMatches(text, start, matches, current) : text}
      </span>
    );
  });
}
