import type { Database } from "@flame/backend-sdk/sqlite";
import { LIMITS } from "../contracts/limits";

/**
 * Keeps the bytes of files in parts of one message each, so that a transfer
 * never reads more of a file than it sends.
 */
export class Chunks {
  readonly #db: Database;
  readonly #table: string;

  constructor(db: Database, table: string) {
    this.#db = db;
    this.#table = table;
  }

  static schema(table: string, files: string): string {
    return `CREATE TABLE ${table} (file_id TEXT NOT NULL REFERENCES ${files}(id) ON DELETE CASCADE, offset INTEGER NOT NULL, bytes BLOB NOT NULL, UNIQUE(file_id,offset))`;
  }

  append(file: string, offset: number, bytes: Uint8Array): void {
    this.#db
      .prepare(`INSERT INTO ${this.#table}(file_id,offset,bytes) VALUES(?,?,?)`)
      .run(file, offset, bytes);
  }

  write(file: string, bytes: Uint8Array): void {
    for (
      let offset = 0;
      offset < bytes.byteLength;
      offset += LIMITS.chunkBytes
    ) {
      this.append(
        file,
        offset,
        bytes.subarray(offset, offset + LIMITS.chunkBytes),
      );
    }
  }

  size(file: string): number {
    const last = this.#db
      .prepare(
        `SELECT offset+length(bytes) AS size FROM ${this.#table} WHERE file_id=? ORDER BY offset DESC LIMIT 1`,
      )
      .get(file);
    return Number(last?.size ?? 0);
  }

  read(file: string): Uint8Array {
    return Buffer.concat(
      this.#db
        .prepare(
          `SELECT bytes FROM ${this.#table} WHERE file_id=? ORDER BY offset`,
        )
        .all(file)
        .map(({ bytes }) => bytes as Uint8Array),
    );
  }

  /** The part that begins at an offset. */
  at(file: string, offset: number): Uint8Array | undefined {
    return this.#db
      .prepare(`SELECT bytes FROM ${this.#table} WHERE file_id=? AND offset=?`)
      .get(file, offset)?.bytes as Uint8Array | undefined;
  }
}
