import { ASSET_MIME } from "../contracts/media";
import { useCallback, useRef, useState } from "react";
import { imageLabels, failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Checkbox,
  PageOverview,
  PageStepper,
  pageRanges,
  Notice,
  bequeathFocus,
  Disclosure,
  AsyncImage,
  useAsyncImage,
  Facts,
  CommentForm,
  FormField,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordDisclosure,
  SegmentedControl,
  Toolbar,
  imageSizeFromBytes,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { FIELD_LIMITS } from "../contracts/limits";
import type { ReviewHeader } from "./assessments";
import { reviewKey, type ReviewDraft } from "./annotationDrafts";
import type { RenderReport } from "../contracts/evidence";
import type { Asset, Assessment, DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";
import { downloadAsset } from "./transfer";
import { Findings } from "./findings";
import { Source } from "./provenance";

export type EvidenceState = Pick<
  DeliverablesState,
  | "blocked"
  | "context"
  | "run"
  | "selectRevision"
  | "operations"
  | "signal"
  | "reviews"
>;

function ReviewForm({
  value,
  locale,
  blocked,
  next,
  onNext,
  onEdit,
  onSave,
  t,
}: {
  value: ReviewDraft;
  locale: string;
  blocked: boolean;
  next?: number;
  onNext(page: number): void;
  onEdit(value: ReviewDraft): void;
  onSave(notes: string): void;
  t: Translate;
}) {
  const max = FIELD_LIMITS.reviewNotes;
  return (
    <CommentForm
      labels={{
        field: t("review.notes"),
        actions: t("review.actions"),
        submit: t("review.submit"),
      }}
      value={value.notes}
      rows={3}
      limit={{ max, message: t("review.tooLong", { max }) }}
      auxiliaryAction={<Metadata>{t("review.help")}</Metadata>}
      submitDisabled={blocked || !value.pages.length}
      onValueChange={(notes) => onEdit({ ...value, notes })}
      onSubmit={onSave}
    >
      <Toolbar
        label={t("review.pages")}
        actions={
          next && (
            <Button
              type="button"
              ref={bequeathFocus}
              variant="ghost"
              size="sm"
              onClick={() => onNext(next)}
            >
              {t("review.next", { page: next })}
            </Button>
          )
        }
      >
        <RecordBody>
          {value.pages.length
            ? t("review.selected", { pages: pageRanges(value.pages, locale) })
            : t("review.pick")}
        </RecordBody>
      </Toolbar>
      <FormField label={t("review.verdict")}>
        <SegmentedControl
          value={value.verdict}
          onValueChange={(verdict) => onEdit({ ...value, verdict })}
          options={[
            {
              value: "changes_requested",
              label: t("review.changes_requested"),
            },
            { value: "accepted", label: t("review.accepted") },
          ]}
        />
      </FormField>
    </CommentForm>
  );
}

export function RenderedPages({
  state,
  document,
  assessment,
  reviews,
  report,
  locale,
  requested,
  onPageChange,
  t,
}: {
  state: EvidenceState;
  document: DocumentRead;
  assessment: Assessment;
  reviews: ReviewHeader[];
  report: RenderReport;
  locale: string;
  requested?: number;
  onPageChange(page: number): void;
  t: Translate;
}) {
  const id = document.document.id;
  const revision = document.revision.id;
  const renderId = assessment.id;
  const entry = state.reviews.get(reviewKey(id, revision, renderId));
  const { draft } = entry;
  const controls = useRef<HTMLElement>(null);
  const [open, setOpen] = useState(!!draft);
  const count = report.pages.length;
  const [initial] = useState(draft?.page ?? 1);
  const wanted = requested ?? initial;
  const page = wanted <= count ? wanted : 1;
  const selected = report.pages[page - 1];
  const asset = assessment.assets.find(
    (entry) => entry.id === selected?.assetId,
  );
  const valid =
    selected &&
    asset &&
    asset.mime === ASSET_MIME.png &&
    asset.sha256 === selected.sha256;
  const { operations } = state;
  const load = useCallback(
    async (asset: Asset, signal: AbortSignal) => {
      const bytes = await downloadAsset(
        (input, owned) => operations.query(METHODS.download, input, owned),
        asset,
        signal,
      );
      return {
        blob: new Blob([bytes], { type: ASSET_MIME.png }),
        ...imageSizeFromBytes(bytes),
      };
    },
    [operations],
  );
  const image = useAsyncImage(valid ? asset : undefined, load, state.signal);
  const reviewed = new Set(
    reviews.flatMap(({ review }) =>
      review.renderId === renderId && review.reviewer.origin === "human"
        ? review.pages.map(Number)
        : [],
    ),
  );
  const value: ReviewDraft = {
    page,
    pages: draft?.pages ?? [],
    verdict: draft?.verdict ?? "changes_requested",
    notes: draft?.notes ?? "",
  };
  const included = new Set(value.pages);
  const unreviewed = report.pages.filter(
    ({ number }) =>
      number !== page && !reviewed.has(number) && !included.has(number),
  );
  const next = unreviewed.find((entry) => entry.number > page) ?? unreviewed[0];
  const hasRenderErrors = report.checks.some(
    ({ severity }) => severity === "error",
  );
  const edit = (next: ReviewDraft) =>
    entry.edit(
      next.pages.length || next.notes || next.verdict !== "changes_requested"
        ? next
        : undefined,
    );
  const turn = (number: number) => {
    if (number === page) return;
    if (draft && !draft.pending) edit({ ...value, page: number });
    onPageChange(number);
  };
  const reveal = (number: number) => {
    turn(number);
    controls.current?.focus();
    controls.current?.scrollIntoView({ block: "start" });
  };
  const checks = (
    <Findings render={report} locale={locale} onPageChange={reveal} t={t} />
  );
  return (
    <RecordGroup>
      {requested !== undefined && requested > count && (
        <Notice status="warning">
          {t("preview.missing", { page: requested })}
        </Notice>
      )}
      {count ? (
        <RecordGroup
          ref={controls}
          aria-label={t("preview.pageLabel")}
          tabIndex={-1}
        >
          <Toolbar label={t("preview.pageLabel")}>
            <PageStepper
              page={page}
              pages={count}
              onPageChange={turn}
              labels={{
                page: t("preview.pageLabel"),
                previous: t("common.previousPage"),
                next: t("common.nextPage"),
              }}
            />
            <PageOverview
              page={page}
              pages={count}
              reviewed={reviewed}
              selected={included}
              onPageChange={turn}
              labels={{
                open: t("review.overview"),
                page: (page) => t("common.page", { page }),
                reviewed: t("review.reviewedByPerson"),
                selected: t("review.inDraft"),
              }}
            />
            <Checkbox
              checked={included.has(page)}
              disabled={!included.has(page) && !image.ready}
              onCheckedChange={(checked) => {
                const pages = checked
                  ? [...value.pages, page].sort((a, b) => a - b)
                  : value.pages.filter((n) => n !== page);
                edit({ ...value, pages });
                if (checked) setOpen(true);
              }}
            >
              {reviewed.has(page)
                ? t("review.repeat", { page })
                : t("review.include", { page })}
            </Checkbox>
          </Toolbar>
        </RecordGroup>
      ) : (
        <Notice status="warning">{t("preview.empty")}</Notice>
      )}
      {valid ? (
        <AsyncImage
          image={image}
          alt={t("common.page", { page })}
          labels={{
            ...imageLabels(t),
            loading: t("common.loading"),
            unavailable: t("preview.imageFailed", { page }),
          }}
          retry={{
            label: t("common.retry"),
            failed: t("preview.downloadFailed", { page }),
            details: t("common.technicalDetails"),
            describe: (error) => failureText(error, t),
          }}
        />
      ) : (
        selected && <Notice status="warning">{t("preview.invalid")}</Notice>
      )}
      {hasRenderErrors && checks}
      {count > 0 && (
        <RecordDisclosure
          open={open}
          onOpenChange={setOpen}
          tabIndex={-1}
          aria-label={t("review.title")}
          title={t("review.title")}
          status={draft && <RecordMeta>{t("draft.title")}</RecordMeta>}
          time={t("review.progress", { done: reviewed.size, total: count })}
        >
          <ReviewForm
            value={value}
            locale={locale}
            blocked={state.blocked}
            next={next?.number}
            onNext={reveal}
            onEdit={edit}
            onSave={(notes) =>
              void state.run(
                METHODS.review,
                {
                  id,
                  revision,
                  renderId,
                  pages: value.pages,
                  notes,
                  verdict: value.verdict,
                },
                undefined,
                entry.submitted,
              )
            }
            t={t}
          />
        </RecordDisclosure>
      )}
      <Disclosure summary={t("preview.details")}>
        {!hasRenderErrors && checks}
        {!report.checks.some(
          ({ code }) => code === "visual_review_required",
        ) && <Metadata>{t("preview.fonts")}</Metadata>}
        <Facts
          values={[
            [t("preview.renderId"), assessment.id],
            [t("revision.id"), report.sourceRevision],
            [t("file.hash"), report.sourceSha256],
            [t("preview.platform"), report.platform],
            [
              t("preview.engines"),
              report.engines
                .map((entry) => `${entry.name} ${entry.version}`)
                .join(" · "),
            ],
          ]}
        />
        <Source label={t("preview.extracted")} value={report.extractedText} />
      </Disclosure>
    </RecordGroup>
  );
}
