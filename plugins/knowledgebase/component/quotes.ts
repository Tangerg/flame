import type { ComposerReference } from "@flame/component-sdk";
import type { Citation, ClaimText, Work } from "./operations";
import type { Quote } from "./passages";

// The agent reads these texts, so they stay in English and name exact versions.

function sourceOf({
  documentId,
  revision,
  page,
  firstLine,
  lastLine,
  firstColumn,
  lastColumn,
}: Citation) {
  const lines =
    firstLine === lastLine
      ? `line ${firstLine}`
      : `lines ${firstLine}–${lastLine}`;
  const columns =
    firstColumn === undefined
      ? ""
      : `, characters ${firstColumn}–${lastColumn}`;
  return `knowledge base document ${documentId} at revision ${revision}, page ${page}, ${lines}${columns}`;
}

const cited = ({ title, excerpt, ...citation }: Quote) =>
  `“${title}”, ${sourceOf(citation)}:\n${excerpt}`;

export const passageQuote = (
  quote: Quote,
  label: string,
): ComposerReference => ({ label, text: cited(quote) });

export const claimQuote = ({
  id,
  revision,
  statement = "",
  reason,
  evidence,
}: ClaimText): ComposerReference => ({
  label: statement.replaceAll(/\s+/g, " "),
  text: [
    `Accepted research claim ${id} at revision ${revision}: ${statement}`,
    `Reason: ${reason}`,
    ...evidence.map((item) => `Evidence: ${cited(item)}`),
  ].join("\n"),
});

export const workQuote = ({
  id,
  revision,
  title,
}: Work): ComposerReference => ({
  label: title,
  text: `Accepted research work ${id} at revision ${revision}: “${title}”. Read this research work before you continue from it.`,
});
