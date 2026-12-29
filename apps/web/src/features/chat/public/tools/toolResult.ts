import type { CapturedToolResult, RecordedFileChange } from "@flame/component-sdk";
import { CHANGE_STATUSES } from "@/foundation/protocolValues.generated";
import { isJSONObject, isJSONNumber, parseJSON, projectNumber } from "@frame/sdk/json";

interface CommandResult {
  exitCode?: number;
  output?: string;
  page?: CapturedToolResult["outputPage"];
}

interface PatchResult {
  changes: RecordedFileChange[];
}

interface SearchHit {
  path: string;
  line?: number;
  text?: string;
}

export interface SearchResult {
  hits: SearchHit[];
  /** The search stopped before it had listed every match. */
  more: boolean;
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
  return isJSONObject(value) ? value : undefined;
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
  ) {
    return undefined;
  }
  return {
    path: change.path,
    status,
    hunks,
    ...(typeof change.from === "string" ? { from: change.from } : {}),
  };
}

export function searchToolResult(raw: unknown): SearchResult | undefined {
  const value = readToolResultObject(raw);
  if (!Array.isArray(value?.hits)) return undefined;
  const hits: SearchHit[] = [];
  for (const entry of value.hits) {
    const hit = readToolResultObject(entry);
    if (!hit || typeof hit.path !== "string") return undefined;
    hits.push({
      path: hit.path,
      line: readRepresentableNumber(hit.lineNumber),
      text: typeof hit.snippet === "string" ? hit.snippet : undefined,
    });
  }
  const total = readRepresentableNumber(value.total) ?? 0;
  const unsearched =
    readRepresentableNumber(readToolResultObject(value.coverage)?.remainingPaths) ?? 0;
  return { hits, more: total > hits.length || unsearched > 0 };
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

/** How many places an edit replaced. Without any the file stayed as it was. */
export function editReplacements(raw: unknown): number | undefined {
  const count = readRepresentableNumber(readToolResultObject(raw)?.replacements);
  return count !== undefined && Number.isSafeInteger(count) && count > 0 ? count : undefined;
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
          ...(typeof rawPage.problem === "string" ? { problem: rawPage.problem } : {}),
        }
      : undefined;
  if (output === undefined && exitCode === undefined) return undefined;
  return {
    ...(output === undefined ? {} : { output }),
    ...(exitCode === undefined ? {} : { exitCode }),
    ...(page === undefined ? {} : { page }),
  };
}
