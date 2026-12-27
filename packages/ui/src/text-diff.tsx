import * as stylex from "@stylexjs/stylex";
import { createTwoFilesPatch, diffArrays } from "diff";
import { useMemo, useState, type ReactNode } from "react";
import { CodeBody, CodeFrame, DiffBody } from "./code-block";
import { CopyButton } from "./copy-button";
import { ScrollRegion } from "./scroll-region";
import { Tabs } from "./tabs";
import { color, space, surface, weight } from "./tokens.stylex";

const styles = stylex.create({
  root: { minWidth: 0, overflowWrap: "anywhere" },
  header: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    columnGap: space.s2,
    fontWeight: weight.medium,
  },
  text: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
  body: { maxHeight: "min(22rem, 60dvh)" },
  panel: { marginBlockStart: 0, padding: 0 },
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
});

export interface TextDiffProps {
  label: string;
  original: string;
  revised: string;
  language?: string;
  locale?: string;
  labels: {
    changes: string;
    original: string;
    revised: string;
    copyOriginal: string;
    copyRevised: string;
    copied: string;
    unchanged: string;
    tooLarge: string;
  };
}

type InlineDiffProps = Pick<TextDiffProps, "original" | "revised" | "locale">;

const budget = { maxEditLength: 1024 };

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

function compareWords({ original, revised, locale }: InlineDiffProps) {
  if (original === revised) return original;
  const words = new Intl.Segmenter(locale, { granularity: "word" });
  function tokens(value: string) {
    return Array.from(words.segment(value), (piece) => piece.segment);
  }
  const changes = diffArrays(tokens(original), tokens(revised), budget);
  if (!changes) return;
  let shared = 0;
  let deleted = 0;
  let inserted = 0;
  for (const { value, added, removed } of changes) {
    for (const token of value) {
      if (!/[\p{L}\p{N}]/u.test(token)) continue;
      if (removed) deleted++;
      else if (added) inserted++;
      else shared++;
    }
  }
  if (shared < deleted && shared < inserted)
    return <Replacement original={original} revised={revised} stacked />;
  const parts: ReactNode[] = [];
  let before = "";
  let after = "";
  function flush(last: boolean) {
    if (!before && !after) return;
    parts.push(
      <Replacement
        key={parts.length}
        original={before}
        revised={after}
        stacked={last && !parts.length && !!before && !!after}
      />,
    );
    before = after = "";
  }
  changes.forEach(({ value, removed, added }, i) => {
    const text = value.join("");
    if (removed) before += text;
    else if (added) after += text;
    else if (
      before &&
      after &&
      /^[^\S\r\n]+$/u.test(text) &&
      changes[i + 1]?.removed
    ) {
      before += text;
      after += text;
    } else {
      flush(false);
      parts.push(text);
    }
  });
  flush(true);
  return parts;
}

export function InlineDiff({ original, revised, locale }: InlineDiffProps) {
  const words = useMemo(
    () => compareWords({ original, revised, locale }),
    [original, revised, locale],
  );
  return (
    <span dir="auto" data-copyable="" {...stylex.props(styles.text)}>
      {words ?? <Replacement original={original} revised={revised} stacked />}
    </span>
  );
}

function renderChanges({
  original,
  revised,
  language,
  label,
  locale,
  unchanged,
  tooLarge,
}: Omit<TextDiffProps, "labels"> &
  Pick<TextDiffProps["labels"], "unchanged" | "tooLarge">) {
  if (original === revised) return <span role="status">{unchanged}</span>;
  const unavailable = <span role="status">{tooLarge}</span>;
  if (language) {
    const patch = createTwoFilesPatch(
      "a/source." + language,
      "b/source." + language,
      original,
      revised,
      undefined,
      undefined,
      budget,
    );
    return patch ? (
      <CodeFrame>
        <DiffBody patch={patch} label={label} layout="unified" />
      </CodeFrame>
    ) : (
      unavailable
    );
  }
  const words = compareWords({ original, revised, locale });
  if (!words) return unavailable;
  return (
    <div dir="auto" data-copyable="" {...stylex.props(styles.text)}>
      {words}
    </div>
  );
}

const views = ["changes", "original", "revised"] as const;

export function TextDiff(props: TextDiffProps) {
  const { label, labels, original, revised, language, locale } = props;
  const [active, setActive] = useState("changes");
  const { unchanged, tooLarge } = labels;
  const changes = useMemo(
    () =>
      renderChanges({
        original,
        revised,
        label,
        language,
        locale,
        unchanged,
        tooLarge,
      }),
    [original, revised, label, language, locale, unchanged, tooLarge],
  );
  return (
    <section
      data-slot="text-diff"
      aria-label={label}
      {...stylex.props(styles.root)}
    >
      <div {...stylex.props(styles.header)}>
        <span data-copyable="">{label}</span>
        <CopyButton
          material={active === "original" ? original : revised}
          label={
            active === "original" ? labels.copyOriginal : labels.copyRevised
          }
          copiedLabel={labels.copied}
        />
      </div>
      <Tabs value={active} onValueChange={setActive}>
        <Tabs.ListContainer>
          <Tabs.List aria-label={label}>
            {views.map((view) => (
              <Tabs.Tab key={view} value={view}>
                {labels[view]}
                <Tabs.Indicator />
              </Tabs.Tab>
            ))}
          </Tabs.List>
        </Tabs.ListContainer>
        {views.map((view) => (
          <Tabs.Panel key={view} value={view} {...stylex.props(styles.panel)}>
            {view !== "changes" && language ? (
              <CodeFrame bounded>
                <CodeBody label={label} language={language}>
                  {props[view]}
                </CodeBody>
              </CodeFrame>
            ) : (
              <ScrollRegion label={labels[view]} styles={styles.body}>
                {view === "changes" ? (
                  changes
                ) : (
                  <div
                    data-copyable=""
                    dir="auto"
                    {...stylex.props(styles.text)}
                  >
                    {props[view]}
                  </div>
                )}
              </ScrollRegion>
            )}
          </Tabs.Panel>
        ))}
      </Tabs>
    </section>
  );
}
