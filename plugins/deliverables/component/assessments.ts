import type { JSONNumber } from "@frame/sdk/json";
import {
  renderReportSchema,
  reviewReportSchema,
  type RenderReport,
} from "../contracts/evidence";
import type { Assessment, DocumentRead } from "./types";

export type ReviewHeader = Extract<
  DocumentRead["assessments"][number],
  { kind: "review" }
>;

export function revisionAssessments({ assessments, revision }: DocumentRead) {
  return assessments.filter(
    (entry) =>
      entry.revision === revision.id && entry.sourceSha256 === revision.sha256,
  );
}

export function pageRanges(numbers: readonly JSONNumber[], locale: string) {
  const pages = [...new Set(numbers.map(Number))].sort((a, b) => a - b);
  const ranges: string[] = [];
  for (let i = 0; i < pages.length; i++) {
    const start = pages[i]!;
    while (pages[i + 1] === pages[i]! + 1) i++;
    ranges.push(start === pages[i] ? String(start) : start + "–" + pages[i]);
  }
  return new Intl.ListFormat(locale, { style: "narrow" }).format(ranges);
}

export function choiceRanges(choices: readonly JSONNumber[], locale: string) {
  return pageRanges(
    choices.map((index) => Number(index) + 1),
    locale,
  );
}

export function renderReport(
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

export function reviewReport(assessment: Assessment, header: ReviewHeader) {
  try {
    if (assessment.kind !== "review")
      throw new Error("deliverables: assessment is not a review");
    const report = reviewReportSchema.parse(JSON.parse(assessment.reportJSON));
    const { review } = header;
    if (
      report.sourceRevision !== header.revision ||
      report.sourceSha256 !== header.sourceSha256 ||
      report.renderId !== review.renderId ||
      report.verdict !== review.verdict ||
      report.reviewer.origin !== review.reviewer.origin ||
      report.reviewer.invocationId !== review.reviewer.invocationId ||
      report.pages.length !== review.pages.length ||
      report.pages.some((page, index) => page !== Number(review.pages[index]))
    )
      throw new Error("deliverables: review differs from the captured record");
    return { report };
  } catch (error) {
    return { error };
  }
}
