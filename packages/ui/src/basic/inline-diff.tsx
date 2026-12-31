import * as stylex from "@stylexjs/stylex";
import { useMemo } from "react";
import { color, space, surface } from "../tokens.stylex";
import { wordDiff } from "../word-diff";

const styles = stylex.create({
  text: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  added: {
    color: color.successSoftForeground,
    backgroundColor: surface.successSoft,
    textDecorationLine: "underline",
    textUnderlineOffset: "0.2em",
  },
  removed: {
    color: color.dangerSoftForeground,
    backgroundColor: surface.dangerSoft,
    textDecorationLine: "line-through",
  },
  replacement: { marginInlineStart: "0.25em" },
  line: { display: "block" },
  values: {
    display: "inline-flex",
    maxWidth: "100%",
    flexWrap: "wrap",
    alignItems: "baseline",
    verticalAlign: "baseline",
    columnGap: space.s1_5,
  },
});

export interface InlineDiffProps {
  original: string;
  revised: string;
  locale?: string;
}

function Replacement({
  original,
  revised,
  stacked,
}: InlineDiffProps & { stacked: boolean }) {
  return (
    <>
      {original && <del {...stylex.props(styles.removed)}>{original}</del>}
      {revised && (
        <span {...stylex.props(stacked && styles.line)}>
          <ins
            {...stylex.props(
              styles.added,
              !!original && !stacked && styles.replacement,
            )}
          >
            {revised}
          </ins>
        </span>
      )}
    </>
  );
}

const numeric = /^[\p{N}\p{P}\p{S}]+$/u;

/** What changed, word by word. Undefined when there is too much to compare. */
export function compareWords(
  { original, revised, locale }: InlineDiffProps,
  inline = false,
) {
  const parts = wordDiff(original, revised, locale);
  if (
    inline &&
    original &&
    revised &&
    original !== revised &&
    (parts?.length === 1 || (numeric.test(original) && numeric.test(revised)))
  ) {
    return (
      <span {...stylex.props(styles.values)}>
        <span>
          <del {...stylex.props(styles.removed)}>{original}</del>
        </span>
        <span>
          <ins {...stylex.props(styles.added)}>{revised}</ins>
        </span>
      </span>
    );
  }
  return parts?.map((part, index) =>
    typeof part === "string" ? (
      part
    ) : (
      <Replacement
        key={index}
        {...part}
        stacked={parts.length === 1 && !!part.original && !!part.revised}
      />
    ),
  );
}

export function InlineDiff({ original, revised, locale }: InlineDiffProps) {
  const language =
    locale ?? (globalThis.document?.documentElement.lang || undefined);
  const words = useMemo(
    () => compareWords({ original, revised, locale: language }, true),
    [original, revised, language],
  );
  return (
    <span dir="auto" data-copyable="" {...stylex.props(styles.text)}>
      {words ?? <Replacement original={original} revised={revised} stacked />}
    </span>
  );
}
