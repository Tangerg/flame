import * as stylex from "@stylexjs/stylex";
import { createTwoFilesPatch } from "diff";
import { useMemo, useState, type ReactNode } from "react";
import { diffBudget, wordDiff } from "./word-diff";
import { CodeBody, CodeFrame } from "./code-block";
import { CopyButton } from "./copy-button";
import { PatchPreview } from "./file-edit";
import { ScrollRegion } from "./scroll-region";
import { Tabs } from "./tabs";
import { color, space, surface, weight } from "./tokens.stylex";
import { vocab } from "./vocabulary";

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
  values: {
    display: "inline-flex",
    maxWidth: "100%",
    flexWrap: "wrap",
    alignItems: "baseline",
    verticalAlign: "baseline",
    columnGap: space.s1_5,
  },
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

function compareWords(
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

export function InlineDiff({
  original,
  revised,
  locale = globalThis.document?.documentElement.lang || undefined,
}: InlineDiffProps) {
  const words = useMemo(
    () => compareWords({ original, revised, locale }, true),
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
      diffBudget,
    );
    return patch ? (
      <PatchPreview omitSingleHeading files={[{ path: label, patch }]} />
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
            {language ? (
              view === "changes" ? (
                changes
              ) : (
                <CodeFrame bounded styles={vocab.previewHeight}>
                  <CodeBody label={label} language={language}>
                    {props[view]}
                  </CodeBody>
                </CodeFrame>
              )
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
