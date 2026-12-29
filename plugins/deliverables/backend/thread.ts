import { LIMITS } from "../contracts/limits";
import type { ThreadMessage, ThreadValue } from "../contracts/capability";
import { refusal } from "./refusal";

/**
 * A comment thread owns its anchor, messages and status. Replies never change
 * the status; only an explicit resolve or reopen does.
 */
export class Thread {
  readonly #value: ThreadValue;

  constructor(value: ThreadValue) {
    this.#value = value;
  }

  static open(
    id: string,
    documentId: string,
    anchor: ThreadValue["anchor"],
    message: ThreadMessage,
  ): Thread {
    return new Thread({
      id,
      documentId,
      anchor,
      version: 1,
      status: "open",
      createdAt: message.createdAt,
      updatedAt: message.createdAt,
      messages: [message],
    });
  }

  snapshot(): ThreadValue {
    return this.#value;
  }

  reply(message: ThreadMessage): Thread {
    const { version, messages } = this.#value;
    if (messages.length >= LIMITS.threadMessages) {
      throw refusal(
        "thread_capacity",
        "the comment thread holds its maximum number of messages",
      );
    }
    return new Thread({
      ...this.#value,
      version: version + 1,
      updatedAt: message.createdAt,
      messages: [...messages, message],
    });
  }

  resolve(expected: number, at: string): Thread {
    return this.#status(expected, "open", "resolved", at);
  }

  reopen(expected: number, at: string): Thread {
    return this.#status(expected, "resolved", "open", at);
  }

  #status(
    expected: number,
    from: ThreadValue["status"],
    to: ThreadValue["status"],
    at: string,
  ): Thread {
    if (expected !== this.#value.version) {
      throw refusal(
        "thread_conflict",
        "the thread changed, review the latest replies before changing its status",
      );
    }
    if (this.#value.status !== from) {
      throw refusal("thread_state", `the comment thread is already ${to}`);
    }
    return new Thread({
      ...this.#value,
      version: expected + 1,
      status: to,
      updatedAt: at,
    });
  }
}
