import type { ComponentPropsWithoutRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { ScrollRegion } from "@flame/ui";
import { useT } from "@/lib/i18n/index";

const styles = stylex.create({
  expression: { paddingBlock: "calc(var(--prose-space) * 2)" },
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
