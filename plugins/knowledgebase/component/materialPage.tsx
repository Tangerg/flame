import type { RefObject } from "react";
import { SnapshotStatus, type Translate } from "@flame/component-sdk";
import {
  Briefcase,
  FileText,
  Library,
  Pencil,
  Quote as QuoteIcon,
  Replace,
  Trash,
} from "@flame/icons/react";
import {
  Button,
  EmptyState,
  Icon,
  Notice,
  PageLinks,
  PageStepper,
  PassageReader,
  passageText,
  MoreMenu,
  RecordActions,
  RecordMeta,
  SelectionBar,
  Tooltip,
  type Passage,
} from "@flame/ui";
import type { Opened } from "./address";
import { MAX_QUOTES } from "./draft";
import type { Material, PDFSource } from "./operations";
import { linesText, missingPageLabels, type Quote } from "./passages";
import { CopyLinkItem } from "./copyLinkItem";
import { refusalCode, refusalText } from "./refusals";
import type { Task } from "./tasks";
import type { MaterialReading } from "./useMaterial";

type Place = Extract<Opened, { part: "materials" }>;

function About({
  material: { title, source, project, missingPdfPages = [] },
  onPage,
  page,
  locale,
  t,
}: {
  material: Material;
  onPage(page: number): void;
  page: number;
  locale: string;
  t: Translate;
}) {
  if (source === title && project && missingPdfPages.length === 0) return null;
  return (
    <RecordMeta>
      {source !== title && <span>{source}</span>}
      {!project && <span>{t("materials.shared")}</span>}
      {missingPdfPages.length > 0 && (
        <span>
          {t("material.gapsAt")}{" "}
          <PageLinks
            {...missingPageLabels(title, t)}
            pages={missingPdfPages}
            locale={locale}
            currentPage={page}
            onPageChange={onPage}
          />
        </span>
      )}
    </RecordMeta>
  );
}

export function MaterialPage({
  material,
  opened,
  reading,
  reader,
  citing,
  canCite,
  onTurn,
  onCite,
  onQuote,
  onTask,
  onOriginal,
  linkTo,
  locale,
  t,
}: {
  /** The newest version. */
  material: Material;
  opened: Place;
  reading: MaterialReading;
  reader: RefObject<HTMLDivElement | null>;
  /**
   * What becomes of a passage that is cited here: it starts a conclusion, or it
   * goes into the one that is being written, maybe in the place of another.
   */
  citing: "conclude" | "add" | "replace";
  /** There is room for it in the conclusion. */
  canCite(quote: Quote): boolean;
  onTurn(opened: Place): void;
  onCite(quote: Quote): void;
  onQuote?(quote: Quote): void;
  onTask(task: Task, opener: HTMLElement): void;
  /** Shows a page of the PDF as it was rendered. */
  onOriginal?(source: PDFSource, page: number, opener: HTMLElement): void;
  linkTo?(opened: Opened): string;
  locale: string;
  t: Translate;
}) {
  const { id } = material;
  const newest: Place = { part: "materials", id };
  const { value, pages, document } = reading;
  const { page = 1, revision = material.revision } = opened;
  const goTo = (page: number) =>
    onTurn({ ...newest, revision: opened.revision, page });

  if (refusalCode(reading.error) === "not_found")
    return (
      <EmptyState
        icon={Library}
        title={t("version.gone")}
        action={
          <Button variant="tertiary" size="sm" onClick={() => onTurn(newest)}>
            {t("version.showNewest")}
          </Button>
        }
      />
    );

  const pdf = document?.pdf;
  const text = value?.text ?? "";
  const isNewest = revision === material.revision;
  const about = isNewest ? material : document;
  const passage = value && opened.passage;
  const excerpt = passage && passageText(text, passage);
  const quote = value &&
    excerpt?.trim() && {
      documentId: id,
      revision,
      page,
      ...passage!,
      title: value.document.title,
      excerpt,
    };

  // A passage is one of this version, whichever will be the newest by then.
  const choose = (next: Passage | undefined) =>
    onTurn({
      ...newest,
      revision: next || !isNewest ? revision : undefined,
      page,
      passage: next,
    });
  const correct = (opener: HTMLElement) =>
    onTask({ kind: "correct", material, page, text }, opener);
  const showOriginal =
    pdf &&
    pages !== undefined &&
    page <= pages &&
    onOriginal &&
    ((opener: HTMLElement) => onOriginal(pdf, page, opener));

  return (
    <>
      <RecordActions>
        <PageStepper
          page={page}
          pages={pages ?? 1}
          onPageChange={goTo}
          labels={{
            page: t("page"),
            previous: t("common.previousPage"),
            next: t("common.nextPage"),
          }}
        />
        {(isNewest || showOriginal || (linkTo && value)) && (
          <MoreMenu label={t("more")}>
            {showOriginal && (
              <MoreMenu.Item
                icon={FileText}
                label={t("page.original")}
                onAfterClose={showOriginal}
              />
            )}
            {pdf && isNewest && value && (
              <MoreMenu.Item
                icon={Pencil}
                label={t("page.correct")}
                onAfterClose={correct}
              />
            )}
            {linkTo && value && (
              <CopyLinkItem
                link={linkTo({ ...newest, revision, page, passage })}
                t={t}
              />
            )}
            {isNewest && (
              <>
                <MoreMenu.Item
                  icon={Replace}
                  label={t("replace")}
                  onAfterClose={(opener) =>
                    onTask({ kind: "replace", material }, opener)
                  }
                />
                {material.project && !material.pdf && (
                  <MoreMenu.Item
                    icon={Briefcase}
                    label={t("move")}
                    onAfterClose={(opener) =>
                      onTask({ kind: "move", material }, opener)
                    }
                  />
                )}
                <MoreMenu.Item
                  icon={Trash}
                  label={t("common.delete")}
                  variant="danger"
                  onAfterClose={(opener) =>
                    onTask({ kind: "delete", material }, opener)
                  }
                />
              </>
            )}
          </MoreMenu>
        )}
      </RecordActions>
      {!isNewest && (
        <Notice
          status="warning"
          action={{
            label: t("version.showNewest"),
            onClick: () => onTurn({ ...newest, page }),
          }}
        >
          {t("version.old")}
        </Notice>
      )}
      {about && (
        <About
          material={about}
          page={page}
          locale={locale}
          onPage={goTo}
          t={t}
        />
      )}
      <SnapshotStatus
        snapshot={reading}
        failed={
          material.pdf || page > 1
            ? t("page.failed", { page })
            : t("material.failed")
        }
        explain={refusalText}
        t={t}
      />
      {value &&
        (text.trim() ? (
          <PassageReader
            key={`${revision} ${page}`}
            ref={reader}
            label={value.document.title}
            text={text}
            passage={passage}
            onPassageChange={choose}
            nameOf={(passage) => linesText(passage, t)}
          />
        ) : (
          <EmptyState
            icon={FileText}
            title={t("page.blank")}
            sub={pdf && t("page.blankHint")}
            action={
              pdf &&
              isNewest && (
                <>
                  {showOriginal && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={(event) => showOriginal(event.currentTarget)}
                    >
                      {t("page.original")}
                    </Button>
                  )}
                  <Button
                    variant="tertiary"
                    size="sm"
                    onClick={(event) => correct(event.currentTarget)}
                  >
                    {t("page.write")}
                  </Button>
                </>
              )
            }
          />
        ))}
      {quote && (
        <SelectionBar
          label={linesText(quote, t)}
          clearLabel={t("passage.clear")}
          onClear={() => choose(undefined)}
        >
          {isNewest && (
            <Tooltip disabled={canCite(quote)}>
              <Button
                variant="tertiary"
                size="sm"
                disabled={!canCite(quote)}
                focusableWhenDisabled
                onClick={() => onCite(quote)}
              >
                {t(`passage.${citing}`)}
              </Button>
              <Tooltip.Content>
                {t("passage.full", { count: MAX_QUOTES })}
              </Tooltip.Content>
            </Tooltip>
          )}
          {onQuote && (
            <Button variant="ghost" size="sm" onClick={() => onQuote(quote)}>
              <Icon glyph={QuoteIcon} size="sm" /> {t("quote")}
            </Button>
          )}
        </SelectionBar>
      )}
    </>
  );
}
