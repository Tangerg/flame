/** What the words in the draft are written for. */
export type WordsUse = "answer" | "changes";

export interface RequestActions {
  /** Allows, or goes on with what is picked. */
  confirm?(): void;
  deny?(): void;
  /** Goes back a step in the form. The first step denies. */
  escape?(): void;
  /** Picks the choice with this number, and says whether there is one. */
  pick?(number: number): boolean;
  words?: {
    use: WordsUse;
    /** Takes what the draft says, and says whether that was meant for the request. */
    take(): boolean;
  };
}

/** A key pressed while the request was only just appearing was meant for something else. */
const SETTLING_MS = 600;

/**
 * The request on screen. Its form acts for the keys, so that they send edited arguments exactly
 * as a click would, and for the draft while the answer is written there.
 */
export class ShownRequest {
  #shown: { requestId: string; since: number; actions?: RequestActions } | undefined;
  readonly #listeners = new Set<() => void>();

  register(requestId: string, actions: RequestActions): () => void {
    const shown =
      this.#shown?.requestId === requestId
        ? this.#shown
        : { requestId, since: performance.now(), actions };
    shown.actions = actions;
    this.#shown = shown;
    this.#changed();
    return () => {
      if (shown.actions !== actions) return;
      shown.actions = undefined;
      this.#changed();
    };
  }

  subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  /** Whether the request took the key. */
  press(key: "confirm" | "deny" | "escape"): boolean {
    const action = this.#shown?.actions?.[key];
    if (!action) return false;
    if (this.#isSettled()) action();
    return true;
  }

  /** Whether the request took the number. One it does not take is text. */
  pick(number: number): boolean {
    return this.#isSettled() && !!this.#shown?.actions?.pick?.(number);
  }

  wordsUse = (): WordsUse | undefined => this.#shown?.actions?.words?.use;

  takeWords(): boolean {
    return !!this.#shown?.actions?.words?.take();
  }

  #isSettled(): boolean {
    return this.#shown !== undefined && performance.now() - this.#shown.since >= SETTLING_MS;
  }

  #changed() {
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
