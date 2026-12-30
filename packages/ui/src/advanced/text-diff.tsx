import * as stylex from "@stylexjs/stylex";
import { createTwoFilesPatch } from "diff";
import { useMemo, useState, type ReactNode } from "react";
import { CodeBody, CodeFrame } from "./code-block";
import { CopyButton } from "../basic/copy-button";
import { PatchPreview } from "./file-edit";
import { ScrollRegion } from "../basic/scroll-region";
import { ContentTabs } from "../basic/content-tabs";
import { compareWords } from "../basic/inline-diff";
import { space, weight } from "../tokens.stylex";
import { vocab } from "../vocabulary";
import { diffBudget } from "../word-diff";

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
  const [active, setActive] = useState<(typeof views)[number]>("changes");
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
  function panel(view: (typeof views)[number]) {
    if (language) {
      if (view === "changes") return changes;
      return (
        <CodeFrame bounded styles={vocab.previewHeight}>
          <CodeBody label={label} language={language}>
            {props[view]}
          </CodeBody>
        </CodeFrame>
      );
    }
    return (
      <ScrollRegion label={labels[view]} styles={styles.body}>
        {view === "changes" ? (
          changes
        ) : (
          <div data-copyable="" dir="auto" {...stylex.props(styles.text)}>
            {props[view]}
          </div>
        )}
      </ScrollRegion>
    );
  }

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
      <ContentTabs
        label={label}
        value={active}
        onValueChange={setActive}
        items={views.map((view) => ({
          value: view,
          label: labels[view],
          content: panel(view),
        }))}
      />
    </section>
  );
}
