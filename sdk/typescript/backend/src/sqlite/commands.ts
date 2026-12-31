import { Refusal } from "@frame/sdk";
import { canonicalJSON, parseJSON } from "@frame/sdk/json";
import { CONFLICT_CODE } from "@frame/sdk/node";
import {
  originalCommand,
  type CallContext,
  type ReceiptRequest,
  type ReceiptStore,
} from "../backend.ts";
import {
  admitReply,
  decodeReply,
  failureReply,
  type CommandReply,
  type RetainedCommand,
} from "../reply.ts";
import type { Database } from "./database.ts";

type Synchronous<R> = R extends PromiseLike<unknown> ? never : R;

interface StoredCommand extends RetainedCommand {
  readonly method: string;
  readonly inputDigest: string;
}

/**
 * Keeps the commands of a plugin and their ends in the plugin's own database,
 * next to the data that they change. A command without a reply was interrupted
 * after it was admitted.
 */
export class Commands implements ReceiptStore {
  // The input can be large or hold a secret, and a repeated command is
  // recognized by its digest alone.
  static readonly schema =
    "CREATE TABLE commands (id TEXT PRIMARY KEY, method TEXT NOT NULL, input_digest TEXT NOT NULL, reply TEXT CHECK(reply IS NULL OR json_valid(reply)))";

  readonly #db: Database;

  constructor(db: Database) {
    this.#db = db;
  }

  /**
   * Decides a command and applies it in one transaction with its receipt, so a
   * command that was interrupted or failed never took effect.
   */
  invoke<R>(context: CallContext, apply: () => Synchronous<R>): R {
    const command = originalCommand(context);
    const reply = this.#db.transaction((): CommandReply => {
      const earlier = this.#earlier(command);
      if (earlier) return earlier;
      const reply = { value: command.captureResult(apply()) };
      this.#insert(command, reply);
      return reply;
    });
    return decodeReply(reply) as R;
  }

  /**
   * Invokes a command that first needs slow work without an effect, which a
   * repeated command skips.
   */
  async invokeAfter<W, R>(
    context: CallContext,
    work: () => Promise<W>,
    apply: (done: W) => Synchronous<R>,
  ): Promise<R> {
    const earlier = this.#earlier(originalCommand(context));
    if (earlier) return decodeReply(earlier) as R;
    const done = await work();
    context.signal.throwIfAborted();
    return this.invoke<R>(context, () => apply(done));
  }

  /**
   * Performs an effect that the database cannot undo. run calls admit right
   * before the command can take effect, and record joins that transaction.
   * From then on only a value or a refusal tells how the command ended.
   */
  async perform<R>(
    context: CallContext,
    run: (admit: (record?: () => void) => void) => Promise<R>,
  ): Promise<R> {
    const command = originalCommand(context);
    const earlier = this.#earlier(command);
    if (earlier) return decodeReply(earlier) as R;
    let admitted = false;
    let reply: CommandReply;
    try {
      const value = await run((record) => {
        this.#db.transaction(() => {
          this.#insert(command);
          record?.();
        });
        admitted = true;
      });
      reply = { value: command.captureResult(value) };
    } catch (cause) {
      if (!admitted || !(cause instanceof Refusal)) throw cause;
      reply = failureReply(cause);
    }
    if (admitted) {
      this.#end(command, reply);
    } else {
      this.#insert(command, reply);
    }
    return decodeReply(reply) as R;
  }

  /**
   * Drops an answer that takes too much room. The receipt then says only that
   * the command may have taken effect.
   */
  forget(id: string): void {
    this.#db.prepare("UPDATE commands SET reply=NULL WHERE id=?").run(id);
  }

  read({
    id,
    method,
    inputDigest,
  }: ReceiptRequest): RetainedCommand | undefined {
    const stored = this.#stored(id);
    return stored?.method === method && stored.inputDigest === inputDigest
      ? stored
      : undefined;
  }

  refuse({ id, method, inputDigest }: ReceiptRequest, refusal: Refusal): void {
    this.#db
      .prepare(
        "INSERT INTO commands(id,method,input_digest,reply) VALUES(?,?,?,?) ON CONFLICT(id) DO NOTHING",
      )
      .run(id, method, inputDigest, canonicalJSON(failureReply(refusal)));
  }

  #stored(id: string): StoredCommand | undefined {
    const row = this.#db
      .prepare("SELECT method,input_digest,reply FROM commands WHERE id=?")
      .get(id) as
      | { method: string; input_digest: string; reply: string | null }
      | undefined;
    return (
      row && {
        method: row.method,
        inputDigest: row.input_digest,
        ...(row.reply !== null && { reply: admitReply(parseJSON(row.reply)) }),
      }
    );
  }

  // The answer to a command that was admitted before.
  #earlier({
    id,
    method,
    inputDigest,
  }: ReceiptRequest): CommandReply | undefined {
    const stored = this.#stored(id);
    if (!stored) return undefined;
    if (stored.method !== method || stored.inputDigest !== inputDigest) {
      throw new Refusal(CONFLICT_CODE, "another command has this identity");
    }
    if (!stored.reply) {
      throw new Error("plugin: the command was interrupted before it ended");
    }
    return stored.reply;
  }

  #insert(
    { id, method, inputDigest }: ReceiptRequest,
    reply?: CommandReply,
  ): void {
    this.#db
      .prepare(
        "INSERT INTO commands(id,method,input_digest,reply) VALUES(?,?,?,?)",
      )
      .run(id, method, inputDigest, reply ? canonicalJSON(reply) : null);
  }

  #end({ id }: ReceiptRequest, reply: CommandReply): void {
    const { changes } = this.#db
      .prepare("UPDATE commands SET reply=? WHERE id=? AND reply IS NULL")
      .run(canonicalJSON(reply), id);
    if (changes !== 1n) {
      throw new Error("plugin: the command has already ended");
    }
  }
}
