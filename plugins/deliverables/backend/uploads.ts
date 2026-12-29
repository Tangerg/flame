import type { SQLOutputValue } from "node:sqlite";
import type { Database } from "@flame/backend-sdk/sqlite";
import type { z } from "zod";
import type { schemas } from "../contracts/capability";
import { LIMITS } from "../contracts/limits";
import { Chunks } from "./chunks";
import { refusal } from "./refusal";

type Upload = z.infer<typeof schemas.uploaded>;

/**
 * Files that a person sends in parts, until an import takes the complete one.
 */
export class Uploads {
  static readonly schema = [
    "CREATE TABLE uploads (id TEXT PRIMARY KEY, size INTEGER NOT NULL, sha256 TEXT NOT NULL)",
    Chunks.schema("upload_chunks", "uploads"),
  ];

  readonly #db: Database;
  readonly #chunks: Chunks;

  constructor(db: Database) {
    this.#db = db;
    this.#chunks = new Chunks(db, "upload_chunks");
  }

  list(): Upload[] {
    return this.#db
      .prepare("SELECT id,size,sha256 FROM uploads ORDER BY rowid")
      .all()
      .map((row) => this.#upload(row));
  }

  get(id: string): Upload {
    const row = this.#db
      .prepare("SELECT id,size,sha256 FROM uploads WHERE id=?")
      .get(id);
    if (!row) {
      throw refusal("upload_not_found", "staging upload is no longer retained");
    }
    return this.#upload(row);
  }

  bytes(id: string): Uint8Array {
    return this.#chunks.read(id);
  }

  begin(id: string, size: number, sha256: string): Upload {
    if (this.list().length >= LIMITS.uploads) {
      throw refusal(
        "upload_capacity",
        "discard a staging upload before starting another",
      );
    }
    this.#db
      .prepare("INSERT INTO uploads(id,size,sha256) VALUES(?,?,?)")
      .run(id, size, sha256);
    return { id, size, sha256, received: 0 };
  }

  append(id: string, offset: number, bytes: Uint8Array): Upload {
    const upload = this.get(id);
    if (upload.received !== offset) {
      throw refusal(
        "upload_offset",
        "upload offset differs from its acknowledged bytes",
      );
    }
    const received = offset + bytes.byteLength;
    if (received > upload.size) {
      throw refusal(
        "upload_capacity",
        "chunk exceeds its declared upload capacity",
      );
    }
    this.#chunks.append(id, offset, bytes);
    return { ...upload, received };
  }

  discard(id: string): boolean {
    const { changes } = this.#db
      .prepare("DELETE FROM uploads WHERE id=?")
      .run(id);
    if (!changes) {
      throw refusal("upload_not_found", "staging upload is no longer retained");
    }
    return true;
  }

  #upload(row: Record<string, SQLOutputValue>): Upload {
    const id = row.id as string;
    return {
      id,
      size: Number(row.size),
      sha256: row.sha256 as string,
      received: this.#chunks.size(id),
    };
  }
}
