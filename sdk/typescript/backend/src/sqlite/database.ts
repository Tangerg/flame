import { DatabaseSync, type StatementSync } from "node:sqlite";
import { Refusal } from "@frame/sdk";
import { canonicalJSON } from "@frame/sdk/json";

function definitions(connection: DatabaseSync): string {
  return canonicalJSON(
    connection
      .prepare(
        "SELECT type,name,sql FROM sqlite_schema WHERE sql IS NOT NULL ORDER BY type,name",
      )
      .all(),
  );
}

// A new file receives the schema. A file with another one holds documents this
// program cannot read.
function install(
  connection: DatabaseSync,
  path: string,
  schema: readonly string[],
): void {
  const empty = definitions(connection) === "[]";
  if (empty) {
    for (const statement of schema) {
      connection.exec(statement);
    }
  }
  using model = new DatabaseSync(":memory:");
  for (const statement of schema) {
    model.exec(statement);
  }
  if (definitions(connection) !== definitions(model)) {
    throw new Refusal(
      "schema_changed",
      `${path} was created with another schema; use a new file`,
    );
  }
}

/**
 * A SQLite file that one plugin process owns alone. Statements are synchronous,
 * so nothing runs between those of one transaction.
 */
export class Database {
  readonly #connection: DatabaseSync;

  private constructor(connection: DatabaseSync) {
    this.#connection = connection;
  }

  /**
   * The exclusive lock stays until the process ends. A process that replaces
   * this one therefore never tells that a command failed while the old one can
   * still commit it. Pragmas apply before the first table exists.
   */
  static open(
    path: string,
    schema: readonly string[],
    pragmas: readonly string[] = [],
  ): Database {
    const connection = new DatabaseSync(path, {
      allowExtension: false,
      enableDoubleQuotedStringLiterals: false,
      readBigInts: true,
      timeout: 0,
    });
    const database = new Database(connection);
    try {
      for (const pragma of [
        ...pragmas,
        "locking_mode=EXCLUSIVE",
        "synchronous=FULL",
      ]) {
        connection.exec(`PRAGMA ${pragma}`);
      }
      database.transaction(() => install(connection, path, schema));
      return database;
    } catch (cause) {
      database.close();
      throw cause;
    }
  }

  prepare(sql: string): StatementSync {
    return this.#connection.prepare(sql);
  }

  transaction<T>(action: () => T extends PromiseLike<unknown> ? never : T): T {
    const connection = this.#connection;
    connection.exec("BEGIN EXCLUSIVE");
    try {
      const result = action();
      connection.exec("COMMIT");
      return result;
    } catch (cause) {
      try {
        // SQLite has already rolled back after some errors, such as a full disk.
        if (connection.isTransaction) connection.exec("ROLLBACK");
      } catch (rollback) {
        // Nobody may read or write while the transaction still stands.
        this.close();
        throw new AggregateError(
          [cause, rollback],
          "plugin: the database could not roll back",
        );
      }
      throw cause;
    }
  }

  close(): void {
    if (this.#connection.isOpen) this.#connection.close();
  }
}
