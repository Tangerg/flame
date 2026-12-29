import {
  canonicalJSON,
  originalCommand,
  type CallContext,
} from "@flame/backend-sdk";
import {
  Commands,
  Database,
  readPage,
  type PageRequest,
} from "@flame/backend-sdk/sqlite";
import type { HistoryPage, OperationRecord } from "../contracts/capability";
import { LIMITS } from "../contracts/limits";
import { refusal } from "./refusal";

// The size of the database without the pages that dropped operations left.
const USED =
  "SELECT (page_count-freelist_count)*page_size AS used FROM pragma_page_count, pragma_freelist_count, pragma_page_size";

/**
 * Records what was done on the computer. The oldest operations make room for
 * new ones, so a long log keeps nobody from working.
 */
export class Operations {
  readonly commands: Commands;
  readonly #db: Database;

  constructor(path: string) {
    this.#db = Database.open(path, [
      Commands.schema,
      `CREATE TABLE operations (
        sequence INTEGER PRIMARY KEY,
        id TEXT NOT NULL UNIQUE,
        admitted_at TEXT NOT NULL,
        input TEXT NOT NULL,
        invocation TEXT NOT NULL
      )`,
    ]);
    this.commands = new Commands(this.#db);
  }

  /**
   * Performs a command. run calls admit right before the command reaches the
   * computer; one that ends without it did nothing and is not recorded.
   */
  perform<R>(
    context: CallContext,
    run: (admit: () => void) => Promise<R>,
  ): Promise<R> {
    return this.commands.perform(context, (admit) =>
      run(() => admit(() => this.#record(context))),
    );
  }

  #record(context: CallContext): void {
    this.#makeRoom();
    const { id, input } = originalCommand(context);
    this.#db
      .prepare(
        "INSERT INTO operations(id,admitted_at,input,invocation) VALUES(?,?,?,?)",
      )
      .run(
        id,
        new Date().toISOString(),
        input,
        canonicalJSON(context.invocation),
      );
  }

  // Drops the oldest operations until a result of any size fits.
  #makeRoom(): void {
    const limit = LIMITS.maxLogBytes - LIMITS.maxResultBytes;
    while ((this.#db.prepare(USED).get()!.used as bigint) > limit) {
      const oldest = this.#db
        .prepare(
          "DELETE FROM operations WHERE sequence=(SELECT min(sequence) FROM operations) RETURNING id",
        )
        .get();
      if (!oldest) return;
      this.commands.forget(oldest.id as string);
    }
  }

  page(request: PageRequest): HistoryPage {
    return readPage(
      this.#db,
      "SELECT sequence,id,method,admitted_at,reply IS NOT NULL AS settled FROM operations JOIN commands USING(id) WHERE true",
      [],
      request,
      (row) => ({
        id: row.id as string,
        method: row.method as string,
        admittedAt: row.admitted_at as string,
        settled: row.settled === 1n,
      }),
    );
  }

  read(id: string): OperationRecord {
    const row = this.#db
      .prepare(
        "SELECT method,admitted_at,input,invocation,reply FROM operations JOIN commands USING(id) WHERE id=?",
      )
      .get(id) as
      | {
          method: string;
          admitted_at: string;
          input: string;
          invocation: string;
          reply: string | null;
        }
      | undefined;
    if (!row) {
      throw refusal(
        "operation_not_found",
        "computer operation is not in the log",
      );
    }
    return {
      id,
      method: row.method,
      admittedAt: row.admitted_at,
      inputJSON: row.input,
      invocationJSON: row.invocation,
      ...(row.reply !== null && { outcomeJSON: row.reply }),
    };
  }

  close(): void {
    this.#db.close();
  }
}
