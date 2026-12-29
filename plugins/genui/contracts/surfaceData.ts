import {
  A2uiDataError,
  DataModel,
  RELAXED_PATH_PATTERN,
  signal,
} from "@a2ui/web_core";
import { isJSONObject } from "@frame/sdk/json";
import { z } from "zod3";

export const OPERATION_RESULTS_PATH = "/data/operations";

export function operationResultPath(id: string): string {
  return `${OPERATION_RESULTS_PATH}/${id}`;
}

export function isDraftPath(path: string) {
  return /^\/draft\/[^/]/.test(path);
}

const empty = new DataModel();
export const fieldPath = z
  .string()
  .min(1)
  .max(128)
  .regex(RELAXED_PATH_PATTERN)
  .refine((path) => {
    try {
      empty.get(path);
      return true;
    } catch (error) {
      if (error instanceof A2uiDataError) return false;
      throw error;
    }
  }, "The field must be a valid A2UI data path.");

export function rowFields(items: readonly unknown[]) {
  const rows = new DataModel({ items });
  return (index: number, field?: string) =>
    rows.get<unknown>(
      field === undefined ? `/items/${index}` : `/items/${index}/${field}`,
    );
}

/**
 * The SDK treats raw function results with a "value" or "peek" field as
 * signals. Publish JSON records as explicit snapshots so every field survives
 * both reactive evaluation and one-shot action resolution.
 */
export function jsonResult(value: unknown) {
  return isJSONObject(value) ? signal(value) : value;
}
