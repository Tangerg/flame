import type { ReactNode } from "react";
import type { Remedy, Translate } from "@flame/component-sdk";
import { Library } from "@flame/icons/react";
import {
  EmptyState,
  Metadata,
  PageLinks,
  PanelSection,
  RecordButton,
  RecordExcerpt,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  SkeletonList,
} from "@flame/ui";
import { recordKey, type Opened } from "./address";
import { NoMatch } from "./noMatch";
import type { Match } from "./operations";
import { foundAt, missingPageLabels, placeText } from "./passages";
import { contains } from "./search";
import { SearchFailure } from "./searchFailure";
import type { Contents } from "./useContents";
import type { ListedMaterial } from "./useLists";
import type { Reindexing } from "./useReindex";

type Open = (opened: Opened, row: HTMLElement) => void;

function MaterialRow({
  material: { id, title, displayTitle, source, missingPdfPages },
  locale,
  onOpen,
  t,
}: {
  material: ListedMaterial;
  locale: string;
  onOpen: Open;
  t: Translate;
}) {
  return (
    <RecordButton
      recordId={recordKey("materials", id)}
      onClick={({ currentTarget }) =>
        onOpen({ part: "materials", id }, currentTarget)
      }
      controls={
        !!missingPdfPages?.length && (
          <PageLinks
            {...missingPageLabels(displayTitle, t)}
            pages={missingPdfPages}
            locale={locale}
            onPageChange={(page, opener) =>
              onOpen({ part: "materials", id, page }, opener)
            }
          />
        )
      }
    >
      <RecordSummary
        title={displayTitle}
        description={source !== title && source}
        status={
          missingPdfPages && (
            <RecordMeta tone="warning">
              {t("material.gaps", { count: missingPdfPages.length })}
            </RecordMeta>
          )
        }
      />
    </RecordButton>
  );
}

function MatchRow({
  match,
  search,
  onOpen,
  t,
}: {
  match: Match;
  search: string;
  onOpen: Open;
  t: Translate;
}) {
  const { document, text } = match;
  const { page, passage } = foundAt(match);
  return (
    <RecordButton
      onClick={({ currentTarget }) =>
        onOpen(
          {
            part: "materials",
            id: document.id,
            revision: document.revision,
            page,
            passage,
          },
          currentTarget,
        )
      }
    >
      <RecordSummary
        title={document.title}
        status={
          <RecordMeta>
            {placeText({ page, ...passage }, document.pdf !== undefined, t)}
          </RecordMeta>
        }
        description={<RecordExcerpt query={search}>{text}</RecordExcerpt>}
      />
    </RecordButton>
  );
}

/** What the materials say about the words that are searched for. */
function FoundInContents({
  search,
  contents,
  remedy,
  reindexing,
  onOpen,
  t,
}: {
  search: string;
  contents: Contents;
  remedy: Remedy;
  reindexing: Reindexing;
  onOpen: Open;
  t: Translate;
}) {
  const { matches, error } = contents;
  if (contents.query !== search) {
    return (
      <RecordGroup variant="list">
        <RecordButton onClick={() => void contents.search(search)}>
          <RecordSummary
            title={t("contents.search", { words: search })}
            description={t("contents.searchHint")}
          />
        </RecordButton>
      </RecordGroup>
    );
  }
  return (
    <PanelSection title={t("contents")}>
      {error !== undefined ? (
        <SearchFailure
          error={error}
          remedy={remedy}
          reindexing={reindexing}
          onRetry={() => void contents.search(search)}
          t={t}
        />
      ) : !matches ? (
        <SkeletonList label={t("contents.searching")} />
      ) : matches.length > 0 ? (
        <RecordGroup variant="list">
          {matches.map((match) => (
            <MatchRow
              key={`${match.document.id} ${match.chunk}`}
              match={match}
              search={search}
              onOpen={onOpen}
              t={t}
            />
          ))}
        </RecordGroup>
      ) : (
        <Metadata role="status">{t("contents.none")}</Metadata>
      )}
    </PanelSection>
  );
}

export function MaterialList({
  materials,
  locale,
  search,
  contents,
  remedy,
  reindexing,
  addButton,
  onOpen,
  onClear,
  t,
}: {
  materials: readonly ListedMaterial[];
  locale: string;
  search: string;
  contents: Contents;
  remedy: Remedy;
  reindexing: Reindexing;
  addButton: ReactNode;
  onOpen: Open;
  onClear(): void;
  t: Translate;
}) {
  if (materials.length === 0) {
    return (
      <EmptyState
        icon={Library}
        title={t("materials.none")}
        sub={t("materials.noneHint")}
        action={addButton}
      />
    );
  }
  const shown = materials.filter(({ displayTitle, source }) =>
    contains(`${displayTitle} ${source}`, search),
  );
  const { own = [], shared = [] } = Object.groupBy(shown, ({ project }) =>
    project ? "own" : "shared",
  );
  const rows = (listed: readonly ListedMaterial[]) => (
    <RecordGroup variant="list">
      {listed.map((material) => (
        <MaterialRow
          key={material.id}
          locale={locale}
          material={material}
          onOpen={onOpen}
          t={t}
        />
      ))}
    </RecordGroup>
  );
  const found = contents.query === search ? contents.matches : undefined;
  if (search && shown.length === 0 && found?.length === 0) {
    return (
      <NoMatch
        icon={Library}
        title={t("materials.nothing")}
        onClear={onClear}
        t={t}
      />
    );
  }
  return (
    <>
      {search && (
        <FoundInContents
          search={search}
          contents={contents}
          remedy={remedy}
          reindexing={reindexing}
          onOpen={onOpen}
          t={t}
        />
      )}
      {own.length > 0 &&
        (found ? (
          <PanelSection title={t("materials.titled")}>{rows(own)}</PanelSection>
        ) : (
          rows(own)
        ))}
      {shared.length > 0 && (
        <PanelSection title={t("materials.shared")}>
          {rows(shared)}
        </PanelSection>
      )}
      {shown.length === 0 && !found && (
        <NoMatch
          icon={Library}
          title={t("materials.noMatch")}
          onClear={onClear}
          t={t}
        />
      )}
    </>
  );
}
