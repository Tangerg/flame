import { z } from "zod";
import {
  schemas,
  type Assessment,
  type DocumentRead,
} from "../contracts/capability";
import { renderReportSchema, reviewReportSchema } from "../contracts/evidence";
import { reportText } from "./report";

const header = schemas.assessment.omit({ kind: true, reportJSON: true });

/** What a render or a review found out about one revision. */
export const recordedAssessment = z.discriminatedUnion("kind", [
  header.extend({ kind: z.literal("render"), report: renderReportSchema }),
  header.extend({ kind: z.literal("review"), report: reviewReportSchema }),
]);
export type RecordedAssessment = z.infer<typeof recordedAssessment>;

export function assessmentValue({
  report,
  ...header
}: RecordedAssessment): Assessment {
  return { ...header, reportJSON: reportText(report) };
}

/** The entry of an assessment in the list of its revision. */
export function assessmentEntry({
  report,
  ...header
}: RecordedAssessment): DocumentRead["assessments"][number] {
  if (!("verdict" in report)) return { ...header, kind: "render" };
  const { renderId, pages, verdict, reviewer } = report;
  return {
    ...header,
    kind: "review",
    review: { renderId, pages, verdict, reviewer },
  };
}
