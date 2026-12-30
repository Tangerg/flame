export interface ApprovalKeyActions {
  allow(): void;
  deny(): void;
  /** Goes back a step in the form. The first step denies. */
  escape(): void;
}

/** A key pressed while the approval was only just appearing was meant for something else. */
const SETTLING_MS = 600;

/**
 * The approval on screen. Its form acts for the keys, so that they send edited arguments
 * exactly as a click would.
 */
export class ApprovalKeys {
  #shown: { requestId: string; since: number; actions?: ApprovalKeyActions } | undefined;

  register(requestId: string, actions: ApprovalKeyActions): () => void {
    const shown =
      this.#shown?.requestId === requestId
        ? this.#shown
        : { requestId, since: performance.now(), actions };
    shown.actions = actions;
    this.#shown = shown;
    return () => {
      if (shown.actions === actions) shown.actions = undefined;
    };
  }

  /** Whether an approval took the key. */
  press(key: keyof ApprovalKeyActions): boolean {
    const { actions, since } = this.#shown ?? {};
    if (!actions || since === undefined) return false;
    if (performance.now() - since >= SETTLING_MS) actions[key]();
    return true;
  }
}
