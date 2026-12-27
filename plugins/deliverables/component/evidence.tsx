import { useEffect, useMemo, useRef, useState } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Notice,
  pageRanges,
  Icon,
  useCopy,
  Disclosure,
  ListRow,
  RecordSummary,
  RecordMeta,
  formatMoment,
  Metadata,
  RecordBody,
  RecordGroup,
  Select,
  Toolbar,
  SkeletonText,
} from "@flame/ui";
import { Copy } from "@flame/icons/react";
import { formatTimestamp } from "./archive";
import { METHODS } from "../contracts/methods";
import { recalculate } from "./sheets";
import {
  renderReport,
  revisionAssessments,
  reviewReport,
  type ReviewHeader,
} from "./assessments";
import type { Assessment, DocumentRead } from "./types";
import { type EvidenceState, RenderedPages } from "./renderedPages";
import { reviewKey } from "./annotationDrafts";
import type { RenderTarget } from "./targets";

export function ResearchReference({
  state,
  document: { document, revision },
  render,
  t,
}: {
  state: EvidenceState;
  document: DocumentRead;
  render?: string;
  t: Translate;
}) {
  const installationId = state.context.binding?.installationId;
  const label = t("research.copySource");
  const copy = useCopy(
    JSON.stringify({
      installationId,
      id: document.id,
      revision: revision.id,
      render,
      title: document.title,
    }),
    label,
  );
  if (!installationId || !document.project) return null;
  return (
    <Button variant="ghost" size="sm" onClick={() => void copy()}>
      <Icon glyph={Copy} size="sm" />
      {label}
    </Button>
  );
}

export function assessmentChoices(
  entries: DocumentRead["assessments"],
  dateTime: Intl.DateTimeFormat,
) {
  const choices = entries.map(({ id, createdAt }) => ({
    value: id,
    label: formatTimestamp(createdAt, dateTime),
  }));
  const counts = new Map<string, number>();
  for (const { label } of choices)
    counts.set(label, (counts.get(label) ?? 0) + 1);
  for (const choice of choices) {
    if (counts.get(choice.label)! > 1)
      choice.label += " · " + choice.value.slice(0, 8);
  }
  return choices;
}

function useAssessment(
  state: EvidenceState,
  document: DocumentRead,
  id?: string,
) {
  const [read, setRead] = useState<{
    id: string;
    value?: Assessment;
    error?: unknown;
    loading: boolean;
  }>();
  const [attempt, setAttempt] = useState(0);
  const { operations, signal } = state;
  const documentId = document.document.id;
  const revision = document.revision.id;
  const hash = document.revision.sha256;
  useEffect(() => {
    if (!id) return;
    const request = new AbortController();
    const lifetime = AbortSignal.any([signal, request.signal]);
    setRead({ id, loading: true });
    void operations
      .query(
        METHODS.assessment,
        { id: documentId, revision, assessmentId: id },
        lifetime,
      )
      .then((value) => {
        if (lifetime.aborted) return;
        if (
          value.id !== id ||
          value.revision !== revision ||
          value.sourceSha256 !== hash
        )
          throw new Error(
            "deliverables: assessment differs from the captured revision",
          );
        setRead({ id, value, loading: false });
      })
      .catch((error: unknown) => {
        if (!lifetime.aborted) setRead({ id, error, loading: false });
      });
    return () => request.abort();
  }, [operations, signal, documentId, revision, hash, id, attempt]);
  return read && read.id === id
    ? { ...read, retry: () => setAttempt((current) => current + 1) }
    : undefined;
}

function ReviewRecord({
  state,
  document,
  header,
  onOpen,
  t,
}: {
  state: EvidenceState;
  document: DocumentRead;
  header: ReviewHeader;
  onOpen(target: RenderTarget): void;
  t: Translate;
}) {
  const read = useAssessment(state, document, header.id);
  const parsed = useMemo(() => {
    if (!read?.value) return;
    return reviewReport(read.value, header);
  }, [read?.value, header]);
  const failure = read?.error ?? parsed?.error;
  return (
    <RecordGroup>
      {read?.loading && <SkeletonText label={t("common.loading")} />}
      {failure !== undefined && (
        <Notice
          status="warning"
          action={read && { label: t("common.retry"), onClick: read.retry }}
        >
          {failureText(failure, t)}
        </Notice>
      )}
      {parsed?.report && (
        <>
          <RecordBody>{parsed.report.notes}</RecordBody>
          <Toolbar label={t("review.actions")}>
            <Button
              variant="ghost"
              size="sm"
              onClick={() =>
                onOpen({
                  id: parsed.report.renderId,
                  page: parsed.report.pages[0]!,
                })
              }
            >
              {t("review.openPreview")}
            </Button>
          </Toolbar>
        </>
      )}
    </RecordGroup>
  );
}

function ReviewHistory({
  reviews,
  state,
  dateTime,
  document,
  onOpen,
  t,
}: {
  reviews: ReviewHeader[];
  state: EvidenceState;
  document: DocumentRead;
  dateTime: Intl.DateTimeFormat;
  onOpen(target: RenderTarget): void;
  t: Translate;
}) {
  if (!reviews.length) return null;
  const locale = dateTime.resolvedOptions().locale;
  return (
    <Disclosure summary={t("review.history")}>
      <RecordGroup variant="list" aria-label={t("review.history")}>
        {reviews.map((header) => {
          const { id, createdAt, review } = header;
          return (
            <ListRow key={id}>
              <Disclosure
                summary={
                  <RecordSummary
                    title={t(`review.${review.verdict}`)}
                    status={
                      <RecordMeta>
                        {t(`origin.${review.reviewer.origin}`)}
                      </RecordMeta>
                    }
                    time={
                      <time
                        dateTime={createdAt}
                        title={formatTimestamp(createdAt, dateTime)}
                      >
                        {formatMoment(locale, createdAt)}
                      </time>
                    }
                    description={t("review.range", {
                      pages: pageRanges(review.pages.map(Number), locale),
                    })}
                  />
                }
              >
                <ReviewRecord
                  state={state}
                  document={document}
                  header={header}
                  onOpen={onOpen}
                  t={t}
                />
              </Disclosure>
            </ListRow>
          );
        })}
      </RecordGroup>
    </Disclosure>
  );
}

type Preview = { id: string; page?: number };

export function useRenderSelection(
  document?: DocumentRead,
  target?: RenderTarget,
) {
  const entries = useMemo(
    () => (document ? revisionAssessments(document).reverse() : []),
    [document],
  );
  const renders = entries.filter((entry) => entry.kind === "render");
  const reviews = entries.filter((entry) => entry.kind === "review");
  const key = JSON.stringify([document?.revision.id, target?.id, target?.page]);
  const initial = target ?? (renders[0] && { id: renders[0].id });
  const [view, setView] = useState<{ key: string; selection?: Preview }>({
    key,
    selection: initial,
  });
  if (view.key !== key || (!view.selection && initial))
    setView({ key, selection: initial });
  const setSelection = (selection: Preview) =>
    setView((current) => (current.key === key ? { key, selection } : current));
  return { key, renders, reviews, selection: view.selection, setSelection };
}

export function EvidencePanel({
  state,
  dateTime,
  document,
  view,
  t,
}: {
  state: EvidenceState;
  document: DocumentRead;
  view: ReturnType<typeof useRenderSelection>;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const { renders, reviews, selection, setSelection } = view;
  const preview = useRef<HTMLElement>(null);
  const renderId = selection?.id;
  const read = useAssessment(state, document, renderId);
  const parsed = useMemo(
    () => read?.value && renderReport(read.value, document.revision),
    [read?.value, document.revision],
  );
  const failure = read?.error ?? (parsed || undefined)?.error;
  return (
    <RecordGroup
      ref={preview}
      tabIndex={-1}
      aria-label={t("preview.pageLabel")}
    >
      <Toolbar label={t("preview.actions")}>
        {(renders.length > 1 ||
          (renderId && !renders.some((entry) => entry.id === renderId))) && (
          <Select
            aria-label={t("preview.renderChoice")}
            placeholder={t("preview.renderChoice")}
            value={renderId ?? null}
            onValueChange={(id) => setSelection({ id })}
            options={assessmentChoices(renders, dateTime).map((option) =>
              state.reviews.get(
                reviewKey(
                  document.document.id,
                  document.revision.id,
                  option.value,
                ),
              ).draft
                ? { ...option, label: option.label + " · " + t("draft.title") }
                : option,
            )}
          />
        )}
        <Button
          disabled={state.blocked}
          onClick={() => {
            void state.run(
              METHODS.render,
              { id: document.document.id, revision: document.revision.id },
              (value) => setSelection({ id: value.id }),
            );
          }}
          variant="ghost"
        >
          {t("preview.render")}
        </Button>
        {document.revision.format === "pdf" &&
          (!renderId || parsed?.report) && (
            <ResearchReference
              state={state}
              document={document}
              render={renderId}
              t={t}
            />
          )}
        {document.revision.format === "xlsx" && (
          <Button
            disabled={
              state.blocked || document.document.head !== document.revision.id
            }
            onClick={() => recalculate(state, document)}
            variant="ghost"
          >
            {t("preview.recalculate")}
          </Button>
        )}
      </Toolbar>
      {!renders.length && <Metadata>{t("preview.notRendered")}</Metadata>}
      {read?.loading && <SkeletonText label={t("common.loading")} />}
      {failure !== undefined && (
        <Notice
          status="warning"
          action={read && { label: t("common.retry"), onClick: read.retry }}
        >
          {failureText(failure, t)}
        </Notice>
      )}
      {read?.value && parsed?.report && (
        <RenderedPages
          key={read.value.id}
          state={state}
          document={document}
          assessment={read.value}
          reviews={reviews}
          report={parsed.report}
          locale={dateTime.resolvedOptions().locale}
          requested={selection?.page}
          onPageChange={(page) => setSelection({ id: read.value!.id, page })}
          t={t}
        />
      )}
      <ReviewHistory
        reviews={reviews}
        state={state}
        onOpen={(target) => {
          setSelection(target);
          preview.current?.focus();
          preview.current?.scrollIntoView({ block: "start" });
        }}
        document={document}
        dateTime={dateTime}
        t={t}
      />
    </RecordGroup>
  );
}
