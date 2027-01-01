import type { ClaimText, Work } from "./operations";

/** The reason an accepted claim needs another look. */
export function claimProblem({ state, superseded }: ClaimText) {
  if (state !== "current") return `claim.${state}`;
  if (superseded) return "claim.newer";
}

/** The version its document has reached since it was accepted. */
export const newerDocument = ({ changes, evidence }: Work) =>
  changes.includes("document") ? evidence?.head : undefined;
