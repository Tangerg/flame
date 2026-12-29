export interface ApprovalActions {
  approve: () => void;
  decline: () => void;
}

/**
 * A mounted approval card registers its own submit so a keyboard decision
 * commits the card's edited arguments exactly as a click would.
 */
export class ApprovalActionRegistry {
  readonly #entries = new Map<string, { actions: ApprovalActions }>();

  register(requestId: string, actions: ApprovalActions): () => void {
    const entry = { actions };
    this.#entries.set(requestId, entry);
    return () => {
      if (this.#entries.get(requestId) === entry) this.#entries.delete(requestId);
    };
  }

  find(requestId: string): ApprovalActions | undefined {
    return this.#entries.get(requestId)?.actions;
  }
}
