import { useEffect, useMemo, useState } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import {
  Button,
  Notice,
  Icon,
  useCopy,
  Disclosure,
  Facts,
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
  renderReportSchema,
  reviewReportSchema,
  type RenderReport,
} from "../contracts/evidence";
import type { Assessment, DocumentRead } from "./types";
import { type EvidenceState, RenderedPages } from "./renderedPages";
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

function assessmentChoices(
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
  id,
  t,
}: {
  state: EvidenceState;
  document: DocumentRead;
  id: string;
  t: Translate;
}) {
  const read = useAssessment(state, document, id);
  const parsed = useMemo(() => {
    if (!read?.value) return;
    try {
      if (read.value.kind !== "review")
        throw new Error("deliverables: assessment is not a review");
      const report = reviewReportSchema.parse(
        JSON.parse(read.value.reportJSON),
      );
      if (
        report.sourceRevision !== document.revision.id ||
        report.sourceSha256 !== document.revision.sha256
      )
        throw new Error(
          "deliverables: review report differs from the captured revision",
        );
      return { report };
    } catch (error) {
      return { error };
    }
  }, [read?.value, document.revision.id, document.revision.sha256]);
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
          <Facts
            values={[
              [t("review.verdict"), t(`review.${parsed.report.verdict}`)],
              [t("review.pages"), parsed.report.pages.join(", ")],
              [
                t("review.origin"),
                t(`origin.${parsed.report.reviewer.origin}`),
              ],
              [t("preview.renderId"), parsed.report.renderId],
            ]}
          />
          <RecordBody>{parsed.report.notes}</RecordBody>
        </>
      )}
    </RecordGroup>
  );
}

function renderReport(
  assessment: Assessment,
  revision: DocumentRead["revision"],
):
  | { report: RenderReport; error?: undefined }
  | { report?: undefined; error: unknown } {
  try {
    if (assessment.kind !== "render")
      throw new Error("deliverables: assessment is not a render");
    const report = renderReportSchema.parse(JSON.parse(assessment.reportJSON));
    if (
      report.sourceRevision !== revision.id ||
      report.sourceSha256 !== revision.sha256 ||
      report.pages.some((page, index) => page.number !== index + 1)
    )
      throw new Error(
        "deliverables: render report differs from the captured revision",
      );
    return { report };
  } catch (error) {
    return { error };
  }
}

function ReviewHistory({
  state,
  dateTime,
  document,
  t,
}: {
  state: EvidenceState;
  document: DocumentRead;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const [reviewId, setReviewId] = useState<string>();
  const reviews = document.assessments.filter(
    (entry) => entry.kind === "review",
  );
  if (!reviews.length) return null;
  return (
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("review.history")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <Select
            aria-label={t("review.choose")}
            placeholder={t("review.choose")}
            value={reviewId ?? null}
            onValueChange={setReviewId}
            options={assessmentChoices(reviews, dateTime)}
          />
          {reviewId && (
            <ReviewRecord
              key={reviewId}
              state={state}
              document={document}
              id={reviewId}
              t={t}
            />
          )}
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}

export function EvidencePanel({
  state,
  dateTime,
  document,
  target,
  t,
}: {
  state: EvidenceState;
  document: DocumentRead;
  target?: RenderTarget;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  const renders = document.assessments.filter(
    (entry) => entry.kind === "render",
  );
  const [selected, setRenderId] = useState(target?.id ?? renders[0]?.id);
  const renderId = selected ?? renders[0]?.id;
  const read = useAssessment(state, document, renderId);
  const parsed = useMemo(
    () => read?.value && renderReport(read.value, document.revision),
    [read?.value, document.revision],
  );
  const failure = read?.error ?? (parsed || undefined)?.error;
  return (
    <RecordGroup>
      <Toolbar label={t("preview.actions")}>
        {(renders.length > 1 ||
          (renderId && !renders.some((entry) => entry.id === renderId))) && (
          <Select
            aria-label={t("preview.renderChoice")}
            placeholder={t("preview.renderChoice")}
            value={renderId ?? null}
            onValueChange={setRenderId}
            options={assessmentChoices(renders, dateTime)}
          />
        )}
        <Button
          disabled={state.blocked}
          onClick={() => {
            void state.run(
              METHODS.render,
              { id: document.document.id, revision: document.revision.id },
              (value) => setRenderId(value.id),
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
          report={parsed.report}
          initialPage={read.value.id === target?.id ? target.page : undefined}
          t={t}
        />
      )}
      <ReviewHistory
        state={state}
        document={document}
        dateTime={dateTime}
        t={t}
      />
    </RecordGroup>
  );
}
