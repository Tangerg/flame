import { DatabaseSync, type StatementSync } from "node:sqlite";
import { dirname, isAbsolute, normalize } from "node:path";

export function receiptDatabase(environment: NodeJS.ProcessEnv): string {
  const path = environment.PLUGIN_RECEIPT_DATABASE;
  if (
    !path ||
    !isAbsolute(path) ||
    normalize(path) !== path ||
    dirname(path) !== environment.PLUGIN_DATA
  )
    throw new Error(
      "plugin: a receipt database inside the installation is required",
    );
  return path;
}

// Withdrawal can verify commands without activating a backend or exposing Tools.
export function receiptView(rows: "commands" | "commandsAndTools") {
  const filter = rows === "commandsAndTools" ? " WHERE kind='command'" : "";
  return {
    flame_receipts: `CREATE VIEW flame_receipts AS SELECT id,method,NULL AS input,digest,reply FROM commands${filter}`,
  };
}

export class Database {
  readonly #connection: DatabaseSync;
  #failure?: AggregateError;

  constructor(connection: DatabaseSync) {
    if (!connection.isOpen || connection.isTransaction)
      throw new Error(
        "plugin: private database requires an idle open connection",
      );
    this.#connection = connection;
  }

  #available(): DatabaseSync {
    if (this.#failure)
      throw new Error("plugin: private database is fenced", {
        cause: this.#failure,
      });
    if (!this.#connection.isOpen)
      throw new Error("plugin: private database is closed");
    return this.#connection;
  }

  prepare(sql: string): StatementSync {
    return this.#available().prepare(sql);
  }

  get isTransaction(): boolean {
    return this.#available().isTransaction;
  }

  transaction<T>(action: () => T extends PromiseLike<unknown> ? never : T): T {
    const connection = this.#available();
    connection.exec("BEGIN IMMEDIATE");
    try {
      const result = action();
      connection.exec("COMMIT");
      return result;
    } catch (cause) {
      try {
        connection.exec("ROLLBACK");
      } catch (rollback) {
        // An uncertain transaction cannot supply receipts or read projections.
        // Fence admission before cleanup, which can itself fail and be retried.
        const failures = [cause, rollback];
        this.#failure = new AggregateError(
          failures,
          "plugin: private database rollback is unconfirmed",
        );
        try {
          this.close();
        } catch (close) {
          failures.push(close);
          this.#failure = new AggregateError(
            failures,
            "plugin: private database rollback and close are unconfirmed",
          );
        }
        throw this.#failure;
      }
      throw cause;
    }
  }

  close(): void {
    if (this.#connection.isOpen) this.#connection.close();
  }
}

export interface PrivateDatabaseSchema {
  // Each owned schema object's exact CREATE statement, keyed by object name.
  readonly objects: Readonly<Record<string, string>>;
  readonly pragmas?: readonly string[];
}

// Opens a SQLite file that one plugin process owns alone. EXCLUSIVE keeps the
// file lock between transactions, so admission survives a lost callback without
// holding a transaction over an await. A file receives the declared objects it
// lacks, so a newer owner can add objects without touching existing data; every
// object a file already holds must be declared with exactly the same statement.
export function openPrivateDatabase(
  path: string,
  owner: string,
  { objects, pragmas = [] }: PrivateDatabaseSchema,
): Database {
  const db = new DatabaseSync(path, {
    allowExtension: false,
    enableDoubleQuotedStringLiterals: false,
    readBigInts: true,
    timeout: 0,
  });
  try {
    db.exec(
      [
        ...pragmas,
        "PRAGMA locking_mode=EXCLUSIVE",
        "PRAGMA synchronous=FULL",
        "BEGIN EXCLUSIVE",
      ].join("; "),
    );
    const stored = db
      .prepare(
        "SELECT name,sql FROM sqlite_schema WHERE sql IS NOT NULL AND name NOT GLOB 'sqlite_*'",
      )
      .all();
    if (
      stored.some(
        (row) =>
          typeof row.name !== "string" ||
          !Object.hasOwn(objects, row.name) ||
          row.sql !== objects[row.name],
      )
    )
      throw new Error(
        `${owner}: incompatible private database schema; preserve the existing data directory`,
      );
    const present = new Set(stored.map((row) => row.name));
    for (const [name, sql] of Object.entries(objects))
      if (!present.has(name)) db.exec(sql);
    db.exec("COMMIT");
  } catch (cause) {
    const failures = [cause];
    try {
      if (db.isTransaction) db.exec("ROLLBACK");
    } catch (rollback) {
      failures.push(rollback);
    }
    try {
      db.close();
    } catch (close) {
      failures.push(close);
    }
    if (failures.length === 1) throw cause;
    throw new AggregateError(
      failures,
      `${owner}: private database startup cleanup failed`,
    );
  }
  return new Database(db);
}
