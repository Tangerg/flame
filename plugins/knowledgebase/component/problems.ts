import type { Claim, ClaimText, Work } from "./operations";

/** Why a conclusion no longer carries what was made of it. */
export function claimProblem(
  { id, state, revision }: ClaimText,
  claims: readonly Claim[],
) {
  if (state !== "current") return `claim.${state}`;
  const head = claims.find((claim) => claim.id === id);
  if (head && head.revision !== revision) return "claim.newer";
}

/** The version its document has reached since it was accepted. */
export const newerDocument = ({ artifact, evidence }: Work) =>
  artifact && evidence?.head && evidence.head !== artifact.revision
    ? evidence.head
    : undefined;

/** What has changed since a deliverable was accepted. */
export function workProblems(work: Work, claims: readonly Claim[]) {
  const problems: string[] = [];
  if (!work.artifact) {
    problems.push("work.changed.gone");
  } else if (newerDocument(work)) {
    problems.push("work.changed.document");
  }
  if (work.claims.some((claim) => claimProblem(claim, claims))) {
    problems.push("work.changed.claims");
  }
  return problems;
}
