import * as stylex from "@stylexjs/stylex";
import {
  detectPlatform,
  formatForDisplay,
  normalizeHotkey,
} from "@tanstack/react-hotkeys";
import { Kbd } from "./kbd";
import { space } from "../tokens.stylex";

const styles = stylex.create({
  keys: {
    display: "inline-flex",
    alignItems: "center",
    verticalAlign: "top",
    gap: space.s1,
  },
});

export function shortcutLabel(combo: string): string {
  return formatForDisplay(normalizeHotkey(combo), {
    separatorToken: detectPlatform() === "mac" ? "" : undefined,
  });
}

export function ShortcutKeys({
  combo,
  compact,
  className,
  id,
}: {
  combo: string;
  compact?: boolean;
  className?: string;
  id?: string;
}) {
  const normalized = normalizeHotkey(combo);
  return (
    <span id={id} className={className}>
      <span className="sr-only">
        {formatForDisplay(normalized, { useSymbols: false })}
      </span>
      {compact ? (
        <Kbd aria-hidden variant="light">
          {shortcutLabel(combo)}
        </Kbd>
      ) : (
        <span aria-hidden {...stylex.props(styles.keys)}>
          {formatForDisplay(normalized, { parts: true }).map((part, index) => (
            <Kbd key={index}>{part}</Kbd>
          ))}
        </span>
      )}
    </span>
  );
}
