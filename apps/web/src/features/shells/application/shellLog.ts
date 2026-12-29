import { TerminalText, type TerminalLine } from "@flame/component-sdk/recorded-result";
import { RpcConnectionError, RpcStreamError } from "@flame/runtime-client";
import { delayUntilAborted } from "@/lib/abortableDelay";
import { cappedExponentialBackoffMs } from "@/lib/backoff";
import type { ShellOutput } from "./shellsAccess";

// A busy command writes far more often than anyone can read.
const PUBLISH_INTERVAL_MS = 100;
const RETRY_BASE_MS = 1_000;
const RETRY_CAP_MS = 30_000;

export interface ShellLogView {
  readonly lines: readonly TerminalLine[];
  readonly state: "reading" | "live" | "ended" | "released" | "failed";
}

function connectionWasLost(error: unknown): boolean {
  return (
    error instanceof RpcConnectionError || (error instanceof RpcStreamError && error.reconnect)
  );
}

/** What was read of one command's output. It outlives the connections it is read through. */
export class ShellLog {
  readonly #text = new TerminalText();
  // One character can lie across two pages.
  readonly #decoder = new TextDecoder();
  readonly #listeners = new Set<() => void>();
  #next: string | undefined;
  #view: ShellLogView = { lines: [], state: "reading" };
  #publishedAt = 0;
  #publishing: ReturnType<typeof setTimeout> | undefined;

  readonly subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  readonly view = (): ShellLogView => this.#view;

  /** Reads on from where the last connection left off, until the end or `signal`. */
  async follow(
    read: (from: string | undefined) => AsyncIterable<ShellOutput>,
    signal: AbortSignal,
  ): Promise<void> {
    if (this.#view.state === "ended" || this.#view.state === "released") return;
    for (let failures = 0; !signal.aborted; failures++) {
      const from = this.#next;
      try {
        for await (const output of read(from)) {
          if (signal.aborted) return;
          if (output.kind === "end") return this.#publish("ended");
          if (output.kind === "released") return this.#publish("released");
          this.#text.append(this.#decoder.decode(output.bytes, { stream: true }));
          this.#next = output.next;
          // Pages in the middle of a long log would only rush past.
          if (!output.more) this.#publishSoon();
        }
        return;
      } catch (error) {
        if (signal.aborted) return;
        if (!connectionWasLost(error)) {
          console.error("[shells] output could not be read:", error);
          return this.#publish("failed");
        }
        if (this.#next !== from) failures = 0;
        await delayUntilAborted(
          cappedExponentialBackoffMs(failures, RETRY_BASE_MS, RETRY_CAP_MS),
          signal,
        );
      }
    }
  }

  #publishSoon(): void {
    if (this.#publishing !== undefined) return;
    const wait = this.#publishedAt + PUBLISH_INTERVAL_MS - performance.now();
    if (wait <= 0) {
      this.#publish("live");
    } else {
      this.#publishing = setTimeout(() => this.#publish("live"), wait);
    }
  }

  #publish(state: ShellLogView["state"]): void {
    clearTimeout(this.#publishing);
    this.#publishing = undefined;
    this.#publishedAt = performance.now();
    this.#view = { lines: this.#text.lines(), state };
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
