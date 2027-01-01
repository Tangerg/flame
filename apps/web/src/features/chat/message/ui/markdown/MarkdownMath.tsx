import { useRef } from "react";
import katex from "katex";
import * as stylex from "@stylexjs/stylex";
import { InlineCode, ScrollRegion } from "@flame/ui";
import { prose } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { useFadeIn } from "@/ui/atoms/stream-text";
import { CodeArtifact } from "@/ui/atoms/index";

const styles = stylex.create({
  expression: {
    marginBlock: `calc(${prose.step} * 4)`,
    paddingBlock: `calc(${prose.step} * 2)`,
    ":is(*) .katex-display": { margin: 0 },
    ":is(*) .katex-display > .katex": { width: "max-content", minWidth: "100%" },
    // The tag must contribute its intrinsic width to the scrollable expression.
    ":is(*) .katex-display > .katex > .katex-html > .katex-tag": {
      display: "inline-block",
      position: "static",
      marginInlineStart: `calc(${prose.step} * 4)`,
    },
  },
});

const UNREADABLE = '<span class="katex-error"';

/** The markup of a formula, and none for what cannot be read as one. */
function draw(source: string, displayMode: boolean): string | undefined {
  try {
    const markup = katex.renderToString(source, {
      displayMode,
      strict: false,
      throwOnError: false,
      errorColor: "inherit",
    });
    return markup.startsWith(UNREADABLE) ? undefined : markup;
  } catch {
    return undefined;
  }
}

interface FormulaProps {
  source: string;
  /** When it came, while it is still coming in. */
  born?: number;
}

function Drawing({ markup, born }: { markup: string; born?: number }) {
  const ref = useRef<HTMLSpanElement>(null);
  useFadeIn(ref, born);
  return <span ref={ref} dangerouslySetInnerHTML={{ __html: markup }} />;
}

/** A formula among words. */
export function InlineFormula({ source, born }: FormulaProps) {
  const markup = draw(source, false);
  if (markup === undefined) return <InlineCode>{source}</InlineCode>;
  return <Drawing markup={markup} born={born} />;
}

/** A formula on lines of its own. */
export function BlockFormula({ source, born }: FormulaProps) {
  const t = useT();
  const markup = draw(source, true);
  if (markup === undefined) return <CodeArtifact lang="latex" code={source} />;
  return (
    <ScrollRegion
      dir="ltr"
      label={t("message.math.expression")}
      focusMode="overflow"
      data-focus-inset=""
      {...stylex.props(styles.expression)}
    >
      <Drawing markup={markup} born={born} />
    </ScrollRegion>
  );
}
