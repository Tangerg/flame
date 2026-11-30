import type { MethodInputs } from "../package/io.github.tangerg.flame/contracts/methods.generated";

export type ResearchTarget = {
  project: string;
  material?: MethodInputs["flame.knowledgebase/read.v1"]["id"];
  claim?: string;
  revision?: number;
  page?: number;
  firstLine?: number;
  lastLine?: number;
};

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
    const selection = JSON.parse(value.slice(separator + 1));
    if (!project || !selection || typeof selection !== "object") return;
    const number = (input: unknown) =>
      typeof input === "number" && Number.isSafeInteger(input) && input > 0
        ? input
        : undefined;
    return {
      project,
      material:
        typeof selection.material === "string" ? selection.material : undefined,
      claim: typeof selection.claim === "string" ? selection.claim : undefined,
      revision: number(selection.revision),
      page: number(selection.page),
      firstLine: number(selection.firstLine),
      lastLine: number(selection.lastLine),
    };
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
  }
}
