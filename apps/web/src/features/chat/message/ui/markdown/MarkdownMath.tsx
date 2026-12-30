import type { ComponentPropsWithoutRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { ScrollRegion } from "@flame/ui";
import { prose } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  expression: {
    paddingBlock: `calc(${prose.step} * 2)`,
    ":is(.katex-display) > .katex": { width: "max-content", minWidth: "100%" },
    // The tag must contribute its intrinsic width to the scrollable expression.
    ":is(.katex-display) > .katex > .katex-html > .katex-tag": {
      display: "inline-block",
      position: "static",
      marginInlineStart: `calc(${prose.step} * 4)`,
    },
  },
});

export function MarkdownMath(props: ComponentPropsWithoutRef<"span">) {
  const t = useT();
  return (
    <ScrollRegion
      {...props}
      as="span"
      dir="ltr"
      label={t("message.math.expression")}
      focusMode="overflow"
      data-focus-inset=""
      styles={styles.expression}
    />
  );
}
