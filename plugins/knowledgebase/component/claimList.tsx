import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { Lightbulb } from "@flame/icons/react";
import {
  EmptyState,
  PanelSection,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordSummary,
} from "@flame/ui";
import { recordKey, type Opened } from "./address";
import type { Draft } from "./draft";
import { NoMatch } from "./noMatch";
import type { Claim } from "./operations";
import { contains } from "./search";

function ClaimRow({
  claim: { id, statement, state },
  search,
  onOpen,
  t,
}: {
  claim: Claim;
  search: string;
  onOpen(opened: Opened, row: HTMLElement): void;
  t: Translate;
}) {
  return (
    <RecordButton
      recordId={recordKey("claims", id)}
      onClick={({ currentTarget }) =>
        onOpen({ part: "claims", id }, currentTarget)
      }
    >
      <RecordSummary
        title={
          statement ? (
            <RecordExcerpt query={search}>{statement}</RecordExcerpt>
          ) : (
            t("claim.withheld")
          )
        }
        description={
          state !== "current" && (
            <RecordMeta tone="warning">{t(`claim.${state}`)}</RecordMeta>
          )
        }
      />
    </RecordButton>
  );
}

export function ClaimList({
  claims,
  draft,
  search,
  addButton,
  onOpen,
  onDraft,
  onClear,
  t,
}: {
  claims: readonly Claim[];
  draft: Draft | undefined;
  search: string;
  addButton: ReactNode;
  onOpen(opened: Opened, row: HTMLElement): void;
  onDraft(row: HTMLElement): void;
  onClear(): void;
  t: Translate;
}) {
  if (claims.length === 0 && !draft) {
    return (
      <EmptyState
        icon={Lightbulb}
        title={t("claims.none")}
        sub={t("claims.noneHint")}
        action={addButton}
      />
    );
  }
  const shown = claims.filter(({ statement = "" }) =>
    contains(statement, search),
  );
  const { current = [], attention = [] } = Object.groupBy(shown, ({ state }) =>
    state === "current" ? "current" : "attention",
  );
  const rows = (listed: readonly Claim[]) => (
    <RecordGroup variant="list">
      {listed.map((claim) => (
        <ClaimRow
          key={claim.id}
          claim={claim}
          search={search}
          onOpen={onOpen}
          t={t}
        />
      ))}
    </RecordGroup>
  );
  return (
    <>
      {draft && !search && (
        <RecordGroup variant="list">
          <RecordButton
            recordId="draft"
            onClick={({ currentTarget }) => onDraft(currentTarget)}
          >
            <RecordSummary
              title={
                draft.statement.trim() ? (
                  <RecordExcerpt>{draft.statement}</RecordExcerpt>
                ) : (
                  t("draft.untitled")
                )
              }
              description={t("draft.quotes", { count: draft.quotes.length })}
              status={<RecordMeta>{t("draft")}</RecordMeta>}
            />
          </RecordButton>
        </RecordGroup>
      )}
      {attention.length > 0 && (
        <PanelSection title={t("attention")}>{rows(attention)}</PanelSection>
      )}
      {current.length > 0 &&
        (attention.length > 0 ? (
          <PanelSection title={t("claims.current")}>
            {rows(current)}
          </PanelSection>
        ) : (
          rows(current)
        ))}
      {search && shown.length === 0 && (
        <NoMatch
          icon={Lightbulb}
          title={t("claims.noMatch")}
          onClear={onClear}
          t={t}
        />
      )}
    </>
  );
}
