import { isJSONObject } from "@frame/sdk/json";
import type { Passage } from "@flame/ui";

export const RESEARCH_VIEW = "project-research";

export const PARTS = ["materials", "claims", "works"] as const;
export type Part = (typeof PARTS)[number];
export const recordKey = (part: Part, id: string) => `${part} ${id}`;

/** A record, and the version of it when that is not the newest one. */
export type Opened =
  | {
      part: "materials";
      id: string;
      revision?: number;
      page?: number;
      passage?: Passage;
    }
  | { part: "claims" | "works"; id: string; revision?: number };

/** What the view shows of a project: a list, or one of the records. */
export interface Address {
  projectId: string;
  opened?: Opened;
}

const NAMES = {
  materials: "material",
  claims: "claim",
  works: "work",
} as const;

export function addressText({ projectId, opened }: Address): string {
  if (!opened) return projectId;
  const { part, id, revision } = opened;
  const { page, passage } =
    opened.part === "materials"
      ? opened
      : { page: undefined, passage: undefined };
  // Always in this order, so that one place has one address.
  return `${projectId}/${JSON.stringify({
    [NAMES[part]]: id,
    revision,
    page,
    firstLine: passage?.firstLine,
    lastLine: passage?.lastLine,
    firstColumn: passage?.firstColumn,
    lastColumn: passage?.lastColumn,
  })}`;
}

const count = (value: unknown) =>
  typeof value === "number" && Number.isSafeInteger(value) && value > 0
    ? value
    : undefined;

function parseOpened(text: string): Opened | undefined {
  let target: unknown;
  try {
    target = JSON.parse(text);
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
  }
  if (!isJSONObject(target)) return;
  for (const part of PARTS) {
    const id = target[NAMES[part]];
    if (typeof id !== "string") continue;
    const revision = count(target.revision);
    if (part !== "materials") return { part, id, revision };
    const firstLine = count(target.firstLine);
    return {
      part,
      id,
      revision,
      page: count(target.page),
      passage: firstLine
        ? {
            firstLine,
            lastLine: count(target.lastLine) ?? firstLine,
            firstColumn: count(target.firstColumn),
            lastColumn: count(target.lastColumn),
          }
        : undefined,
    };
  }
}

export function parseAddress(target: string): Address {
  const end = target.indexOf("/");
  if (end < 0) return { projectId: target };
  return {
    projectId: target.slice(0, end),
    opened: parseOpened(target.slice(end + 1)),
  };
}
