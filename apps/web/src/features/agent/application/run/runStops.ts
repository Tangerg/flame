import type { CancelRunRequest } from "@flame/runtime-client";

/** A stop keeps the target and condition the user saw across connections to the same store. */
export interface RunStops {
  request(target: CancelRunRequest): boolean;
  isRequested(runId: string): boolean;
  subscribe(listener: () => void): () => void;
}
