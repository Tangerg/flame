import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { Library } from "@flame/icons/react";
import {
  EmptyState,
  Metadata,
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
import type { Match, Material } from "./operations";
import { foundAt, placeText } from "./passages";
import { contains } from "./search";
import { SearchFailure } from "./searchFailure";
import type { Contents } from "./useContents";
import type { Reindexing } from "./useReindex";

type Open = (opened: Opened, row: HTMLElement) => void;

function MaterialRow({
  material: { id, title, source, missingPdfPages },
  onOpen,
  t,
}: {
  material: Material;
  onOpen: Open;
  t: Translate;
}) {
  return (
    <RecordButton
      recordId={recordKey("materials", id)}
      onClick={({ currentTarget }) =>
        onOpen({ part: "materials", id }, currentTarget)
      }
    >
      <RecordSummary
        title={title}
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
  onOpen,
  t,
}: {
  match: Match;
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
        description={<RecordExcerpt>{text.trim()}</RecordExcerpt>}
      />
    </RecordButton>
  );
}

/** What the materials say about the words that are searched for. */
function FoundInContents({
  search,
  contents,
  reindexing,
  onOpen,
  t,
}: {
  search: string;
  contents: Contents;
  reindexing: Reindexing;
  onOpen: Open;
  t: Translate;
}) {
  const { matches, error } = contents;
  if (contents.query !== search)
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
  return (
    <PanelSection title={t("contents")}>
      {error !== undefined ? (
        <SearchFailure
          error={error}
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
  search,
  contents,
  reindexing,
  addButton,
  onOpen,
  onClear,
  t,
}: {
  materials: readonly Material[];
  search: string;
  contents: Contents;
  reindexing: Reindexing;
  addButton: ReactNode;
  onOpen: Open;
  onClear(): void;
  t: Translate;
}) {
  if (materials.length === 0)
    return (
      <EmptyState
        icon={Library}
        title={t("materials.none")}
        sub={t("materials.noneHint")}
        action={addButton}
      />
    );
  const shown = materials.filter(({ title, source }) =>
    contains(`${title} ${source}`, search),
  );
  const { own = [], shared = [] } = Object.groupBy(shown, ({ project }) =>
    project ? "own" : "shared",
  );
  const rows = (listed: readonly Material[]) => (
    <RecordGroup variant="list">
      {listed.map((material) => (
        <MaterialRow
          key={material.id}
          material={material}
          onOpen={onOpen}
          t={t}
        />
      ))}
    </RecordGroup>
  );
  const found = contents.query === search ? contents.matches : undefined;
  if (search && shown.length === 0 && found?.length === 0)
    return (
      <NoMatch
        icon={Library}
        title={t("materials.nothing")}
        onClear={onClear}
        t={t}
      />
    );
  return (
    <>
      {search && (
        <FoundInContents
          search={search}
          contents={contents}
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
