import { useId } from "react";
import { type Translate } from "@flame/component-sdk";
import {
  Button,
  Disclosure,
  RecordBody,
  RecordGroup,
  RecordHeading,
} from "@flame/ui";
import type { MethodOutputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";
import {
  citationTarget,
  researchTarget,
  type Citation,
} from "./researchTarget";

export type QuoteSource = NonNullable<
  MethodOutputs["flame.knowledgebase/compare-quotes.v2"]["rows"][number]["evidence"]
>;

export function citationPosition(citation: Citation): string {
  const first = String(citation.firstLine);
  const last = String(citation.lastLine);
  const lines = first === last ? first : `${first}–${last}`;
  const columns =
    citation.firstColumn === undefined
      ? ""
      : ` · ${String(citation.firstColumn)}–${String(citation.lastColumn)}`;
  return `${String(citation.page)}:${lines}${columns}`;
}

function QuoteEvidence({
  evidence,
  title,
  open,
  t,
}: {
  evidence: QuoteSource;
  title: string;
  open?: (opener: HTMLButtonElement) => void;
  t: Translate;
}) {
  const titleId = useId();
  return (
    <RecordGroup>
      <RecordHeading
        title={
          <span id={titleId}>
            {title} · <bdi>{evidence.title}</bdi>
          </span>
        }
        description={
          <>
            {t("quoteEvidenceRevision", {
              revision: String(evidence.revision),
            })}{" "}
            · <bdi>{citationPosition(evidence)}</bdi>
          </>
        }
      />
      {evidence.excerpt && (
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("quoteEvidenceExcerpt")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <RecordBody as="blockquote">{evidence.excerpt}</RecordBody>
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      )}
      {open && (
        <div>
          <Button
            variant="ghost"
            size="sm"
            aria-describedby={titleId}
            onClick={(event) => open(event.currentTarget)}
          >
            {t("quoteEvidenceOpen")}
          </Button>
        </div>
      )}
    </RecordGroup>
  );
}

export function QuoteSources({
  project,
  price,
  terms,
  t,
  open,
}: {
  project: string;
  price?: QuoteSource;
  terms?: QuoteSource;
  t: Translate;
  open?: (target: string, opener: HTMLButtonElement) => void;
}) {
  return (
    [
      ["quotePriceSource", price],
      ["quoteTermsSource", terms],
    ] as const
  ).map(([role, evidence]) => {
    if (!evidence) return null;
    const target = researchTarget(citationTarget(project, evidence));
    return (
      <QuoteEvidence
        key={`${role}:${target}`}
        evidence={evidence}
        title={t(role)}
        t={t}
        open={open && ((opener) => open(target, opener))}
      />
    );
  });
}
