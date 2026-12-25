export interface RunAddress {
  readonly sessionId: string;
  readonly historyId: string;
  readonly runId: string;
}

/** The Runs the user wants stopped. A request outlives the connection it was made over. */
export interface RunStops {
  /** False when this Run has been asked to stop before. */
  request(run: RunAddress): boolean;
  isRequested(runId: string): boolean;
  subscribe(listener: () => void): () => void;
}
