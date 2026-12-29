import { canonicalJSON } from "@flame/backend-sdk";
import { LIMITS } from "../contracts/limits";
import { refusal } from "./refusal";

/** A report reaches its readers as one text of limited size. */
export function reportText(report: unknown): string {
  const text = canonicalJSON(report);
  if (Buffer.byteLength(text) > LIMITS.reportBytes) {
    throw refusal(
      "report_capacity",
      `the report is longer than ${LIMITS.reportBytes} bytes`,
    );
  }
  return text;
}
