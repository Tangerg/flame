import { projectNumber } from "@frame/sdk/json";
import type { MethodInputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";

export type Citation =
  MethodInputs["flame.knowledgebase/accept-claim.v1"]["citations"][number];

export const researchView = "project-research";

export type ResearchTarget = {
  project: string;
  material?: Citation["documentId"];
  claim?: string;
  work?: string;
  revision?: number;
  page?: number;
  firstLine?: number;
  lastLine?: number;
  firstColumn?: number;
  lastColumn?: number;
};

export function citationTarget(
  project: string,
  citation: Citation,
): ResearchTarget {
  return {
    project,
    material: citation.documentId,
    revision: projectNumber(citation.revision),
    page: projectNumber(citation.page),
    firstLine: projectNumber(citation.firstLine),
    lastLine: projectNumber(citation.lastLine),
    firstColumn:
      citation.firstColumn === undefined
        ? undefined
        : projectNumber(citation.firstColumn),
    lastColumn:
      citation.lastColumn === undefined
        ? undefined
        : projectNumber(citation.lastColumn),
  };
}

export function researchTarget({
  project,
  ...selection
}: ResearchTarget): string {
  return project + "/" + JSON.stringify(selection);
}

export function readResearchTarget(value: string): ResearchTarget | undefined {
  const separator = value.indexOf("/");
  if (separator < 0) return value ? { project: value } : undefined;
  const project = value.slice(0, separator);
  try {
    const parsed: unknown = JSON.parse(value.slice(separator + 1));
    if (!project || !parsed || typeof parsed !== "object" || Array.isArray(parsed)) return;
    const selection = parsed as Record<string, unknown>;
    const number = (input: unknown) =>
      typeof input === "number" && Number.isSafeInteger(input) && input > 0
        ? input
        : undefined;
    return {
      project,
      material:
        typeof selection.material === "string" ? selection.material : undefined,
      claim: typeof selection.claim === "string" ? selection.claim : undefined,
      work: typeof selection.work === "string" ? selection.work : undefined,
      revision: number(selection.revision),
      page: number(selection.page),
      firstLine: number(selection.firstLine),
      lastLine: number(selection.lastLine),
      firstColumn: number(selection.firstColumn),
      lastColumn: number(selection.lastColumn),
    };
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
  }
}
