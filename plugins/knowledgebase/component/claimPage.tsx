import {
  contributionTopic,
  SnapshotStatus,
  useRuntimeSnapshot,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { Link, Lightbulb, Quote as QuoteIcon } from "@flame/icons/react";
import {
  CopyMenu,
  Button,
  EmptyState,
  formatMoment,
  Notice,
  PanelSection,
  MoreMenu,
  RecordActions,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordTitle,
  Tooltip,
} from "@flame/ui";
import type { Opened } from "./address";
import { EvidenceRow } from "./evidenceRow";
import { revisionOf, type Draft } from "./draft";
import type { Claim, ClaimText, Material, Operations } from "./operations";
import { evidencePlace, findAgain, quotesOf } from "./passages";
import { refusalCode, refusalText } from "./refusals";

export function ClaimPage({
  context,
  operations,
  project,
  id,
  revision,
  head,
  materials,
  isDrafting,
  isAccepting,
  onRevise,
  onAccept,
  onNewest,
  onOpen,
  onQuote,
  linkTo,
  locale,
  t,
}: {
  context: WorkbenchContext;
  operations: Operations;
  project: string;
  id: string;
  /** Absent for whichever version is the newest one. */
  revision: number | undefined;
  /** The newest version. */
  head: Claim | undefined;
  materials: readonly Material[];
  /** Another conclusion is being written. */
  isDrafting: boolean;
  /** No other command can be sent yet. */
  isAccepting: boolean;
  onRevise(revision: Draft): void;
  /** Accepts it again as it is. */
  onAccept(revision: Draft): void;
  onNewest(): void;
  onOpen(opened: Opened): void;
  onQuote?(claim: ClaimText): void;
  linkTo?(opened: Opened): string;
  locale: string;
  t: Translate;
}) {
  const reading = useRuntimeSnapshot(
    context,
    // A change of a material also changes what a conclusion is worth.
    [contributionTopic(context)],
    async (signal) => {
      const claim = await operations.ask(
        "claim",
        { project, id, revision },
        signal,
      );
      const quotes = await Promise.all(
        quotesOf(claim).map((quote) =>
          quote.state === "changed"
            ? findAgain(operations, project, quote, signal).catch(() => quote)
            : quote,
        ),
      );
      return { claim, quotes };
    },
    { subject: String(revision) },
  );
  const { claim, quotes = [] } = reading.value ?? {};
  if (refusalCode(reading.error) === "not_found") {
    return <EmptyState icon={Lightbulb} title={t("claim.gone")} />;
  }
  const isNewest = !head || claim?.revision === head.revision;
  return (
    <>
      <SnapshotStatus
        snapshot={reading}
        failed={t("claim.failed")}
        explain={refusalText}
        t={t}
      />
      {claim && (
        <>
          <RecordActions>
            {isNewest && (
              <Tooltip disabled={!isDrafting}>
                <Button
                  variant="tertiary"
                  size="sm"
                  disabled={isDrafting}
                  focusableWhenDisabled
                  onClick={() => onRevise(revisionOf(claim, quotes))}
                >
                  {t("claim.revise")}
                </Button>
                <Tooltip.Content>{t("claim.revise.held")}</Tooltip.Content>
              </Tooltip>
            )}
            <MoreMenu label={t("more")}>
              {onQuote && claim.statement && (
                <MoreMenu.Item
                  icon={QuoteIcon}
                  label={t("quote")}
                  onClick={() => onQuote(claim)}
                />
              )}
              {linkTo && (
                <CopyMenu.Item
                  icon={Link}
                  label={t("link.copy")}
                  material={linkTo({
                    part: "claims",
                    id,
                    revision: claim.revision,
                  })}
                />
              )}
            </MoreMenu>
          </RecordActions>
          {!isNewest ? (
            <Notice
              status="warning"
              action={{ label: t("version.showNewest"), onClick: onNewest }}
            >
              {t("version.old")}
            </Notice>
          ) : (
            claim.state !== "current" &&
            (claim.state === "recheck" &&
            quotes.every(({ state }) => state !== "changed") ? (
              <Notice
                status="warning"
                action={{
                  label: t("claim.renew"),
                  onClick: () => onAccept(revisionOf(claim, quotes)),
                  disabled: isAccepting,
                }}
              >
                {t("claim.moved.hint")}
              </Notice>
            ) : (
              <Notice status="warning">{t(`claim.${claim.state}.hint`)}</Notice>
            ))
          )}
          {claim.statement && (
            <div>
              <RecordTitle>{claim.statement}</RecordTitle>
              <RecordMeta>
                {t("claim.accepted", {
                  date: formatMoment(locale, claim.acceptedAt),
                })}
              </RecordMeta>
            </div>
          )}
          {claim.reason && (
            <PanelSection title={t("claim.reason")}>
              <RecordBody>{claim.reason}</RecordBody>
            </PanelSection>
          )}
          {quotes.length > 0 && (
            <PanelSection title={t("claim.evidence")}>
              <RecordGroup variant="list">
                {quotes.map((quote) => (
                  <EvidenceRow
                    key={JSON.stringify(quote)}
                    quote={quote}
                    material={materials.find(
                      ({ id }) => id === quote.documentId,
                    )}
                    onOpen={() => onOpen(evidencePlace(quote))}
                    t={t}
                  />
                ))}
              </RecordGroup>
            </PanelSection>
          )}
        </>
      )}
    </>
  );
}
