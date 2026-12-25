import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { Quote } from "@flame/icons/react";
import { Icon, ListRow, Tooltip, vocab } from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import * as stylex from "@stylexjs/stylex";

// Installed component bundles use host UI styles without StyleX compilation.
const ROW = { rowGap: space.s1 };
const HEAD = {
  display: "flex",
  justifyContent: "space-between",
  gap: layout.contentGap,
};

/** A record that can be handed to the agent from the end of its first line. */
export function QuotableRow({
  head,
  onQuote,
  children,
  t,
}: {
  head: ReactNode;
  onQuote: (() => void) | undefined;
  children: ReactNode;
  t: Translate;
}) {
  return (
    <ListRow style={ROW}>
      <div style={HEAD}>
        {head}
        {onQuote && (
          <span {...stylex.props(vocab.firstLine)}>
            <Tooltip.Button
              aria-label={t("quote")}
              variant="ghost"
              size="sm"
              isIconOnly
              onClick={onQuote}
            >
              <Icon glyph={Quote} />
            </Tooltip.Button>
          </span>
        )}
      </div>
      {children}
    </ListRow>
  );
}
