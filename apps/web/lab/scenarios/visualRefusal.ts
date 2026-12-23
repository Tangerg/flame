import type { PROBLEM_CODES } from "@flame/runtime-client/wire";

// A recorded response throws this to answer with a refusal instead of a result.
export class VisualRefusal extends Error {
  constructor(
    readonly code: keyof typeof PROBLEM_CODES,
    message: string,
    /** A Runtime sets this on a refused command. Without it the result stays unknown. */
    readonly recorded?: boolean,
  ) {
    super(message);
  }
}
