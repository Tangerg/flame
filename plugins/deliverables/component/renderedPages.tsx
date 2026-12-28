import { ASSET_MIME } from "../contracts/media";
import { useEffect, useRef, useState } from "react";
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
  EvidenceImage,
  Facts,
  Form,
  FormActions,
  FormField,
  ListRow,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordMeta,
  RecordSummary,
  SegmentedControl,
  TextArea,
  Toolbar,
  imageSizeFromBytes,
  type PixelSize,
  SkeletonText,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import { FIELD_LIMITS } from "../contracts/limits";
import type { ReviewHeader } from "./assessments";
import { reviewKey, type ReviewDraft } from "./annotationDrafts";
import { type Check, type RenderReport } from "../contracts/evidence";
import type { Asset, Assessment, DocumentRead } from "./types";
import type { DeliverablesState } from "./useDeliverables";
import { downloadAsset } from "./transfer";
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

export function Findings({ checks, t }: { checks: Check[]; t: Translate }) {
  return (
    <RecordGroup variant="list" aria-label={t("checks.title")}>
      {!checks.length && <Metadata>{t("checks.none")}</Metadata>}
      {checks.map((check, index) => (
        <ListRow key={`${check.code}:${index}`}>
          <RecordMeta
            tone={
              check.severity === "error"
                ? "danger"
                : check.severity === "warning"
                  ? "warning"
                  : "default"
            }
          >
            {t(`severity.${check.severity}`)}
            {check.location && <bdi>{check.location}</bdi>}
            <bdi>{check.code}</bdi>
          </RecordMeta>
          <RecordBody>{check.message}</RecordBody>
        </ListRow>
      ))}
    </RecordGroup>
  );
}

type PageRead =
  | { kind: "image"; url: string; size?: PixelSize; ready: boolean }
  | { kind: "downloadFailed"; error: unknown }
  | { kind: "imageFailed" };

function usePageImage(
  state: EvidenceState,
  asset: Asset | undefined,
  page: number,
) {
  const [read, setRead] = useState<PageRead & { page: number; id: string }>();
  const { operations, signal } = state;
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    setRead(undefined);
    if (!asset) return;
    const request = new AbortController();
    const lifetime = AbortSignal.any([signal, request.signal]);
    let url: string | undefined;
    void downloadAsset(
      (input, owned) => operations.query(METHODS.download, input, owned),
      asset,
      lifetime,
    )
      .then((bytes) => {
        if (lifetime.aborted) return;
        url = URL.createObjectURL(new Blob([bytes], { type: "image/png" }));
        setRead({
          id: asset.id,
          page,
          kind: "image",
          ready: false,
          url,
          size: imageSizeFromBytes(bytes) ?? undefined,
        });
      })
      .catch((error: unknown) => {
        if (!lifetime.aborted)
          setRead({ id: asset.id, page, kind: "downloadFailed", error });
      });
    return () => {
      request.abort();
      if (url) URL.revokeObjectURL(url);
    };
  }, [operations, signal, asset, page, attempt]);
  const current =
    read && read.page === page && read.id === asset?.id ? read : undefined;
  return {
    current,
    retry: () => setAttempt((previous) => previous + 1),
    onLoad: () =>
      setRead((value) =>
        value === current && value?.kind === "image"
          ? { ...value, ready: true }
          : value,
      ),
    onError: () =>
      setRead((value) =>
        value && value === current
          ? { page, id: value.id, kind: "imageFailed" }
          : value,
      ),
  };
}

function PageImage({
  image: { current, retry, onLoad, onError },
  page,
  t,
}: {
  image: ReturnType<typeof usePageImage>;
  page: number;
  t: Translate;
}) {
  return (
    <RecordGroup aria-label={t("common.page", { page })} tabIndex={-1}>
      {!current && <SkeletonText label={t("common.loading")} />}
      {current && current.kind !== "image" && (
        <Notice
          status="warning"
          action={{ label: t("common.retry"), onClick: retry }}
        >
          {current.kind === "downloadFailed"
            ? t("preview.downloadFailed", { page })
            : t("preview.imageFailed", { page })}
        </Notice>
      )}
      {current?.kind === "downloadFailed" && (
        <Disclosure summary={t("common.technicalDetails")}>
          <RecordBody>{failureText(current.error, t)}</RecordBody>
        </Disclosure>
      )}
      {current?.kind === "image" && (
        <EvidenceImage
          onLoad={onLoad}
          onError={onError}
          src={current.url}
          width={current.size?.width}
          height={current.size?.height}
          decoding="async"
          alt={t("common.page", { page })}
          labels={imageLabels(t)}
        />
      )}
    </RecordGroup>
  );
}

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
  const notes = value.notes.trim();
  const error =
    notes.length > FIELD_LIMITS.reviewNotes
      ? t("review.tooLong", { max: FIELD_LIMITS.reviewNotes })
      : undefined;
  const disabled = blocked || !value.pages.length || !notes;
  return (
    <Form
      onSubmit={(event) => {
        event.preventDefault();
        if (!disabled && !error) onSave(notes);
      }}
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
        >
          <SegmentedControl.Item value="changes_requested">
            {t("review.changes_requested")}
          </SegmentedControl.Item>
          <SegmentedControl.Item value="accepted">
            {t("review.accepted")}
          </SegmentedControl.Item>
        </SegmentedControl>
      </FormField>
      <FormField label={t("review.notes")} error={error}>
        <TextArea
          value={value.notes}
          required
          rows={3}
          onChange={(event) => onEdit({ ...value, notes: event.target.value })}
        />
      </FormField>
      <FormActions
        label={t("review.actions")}
        auxiliaryAction={<Metadata>{t("review.help")}</Metadata>}
      >
        <Button type="submit" variant="primary" disabled={disabled}>
          {t("review.submit")}
        </Button>
      </FormActions>
    </Form>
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
  const image = usePageImage(state, valid ? asset : undefined, page);
  const ready = image.current?.kind === "image" && image.current.ready;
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
              disabled={!included.has(page) && !ready}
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
        <PageImage image={image} page={page} t={t} />
      ) : (
        selected && <Notice status="warning">{t("preview.invalid")}</Notice>
      )}
      {hasRenderErrors && <Findings checks={report.checks} t={t} />}
      {count > 0 && (
        <Disclosure
          open={open}
          onOpenChange={setOpen}
          tabIndex={-1}
          aria-label={t("review.title")}
          summary={
            <RecordSummary
              title={t("review.title")}
              status={draft && <RecordMeta>{t("draft.title")}</RecordMeta>}
              time={t("review.progress", { done: reviewed.size, total: count })}
            />
          }
        >
          <ReviewForm
            value={value}
            locale={locale}
            blocked={state.blocked}
            next={next?.number}
            onNext={(number) => {
              turn(number);
              controls.current?.focus();
              controls.current?.scrollIntoView({ block: "start" });
            }}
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
        </Disclosure>
      )}
      <Disclosure summary={t("preview.details")}>
        {!hasRenderErrors && <Findings checks={report.checks} t={t} />}
        <Metadata>{t("preview.fonts")}</Metadata>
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
