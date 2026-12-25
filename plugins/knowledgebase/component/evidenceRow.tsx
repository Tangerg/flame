import type { ReactNode } from "react";
import * as stylex from "@stylexjs/stylex";
import type { Translate } from "@flame/component-sdk";
import { Link, ListRow, RecordBody, RecordMeta, vocab } from "@flame/ui";
import { layout, space } from "@flame/ui/tokens.stylex";
import type { Material } from "./operations";
import { placeText, type Quote } from "./passages";
import { SourceWords } from "./sourceWords";

// Installed component bundles use host UI styles without StyleX compilation.
const ROW = { rowGap: space.s2 };
const FOOT = {
  display: "flex",
  flexWrap: "wrap",
  alignItems: "center",
  justifyContent: "space-between",
  gap: layout.controlGap,
} as const;

/** The words a conclusion rests on. Their source leads to where they stand. */
export function EvidenceRow({
  quote,
  material,
  onOpen,
  actions,
  t,
}: {
  quote: Quote;
  /** The newest version of what is quoted, if the project still has it. */
  material: Material | undefined;
  onOpen(): void;
  actions?: ReactNode;
  t: Translate;
}) {
  return (
    <ListRow style={ROW}>
      <RecordBody as="blockquote">
        <SourceWords>{quote.excerpt}</SourceWords>
      </RecordBody>
      <div style={FOOT}>
        <RecordMeta>
          <Link render={<button type="button" />} onClick={onOpen}>
            {quote.title}
          </Link>
          <span>{placeText(quote, material?.pdf !== undefined, t)}</span>
          {material ? (
            quote.state && (
              <RecordMeta
                tone={quote.state === "changed" ? "warning" : undefined}
              >
                {t(`evidence.${quote.state}`)}
              </RecordMeta>
            )
          ) : (
            <RecordMeta tone="warning">{t("material.gone")}</RecordMeta>
          )}
        </RecordMeta>
        {actions && <div {...stylex.props(vocab.line)}>{actions}</div>}
      </div>
    </ListRow>
  );
}
