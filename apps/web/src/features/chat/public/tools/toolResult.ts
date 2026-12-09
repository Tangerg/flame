import { type CapturedToolResult, type RecordedFileChange } from "@flame/component-sdk";
import { CHANGE_STATUSES } from "@/foundation/protocolValues.generated";
import { isJSONNumber, parseJSON, projectNumber } from "@frame/sdk/json";

interface CommandResult {
  exitCode?: number;
  output?: string;
  page?: CapturedToolResult["outputPage"];
}

interface PatchResult {
  changes: RecordedFileChange[];
}

interface SearchResult {
  hits: unknown[];
}

function readToolResultObject(value: unknown): Record<string, unknown> | undefined {
  if (typeof value === "string") {
    if (!value) return undefined;
    try {
      return readToolResultObject(parseJSON(value));
    } catch {
      return undefined;
    }
  }
  return typeof value === "object" && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function readRepresentableNumber(value: unknown): number | undefined {
  if (!isJSONNumber(value)) return undefined;
  try {
    return projectNumber(value);
  } catch {
    return undefined;
  }
}

function readRecordedFileChange(value: unknown): RecordedFileChange | undefined {
  const change = readToolResultObject(value);
  if (!change || typeof change.path !== "string") return undefined;
  const status = CHANGE_STATUSES.find((candidate) => candidate === change.status);
  const hunks = readRepresentableNumber(change.hunks);
  if (
    status === undefined ||
    hunks === undefined ||
    !Number.isSafeInteger(hunks) ||
    hunks < 0 ||
    (change.from !== undefined && typeof change.from !== "string")
  )
    return undefined;
  return {
    path: change.path,
    status,
    hunks,
    ...(typeof change.from === "string" ? { from: change.from } : {}),
  };
}

export function searchToolResult(raw: unknown): SearchResult | undefined {
  const value = readToolResultObject(raw);
  return Array.isArray(value?.hits) ? { hits: value.hits } : undefined;
}

export function patchToolResult(raw: unknown): PatchResult | undefined {
  const value = readToolResultObject(raw);
  if (!Array.isArray(value?.changes)) return undefined;
  const changes: RecordedFileChange[] = [];
  for (const entry of value.changes) {
    const change = readRecordedFileChange(entry);
    if (!change) return undefined;
    changes.push(change);
  }
  return { changes };
}

export function hasEditReplacements(raw: unknown): boolean {
  const count = readRepresentableNumber(readToolResultObject(raw)?.replacements);
  return count !== undefined && Number.isSafeInteger(count) && count > 0;
}

export function commandToolResult(raw: unknown): CommandResult | undefined {
  const value = readToolResultObject(raw);
  if (!value) return undefined;
  const output = typeof value.output === "string" ? value.output : undefined;
  const exitCode = readRepresentableNumber(value.exitCode);
  const rawPage = readToolResultObject(value.page);
  const offset = readRepresentableNumber(rawPage?.offset);
  const nextOffset = readRepresentableNumber(rawPage?.nextOffset);
  const page =
    rawPage &&
    offset !== undefined &&
    nextOffset !== undefined &&
    typeof rawPage.hasMore === "boolean" &&
    typeof rawPage.dropped === "boolean"
      ? {
          offset,
          nextOffset,
          hasMore: rawPage.hasMore,
          dropped: rawPage.dropped,
          ...(typeof rawPage.shellId === "string" ? { shellId: rawPage.shellId } : {}),
          ...(typeof rawPage.status === "string" ? { status: rawPage.status } : {}),
        }
      : undefined;
  if (output === undefined && exitCode === undefined) return undefined;
  return {
    ...(output === undefined ? {} : { output }),
    ...(exitCode === undefined ? {} : { exitCode }),
    ...(page === undefined ? {} : { page }),
  };
}
