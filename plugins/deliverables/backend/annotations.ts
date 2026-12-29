import type { Refusal } from "@flame/backend-sdk";
import {
  readPage,
  type Database,
  type JSONColumn,
  type Page,
  type PageRequest,
} from "@flame/backend-sdk/sqlite";

interface Annotation {
  readonly id: string;
  readonly documentId: string;
  readonly status: string;
}

/**
 * Keeps what people and agents note about deliverables without changing them.
 */
export class Annotations<T extends Annotation> {
  readonly #db: Database;
  readonly #table: string;
  readonly #column: JSONColumn<T>;
  readonly #missing: () => Refusal;

  constructor(
    db: Database,
    table: string,
    column: JSONColumn<T>,
    missing: () => Refusal,
  ) {
    this.#db = db;
    this.#table = table;
    this.#column = column;
    this.#missing = missing;
  }

  static schema<T extends Annotation>(
    table: string,
    column: JSONColumn<T>,
  ): string[] {
    return [
      `CREATE TABLE ${table} (
        sequence INTEGER PRIMARY KEY,
        ${column.definition},
        id ${column.member("id")} NOT NULL UNIQUE,
        document_id ${column.member("documentId")} NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
        status ${column.member("status")} NOT NULL
      )`,
      // The list of deliverables counts them without reading their documents.
      `CREATE INDEX ${table}_of_document ON ${table}(document_id,sequence,status)`,
    ];
  }

  get(documentId: string, id: string): T {
    const row = this.#db
      .prepare(
        `SELECT ${this.#column.name} AS value FROM ${this.#table} WHERE document_id=? AND id=?`,
      )
      .get(documentId, id);
    if (!row) throw this.#missing();
    return this.#column.from(row.value);
  }

  page(
    documentId: string,
    status: T["status"] | undefined,
    page: PageRequest,
  ): Page<T> {
    const { name } = this.#column;
    return readPage(
      this.#db,
      `SELECT sequence,${name} AS value,octet_length(${name}) AS size FROM ${this.#table} WHERE document_id=? AND (? IS NULL OR status=?)`,
      [documentId, status ?? null, status ?? null],
      page,
      (row) => this.#column.from(row.value),
    );
  }

  add<V extends T>(value: V): V {
    this.#db
      .prepare(`INSERT INTO ${this.#table}(${this.#column.name}) VALUES(?)`)
      .run(this.#column.of(value));
    return value;
  }

  save<V extends T>(value: V): V {
    this.#db
      .prepare(`UPDATE ${this.#table} SET ${this.#column.name}=? WHERE id=?`)
      .run(this.#column.of(value), value.id);
    return value;
  }
}
