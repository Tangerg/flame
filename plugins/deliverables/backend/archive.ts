import { CONFLICT_CODE } from "@frame/sdk/node";
import type { SQLOutputValue } from "node:sqlite";
import {
  openPrivateDatabase,
  receiptView,
  type Database,
} from "@flame/backend-sdk/sqlite";
import { isAbsolute } from "node:path";
import {
  Refusal,
  parseJSON,
  canonicalJSON,
  admitReply,
  decodeReply,
  type CommandReply,
  type CommandEvidence,
  type ReceiptRequest,
  type Invocation,
} from "@flame/backend-sdk";
import type { AdoptedEdit } from "../contracts/content";
import { LIMITS } from "../contracts/limits";
import {
  schemas,
  SUGGESTION_STATUSES,
  THREAD_STATUSES,
  type Asset,
  type Assessment,
  type Header,
  type PendingSuggestion,
  type Revision,
  type SettledSuggestion,
  type SuggestionValue,
  type ThreadValue,
} from "../contracts/capability";
import { Document, digest } from "./document";
import { Thread } from "./thread";
import { refusal, type RefusalCode } from "./refusal";

export interface Original extends CommandEvidence {
  invocation: Invocation;
}
interface PreparedRevision {
  readonly metadata: Revision;
  readonly bytes: Uint8Array;
  readonly inspection: unknown;
  readonly processing?: unknown;
}
type Row = Record<string, SQLOutputValue>;

type AnnotationTable = "suggestions" | "threads";

function annotationTable(
  name: AnnotationTable,
  statuses: readonly string[],
): string {
  const allowed = statuses.map((status) => `'${status}'`).join(",");
  return `CREATE TABLE ${name} (
    sequence INTEGER PRIMARY KEY,
    payload TEXT NOT NULL CHECK(json_valid(payload)) CHECK(${name === "threads" ? "json_type(payload,'$.version') IS 'integer'" : "json_extract(payload,'$.status')='pending' OR json_type(payload,'$.chosen') IS 'array'"}),
    id TEXT GENERATED ALWAYS AS (json_extract(payload,'$.id')) STORED NOT NULL UNIQUE,
    document_id TEXT GENERATED ALWAYS AS (json_extract(payload,'$.documentId')) STORED NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    status TEXT GENERATED ALWAYS AS (json_extract(payload,'$.status')) STORED NOT NULL CHECK(status IN (${allowed}))
  )`;
}

const tables = Object.freeze({
  ...receiptView("commandsAndTools"),
  commands:
    "CREATE TABLE commands (sequence INTEGER PRIMARY KEY, id TEXT UNIQUE NOT NULL, kind TEXT NOT NULL CHECK(kind IN ('command','tool')), method TEXT NOT NULL, digest TEXT NOT NULL CHECK(length(digest)=64), invocation TEXT NOT NULL CHECK(json_valid(invocation)), reply TEXT CHECK(reply IS NULL OR json_valid(reply)))",
  documents:
    "CREATE TABLE documents (sequence INTEGER PRIMARY KEY, id TEXT UNIQUE NOT NULL, header TEXT NOT NULL CHECK(json_valid(header)))",
  revisions:
    "CREATE TABLE revisions (sequence INTEGER PRIMARY KEY, id TEXT UNIQUE NOT NULL, document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE, metadata TEXT NOT NULL CHECK(json_valid(metadata)), bytes BLOB NOT NULL, inspection TEXT NOT NULL CHECK(json_valid(inspection)), processing TEXT CHECK(processing IS NULL OR json_valid(processing)))",
  assets:
    "CREATE TABLE assets (id TEXT PRIMARY KEY, document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE, revision_id TEXT NOT NULL REFERENCES revisions(id) ON DELETE CASCADE, metadata TEXT NOT NULL CHECK(json_valid(metadata)), bytes BLOB NOT NULL)",
  assessments:
    "CREATE TABLE assessments (sequence INTEGER PRIMARY KEY, id TEXT UNIQUE NOT NULL, document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE, revision_id TEXT NOT NULL REFERENCES revisions(id) ON DELETE CASCADE, payload TEXT NOT NULL CHECK(json_valid(payload)))",
  uploads:
    "CREATE TABLE uploads (id TEXT PRIMARY KEY, size INTEGER NOT NULL, digest TEXT NOT NULL)",
  upload_chunks:
    "CREATE TABLE upload_chunks (upload_id TEXT NOT NULL REFERENCES uploads(id) ON DELETE CASCADE, offset INTEGER NOT NULL, bytes BLOB NOT NULL, PRIMARY KEY(upload_id,offset)) WITHOUT ROWID",
  suggestions: annotationTable("suggestions", SUGGESTION_STATUSES),
  threads: annotationTable("threads", THREAD_STATUSES),
});

// The last immutable chunk owns the received offset; reading a header never loads its payload.
const uploadHeaders =
  "SELECT u.id,u.size,u.digest,coalesce((SELECT offset+length(bytes) FROM upload_chunks WHERE upload_id=u.id ORDER BY offset DESC LIMIT 1),0) AS received FROM uploads u";

function text(value: SQLOutputValue | undefined): string {
  if (typeof value !== "string")
    throw new Error("deliverables: invalid archive text");
  return value;
}
function bytes(value: SQLOutputValue | undefined): Uint8Array {
  if (!(value instanceof Uint8Array))
    throw new Error("deliverables: invalid archive bytes");
  return value;
}
function json(value: SQLOutputValue | undefined): unknown {
  const raw = text(value);
  const decoded: unknown = JSON.parse(raw);
  if (canonicalJSON(decoded) !== raw)
    throw new Error("deliverables: archive JSON is not canonical");
  return decoded;
}

export function retainedJSON(value: unknown): string {
  const encoded = canonicalJSON(value);
  if (Buffer.byteLength(encoded) > LIMITS.reportBytes)
    throw refusal(
      "report_capacity",
      "deliverable evidence exceeds its retained capacity",
    );
  return encoded;
}

function encodeReply(reply: CommandReply): string {
  const encoded = canonicalJSON(reply);
  // Suggestion receipts retain the full edit input alongside decision evidence.
  if (Buffer.byteLength(encoded) > LIMITS.inputBytes + LIMITS.reportBytes)
    throw refusal(
      "report_capacity",
      "original result exceeds the deliverable receipt capacity",
    );
  return encoded;
}

function conflict(): never {
  throw new Refusal(
    CONFLICT_CODE,
    "original command identity binds different evidence",
  );
}

function failedCommand(cause: unknown, signal: AbortSignal): Refusal {
  if (cause instanceof Refusal) return cause;
  const failure = signal.aborted
    ? refusal("canceled", "deliverable command canceled before publication")
    : refusal(
        "command_failed",
        "deliverable command failed before publication",
      );
  failure.cause = cause;
  return failure;
}

export class Archive {
  readonly #db: Database;

  constructor(path: string) {
    if (!isAbsolute(path))
      throw new Error("deliverables: absolute archive path is required");
    this.#db = openPrivateDatabase(path, "deliverables", {
      objects: tables,
      pragmas: [
        "PRAGMA foreign_keys=ON",
        "PRAGMA auto_vacuum=FULL",
        "PRAGMA max_page_count=262144",
      ],
    });
    try {
      // Exclusive ownership rules out a later commit by the original process.
      // An archive change and its receipt always commit together.
      const reply = encodeReply({
        failure: {
          code: "interrupted" satisfies RefusalCode,
          message: "deliverable command interrupted before publication",
        },
      });
      this.#db.transaction(() =>
        this.#db
          .prepare("UPDATE commands SET reply=? WHERE reply IS NULL")
          .run(reply),
      );
    } catch (cause) {
      try {
        this.#db.close();
      } catch (close) {
        throw new AggregateError(
          [cause, close],
          "deliverables: archive startup cleanup failed",
        );
      }
      throw cause;
    }
  }

  #writing(): void {
    if (!this.#db.isTransaction)
      throw new Error(
        "deliverables: publication requires its original settlement transaction",
      );
  }

  #capacity(): void {
    const usage = this.#db
      .prepare(
        `SELECT
      (SELECT coalesce(sum(length(bytes)+octet_length(inspection)+octet_length(metadata)+coalesce(octet_length(processing),0)),0) FROM revisions) +
      (SELECT coalesce(sum(length(bytes)+octet_length(metadata)),0) FROM assets) +
      (SELECT coalesce(sum(octet_length(payload)),0) FROM assessments) +
      (SELECT coalesce(sum(octet_length(payload)),0) FROM threads) +
      (SELECT coalesce(sum(octet_length(payload)),0) FROM suggestions) +
      (SELECT coalesce(sum(size),0) FROM uploads) AS used`,
      )
      .get()!;
    if ((usage.used as bigint) > BigInt(LIMITS.archiveBytes))
      throw refusal(
        "archive_capacity",
        "deliverable archive capacity is exhausted; remove retained files or discard uploads",
      );
  }

  #reply(row: Row): CommandReply | undefined {
    if (row.reply === null) return undefined;
    return admitReply(json(row.reply));
  }

  async command(
    original: Original,
    signal: AbortSignal,
    prepare: (id: string) => Promise<() => unknown> | (() => unknown),
    capacity: "ordinary" | "reclaim" = "ordinary",
  ): Promise<unknown> {
    signal.throwIfAborted();
    if (
      Buffer.byteLength(original.input) >
      LIMITS.inputBytes + LIMITS.chunkBytes
    )
      throw refusal(
        "input_capacity",
        "original input exceeds the deliverable command capacity",
      );
    const admission = this.#db.transaction(() => {
      const previous = this.#db
        .prepare("SELECT * FROM commands WHERE id=?")
        .get(original.id);
      if (previous) {
        if (
          previous.kind !== original.kind ||
          previous.method !== original.method ||
          previous.digest !== original.inputDigest ||
          previous.invocation !== canonicalJSON(original.invocation)
        )
          conflict();
        const reply = this.#reply(previous);
        if (!reply)
          throw new Error(
            "deliverables: original command outcome is unconfirmed; never replay it",
          );
        return { fresh: false as const, reply };
      }
      // Settled receipts must remain retrievable after their files are removed.
      // Only unresolved work occupies admission slots; cleanup reserves the last.
      const pending = this.#db
        .prepare("SELECT count(*) AS n FROM commands WHERE reply IS NULL")
        .get()!.n as bigint;
      if (
        pending >=
        BigInt(LIMITS.pendingCommands - (capacity === "ordinary" ? 1 : 0))
      )
        throw refusal(
          "receipt_capacity",
          "too many pending deliverable operations",
        );
      this.#db
        .prepare(
          "INSERT INTO commands(id,kind,method,digest,invocation) VALUES(?,?,?,?,?)",
        )
        .run(
          original.id,
          original.kind,
          original.method,
          original.inputDigest,
          canonicalJSON(original.invocation),
        );
      return { fresh: true as const };
    });
    if (!admission.fresh) return decodeReply(admission.reply);
    try {
      const publish = await prepare(original.id);
      // Preparation returned without publishing a revision. Cancellation here
      // has a definite, replayable outcome even for a renderer-backed command.
      signal.throwIfAborted();
      return decodeReply(
        this.#db.transaction(() => {
          const value = publish();
          const reply: CommandReply = { value };
          this.#settle(original.id, reply);
          this.#capacity();
          return reply;
        }),
      );
    } catch (cause) {
      // A publication commits together with its receipt, so a command that
      // failed has published nothing.
      const outcome = failedCommand(cause, signal);
      this.#db.transaction(() =>
        this.#settle(original.id, {
          failure: { code: outcome.code, message: outcome.message },
        }),
      );
      throw outcome;
    }
  }

  #settle(id: string, reply: CommandReply): void {
    const result = this.#db
      .prepare("UPDATE commands SET reply=? WHERE id=? AND reply IS NULL")
      .run(encodeReply(reply), id);
    if (result.changes !== 1n)
      throw new Error(
        "deliverables: command settlement requires its pending admission",
      );
  }

  // Returns undefined for a command the archive never admitted.
  receipt(
    request: ReceiptRequest,
    kind: Original["kind"],
  ): { readonly reply?: CommandReply } | undefined {
    const row = this.#db
      .prepare("SELECT * FROM commands WHERE id=?")
      .get(request.id);
    if (!row) return undefined;
    if (
      row.method !== request.method ||
      row.kind !== kind ||
      row.digest !== request.inputDigest
    )
      conflict();
    return { reply: this.#reply(row) };
  }

  document(id: string): Document {
    const row = this.#db
      .prepare("SELECT header FROM documents WHERE id=?")
      .get(id);
    if (!row) throw refusal("document_not_found", "deliverable was not found");
    const owner = new Document(json(row.header) as Header);
    if (owner.snapshot().id !== id)
      throw new Error("deliverables: document identity is corrupt");
    return owner;
  }

  revisionInspection(documentId: string, id: string): unknown {
    const row = this.#db
      .prepare("SELECT inspection FROM revisions WHERE document_id=? AND id=?")
      .get(documentId, id);
    if (!row)
      throw refusal(
        "revision_not_found",
        "native revision was not found in this deliverable",
      );
    return json(row.inspection);
  }

  revision(
    documentId: string,
    id: string,
  ): {
    metadata: Revision;
    bytes: Uint8Array;
    inspection: unknown;
    processing?: unknown;
  } {
    const row = this.#db
      .prepare("SELECT * FROM revisions WHERE document_id=? AND id=?")
      .get(documentId, id);
    if (!row)
      throw refusal(
        "revision_not_found",
        "native revision was not found in this deliverable",
      );
    const metadata = schemas.revision.parse(json(row.metadata));
    const content = bytes(row.bytes);
    if (
      metadata.id !== id ||
      metadata.documentId !== documentId ||
      metadata.size !== content.byteLength ||
      metadata.sha256 !== digest(content) ||
      metadata.native.id !== id ||
      metadata.native.sha256 !== metadata.sha256 ||
      metadata.native.size !== metadata.size
    )
      throw new Error(
        "deliverables: native revision identity or bytes are corrupt",
      );
    return {
      metadata,
      bytes: content,
      inspection: json(row.inspection),
      ...(row.processing === null ? {} : { processing: json(row.processing) }),
    };
  }

  createDocument(
    prepared: PreparedRevision,
    title: string,
    project?: string,
  ): Revision {
    this.#writing();
    const header = Document.create(
      title,
      prepared.metadata,
      project,
    ).snapshot();
    if (
      (this.#db.prepare("SELECT count(*) AS n FROM documents").get()!
        .n as bigint) >= BigInt(LIMITS.documents)
    )
      throw refusal(
        "document_capacity",
        "retained deliverable capacity is exhausted",
      );
    this.#db
      .prepare("INSERT INTO documents(id,header) VALUES(?,?)")
      .run(header.id, canonicalJSON(header));
    return this.#storeRevision(prepared);
  }

  reviseDocument(prepared: PreparedRevision): Revision {
    this.#writing();
    const header = this.document(prepared.metadata.documentId)
      .revise(prepared.metadata)
      .snapshot();
    this.#db
      .prepare("UPDATE documents SET header=? WHERE id=?")
      .run(canonicalJSON(header), header.id);
    return this.#storeRevision(prepared);
  }

  #storeRevision({
    metadata,
    bytes: content,
    inspection,
    processing,
  }: PreparedRevision): Revision {
    if (
      metadata.size !== content.byteLength ||
      metadata.sha256 !== digest(content)
    )
      throw new Error(
        "deliverables: publication differs from admitted native bytes",
      );
    const count = this.#db.prepare("SELECT count(*) AS n FROM revisions").get()!
      .n as bigint;
    if (count >= BigInt(LIMITS.revisions))
      throw refusal(
        "revision_capacity",
        "retained revision capacity is exhausted",
      );
    this.#db
      .prepare(
        "INSERT INTO revisions(id,document_id,metadata,bytes,inspection,processing) VALUES(?,?,?,?,?,?)",
      )
      .run(
        metadata.id,
        metadata.documentId,
        canonicalJSON(metadata),
        content,
        retainedJSON(inspection),
        processing === undefined ? null : retainedJSON(processing),
      );
    return metadata;
  }

  list(before: string | undefined, limit: number, project: string | undefined) {
    const cursor = before
      ? this.#db
          .prepare("SELECT sequence FROM documents WHERE id=?")
          .get(before)
      : undefined;
    if (before && !cursor)
      throw refusal(
        "cursor_not_found",
        "deliverable cursor is no longer retained",
      );
    const rows = this.#db
      .prepare(
        `SELECT header,
      (SELECT count(*) FROM threads WHERE document_id=documents.id AND status='open') AS opened,
      (SELECT count(*) FROM suggestions WHERE document_id=documents.id AND status='pending') AS pending
      FROM documents WHERE sequence < ? AND (? IS NULL OR json_extract(header,'$.project')=?)
      ORDER BY sequence DESC LIMIT ?`,
      )
      .all(
        cursor?.sequence ?? Number.MAX_SAFE_INTEGER,
        project ?? null,
        project ?? null,
        limit + 1,
      );
    const entries = rows.slice(0, limit).map((row) => ({
      ...schemas.header.parse(json(row.header)),
      openThreads: Number(row.opened),
      pendingSuggestions: Number(row.pending),
    }));
    return {
      entries,
      ...(rows.length > limit ? { next: entries.at(-1)!.id } : {}),
    };
  }

  history(
    documentId: string,
    before: string | undefined,
    limit: number,
  ): { entries: Revision[]; next?: string } {
    this.document(documentId);
    const cursor = before
      ? this.#db
          .prepare(
            "SELECT sequence FROM revisions WHERE id=? AND document_id=?",
          )
          .get(before, documentId)
      : undefined;
    if (before && !cursor)
      throw refusal(
        "cursor_not_found",
        "revision cursor was not found in this deliverable",
      );
    const rows = cursor
      ? this.#db
          .prepare(
            "SELECT metadata FROM revisions WHERE document_id=? AND sequence < ? ORDER BY sequence DESC LIMIT ?",
          )
          .all(documentId, cursor.sequence!, limit + 1)
      : this.#db
          .prepare(
            "SELECT metadata FROM revisions WHERE document_id=? ORDER BY sequence DESC LIMIT ?",
          )
          .all(documentId, limit + 1);
    const entries = rows
      .slice(0, limit)
      .map((row) => schemas.revision.parse(json(row.metadata)));
    return {
      entries,
      ...(rows.length > limit ? { next: entries.at(-1)!.id } : {}),
    };
  }

  // Threads and suggestions page newest first within one document.
  #page<T extends { id: string }>(
    table: AnnotationTable,
    documentId: string,
    status: string | undefined,
    before: string | undefined,
    limit: number,
    parse: (value: unknown) => T,
  ): { entries: T[]; next?: string } {
    this.document(documentId);
    const cursor = before
      ? this.#db
          .prepare(`SELECT sequence FROM ${table} WHERE id=? AND document_id=?`)
          .get(before, documentId)
      : undefined;
    if (before && !cursor)
      throw refusal(
        "cursor_not_found",
        "cursor was not found in this deliverable",
      );
    const rows = this.#db
      .prepare(
        `SELECT payload FROM ${table} WHERE document_id=? AND (? IS NULL OR status=?) AND sequence < ? ORDER BY sequence DESC LIMIT ?`,
      )
      .iterate(
        documentId,
        status ?? null,
        status ?? null,
        cursor ? cursor.sequence! : Number.MAX_SAFE_INTEGER,
        limit + 1,
      );
    const entries: T[] = [];
    let size = 0;
    for (const row of rows) {
      size += Buffer.byteLength(text(row.payload));
      // A full-size suggestion must fit by itself. Stop before combining a
      // page of such records into a response larger than the transport frame.
      if (
        entries.length === limit ||
        (entries.length > 0 && size > LIMITS.inputBytes)
      )
        return { entries, next: entries.at(-1)!.id };
      entries.push(parse(json(row.payload)));
    }
    return { entries };
  }

  threads(
    documentId: string,
    status: ThreadValue["status"] | undefined,
    before: string | undefined,
    limit: number,
  ) {
    return this.#page("threads", documentId, status, before, limit, (value) =>
      schemas.thread.parse(value),
    );
  }

  suggestions(
    documentId: string,
    status: SuggestionValue["status"] | undefined,
    before: string | undefined,
    limit: number,
  ) {
    return this.#page(
      "suggestions",
      documentId,
      status,
      before,
      limit,
      (value) => schemas.suggestion.parse(value),
    );
  }

  addSuggestion(value: PendingSuggestion): PendingSuggestion {
    this.#writing();
    this.document(value.documentId);
    const count = this.#db
      .prepare("SELECT count(*) AS n FROM suggestions WHERE document_id=?")
      .get(value.documentId)!.n as bigint;
    if (count >= BigInt(LIMITS.suggestions))
      throw refusal(
        "suggestion_capacity",
        "the deliverable holds its maximum number of suggestions",
      );
    this.#db
      .prepare("INSERT INTO suggestions(payload) VALUES(?)")
      .run(canonicalJSON(value));
    return value;
  }

  #suggestion(documentId: string, id: string) {
    const row = this.#db
      .prepare("SELECT payload FROM suggestions WHERE document_id=? AND id=?")
      .get(documentId, id);
    if (!row)
      throw refusal(
        "suggestion_not_found",
        "suggestion was not found in this deliverable",
      );
    return schemas.suggestion.parse(json(row.payload));
  }

  // A link describes an unchanged operation, never a best-effort match after
  // rebase. The revision, verified links and command receipt share one commit.
  recordPublication(
    revision: Revision,
    operationsJSON: string,
    adopted: AdoptedEdit[],
  ) {
    this.#writing();
    const edits = (parseJSON(operationsJSON) as { operations: unknown[] })
      .operations;
    const positions = new Set<number>();
    for (const [id, links] of Map.groupBy(adopted, (link) => link.suggestion)) {
      const suggestion = this.#suggestion(revision.documentId, id);
      if (
        suggestion.status !== "adopted" ||
        suggestion.revision !== revision.parent ||
        suggestion.publication
      )
        throw refusal(
          "invalid_suggestion",
          "the suggestion does not belong to this draft",
        );
      const offered = (
        parseJSON(suggestion.operationsJSON) as { operations: unknown[] }
      ).operations;
      const choices = new Set<number>();
      for (const { position, choice } of links) {
        if (
          positions.has(position) ||
          choices.has(choice) ||
          !suggestion.chosen.includes(choice) ||
          position >= edits.length ||
          canonicalJSON(edits[position]) !== canonicalJSON(offered[choice])
        )
          throw refusal(
            "invalid_suggestion",
            "the saved edit differs from the adopted operation",
          );
        positions.add(position);
        choices.add(choice);
      }
      this.#db
        .prepare(
          "UPDATE suggestions SET payload=? WHERE document_id=? AND id=?",
        )
        .run(
          canonicalJSON({
            ...suggestion,
            publication: {
              revision: revision.id,
              choices: [...choices].sort((a, b) => a - b),
            },
          }),
          revision.documentId,
          id,
        );
    }
  }

  // Only a pending suggestion settles, once.
  settleSuggestion(
    documentId: string,
    id: string,
    outcome: SettledSuggestion["status"],
    chosen: number[],
    at: string,
  ): SettledSuggestion {
    this.#writing();
    const current = this.#suggestion(documentId, id);
    if (current.status !== "pending")
      throw refusal(
        "suggestion_state",
        `the suggestion is already ${current.status}`,
      );
    const { operations } = parseJSON(current.operationsJSON) as {
      operations: unknown[];
    };
    if (
      (outcome === "adopted") !== chosen.length > 0 ||
      chosen.some(
        (index, position) =>
          index >= operations.length ||
          (position > 0 && index <= chosen[position - 1]!),
      )
    )
      throw refusal(
        "invalid_suggestion",
        "choose distinct operations in their original order for adoption only",
      );
    const value = schemas.settledSuggestion.parse({
      chosen,
      ...current,
      status: outcome,
      settledAt: at,
    });
    this.#db
      .prepare("UPDATE suggestions SET payload=? WHERE document_id=? AND id=?")
      .run(canonicalJSON(value), documentId, id);
    return value;
  }

  thread(documentId: string, id: string): Thread {
    const row = this.#db
      .prepare("SELECT payload FROM threads WHERE document_id=? AND id=?")
      .get(documentId, id);
    if (!row)
      throw refusal(
        "thread_not_found",
        "comment thread was not found in this deliverable",
      );
    return new Thread(json(row.payload));
  }

  openThread(thread: Thread): ThreadValue {
    this.#writing();
    const value = thread.snapshot();
    this.document(value.documentId);
    const count = this.#db
      .prepare("SELECT count(*) AS n FROM threads WHERE document_id=?")
      .get(value.documentId)!.n as bigint;
    if (count >= BigInt(LIMITS.threads))
      throw refusal(
        "thread_capacity",
        "the deliverable holds its maximum number of comment threads",
      );
    this.#db
      .prepare("INSERT INTO threads(payload) VALUES(?)")
      .run(canonicalJSON(value));
    return value;
  }

  saveThread(thread: Thread): ThreadValue {
    this.#writing();
    const value = thread.snapshot();
    this.#db
      .prepare("UPDATE threads SET payload=? WHERE document_id=? AND id=?")
      .run(canonicalJSON(value), value.documentId, value.id);
    return value;
  }

  assessments(documentId: string, revisionId: string): Assessment[] {
    return this.#db
      .prepare(
        "SELECT payload FROM assessments WHERE document_id=? AND revision_id=? ORDER BY sequence",
      )
      .all(documentId, revisionId)
      .map((row) => schemas.assessment.parse(json(row.payload)));
  }

  assess(
    documentId: string,
    value: Assessment,
    assets: Array<{ metadata: Asset; bytes: Uint8Array }>,
  ): Assessment {
    this.#writing();
    const source = this.revision(documentId, value.revision);
    if (
      source.metadata.sha256 !== value.sourceSha256 ||
      this.assessments(documentId, value.revision).length >= LIMITS.assessments
    )
      throw refusal(
        "assessment_capacity",
        "source identity differs or retained assessment capacity is exhausted",
      );
    for (const asset of assets)
      this.addAsset(documentId, value.revision, asset.metadata, asset.bytes);
    schemas.assessment.parse(value);
    this.#db
      .prepare(
        "INSERT INTO assessments(id,document_id,revision_id,payload) VALUES(?,?,?,?)",
      )
      .run(value.id, documentId, value.revision, canonicalJSON(value));
    return value;
  }

  addAsset(
    documentId: string,
    revisionId: string,
    metadata: Asset,
    content: Uint8Array,
  ): Asset {
    this.#writing();
    schemas.asset.parse(metadata);
    if (
      metadata.size !== content.byteLength ||
      metadata.sha256 !== digest(content)
    )
      throw new Error(
        "deliverables: derivative asset bytes differ from their identity",
      );
    this.#db
      .prepare(
        "INSERT INTO assets(id,document_id,revision_id,metadata,bytes) VALUES(?,?,?,?,?)",
      )
      .run(
        metadata.id,
        documentId,
        revisionId,
        canonicalJSON(metadata),
        content,
      );
    return metadata;
  }

  asset(id: string): { metadata: Asset; bytes: Uint8Array } {
    const source = this.#db
      .prepare("SELECT document_id FROM revisions WHERE id=?")
      .get(id);
    if (source) {
      const revision = this.revision(text(source.document_id), id);
      return { metadata: revision.metadata.native, bytes: revision.bytes };
    }
    const row = this.#db
      .prepare("SELECT metadata,bytes FROM assets WHERE id=?")
      .get(id);
    if (!row)
      throw refusal(
        "asset_not_found",
        "deliverable asset is no longer retained",
      );
    const metadata = schemas.asset.parse(json(row.metadata));
    const content = bytes(row.bytes);
    if (
      metadata.id !== id ||
      metadata.size !== content.byteLength ||
      metadata.sha256 !== digest(content)
    )
      throw new Error("deliverables: derivative bytes or identity are corrupt");
    return { metadata, bytes: content };
  }

  chunk(
    id: string,
    offset: number,
    length: number,
  ): { metadata: Asset; bytes: Uint8Array } {
    const rows = this.#db
      .prepare(
        "SELECT json_extract(metadata,'$.native') AS metadata,length(bytes) AS size,substr(bytes,?,?) AS bytes FROM revisions WHERE id=? UNION ALL SELECT metadata,length(bytes) AS size,substr(bytes,?,?) AS bytes FROM assets WHERE id=?",
      )
      .all(offset + 1, length, id, offset + 1, length, id);
    if (!rows.length)
      throw refusal(
        "asset_not_found",
        "deliverable asset is no longer retained",
      );
    if (rows.length !== 1)
      throw new Error("deliverables: asset identity has competing byte owners");
    const row = rows[0]!;
    const metadata = schemas.asset.parse(json(row.metadata));
    if (metadata.id !== id || BigInt(metadata.size) !== row.size)
      throw new Error(
        "deliverables: chunk metadata differs from its byte owner",
      );
    if (offset > metadata.size)
      throw refusal(
        "download_offset",
        "download offset exceeds the exact asset size",
      );
    const content = bytes(row.bytes);
    if (content.byteLength !== Math.min(length, metadata.size - offset))
      throw new Error("deliverables: immutable asset chunk is incomplete");
    return { metadata, bytes: content };
  }

  #uploadMetadata(row: Row) {
    const metadata = schemas.uploaded.parse({
      id: text(row.id),
      sha256: text(row.digest),
      size: Number(row.size),
      received: Number(row.received),
    });
    if (metadata.received > metadata.size)
      throw new Error(
        "deliverables: staging upload exceeds its declared capacity",
      );
    return metadata;
  }

  #uploadHeader(id: string) {
    const row = this.#db.prepare(uploadHeaders + " WHERE u.id=?").get(id);
    if (!row)
      throw refusal("upload_not_found", "staging upload is no longer retained");
    return this.#uploadMetadata(row);
  }

  upload(id: string) {
    const metadata = this.#uploadHeader(id);
    const content = new Uint8Array(metadata.received);
    let received = 0;
    for (const row of this.#db
      .prepare(
        "SELECT offset,bytes FROM upload_chunks WHERE upload_id=? ORDER BY offset",
      )
      .iterate(id)) {
      if (Number(row.offset) !== received)
        throw new Error("deliverables: staged chunks contain a gap");
      const chunk = bytes(row.bytes);
      content.set(chunk, received);
      received += chunk.byteLength;
    }
    return { metadata, bytes: content };
  }

  uploads() {
    return this.#db
      .prepare(uploadHeaders + " ORDER BY u.rowid")
      .all()
      .map((row) => this.#uploadMetadata(row));
  }

  beginUpload(id: string, size: number, hash: string) {
    this.#writing();
    if (this.uploads().length >= LIMITS.uploads)
      throw refusal(
        "upload_capacity",
        "discard a staging upload before starting another",
      );
    this.#db
      .prepare("INSERT INTO uploads(id,size,digest) VALUES(?,?,?)")
      .run(id, size, hash);
    return this.#uploadHeader(id);
  }

  appendUpload(id: string, offset: number, content: Uint8Array) {
    this.#writing();
    const current = this.#uploadHeader(id);
    if (current.received !== offset)
      throw refusal(
        "upload_offset",
        "upload offset differs from its acknowledged bytes",
      );
    if (
      !content.byteLength ||
      content.byteLength > LIMITS.chunkBytes ||
      offset + content.byteLength > current.size
    )
      throw refusal(
        "upload_capacity",
        "chunk exceeds its declared upload capacity",
      );
    this.#db
      .prepare(
        "INSERT INTO upload_chunks(upload_id,offset,bytes) VALUES(?,?,?)",
      )
      .run(id, offset, content);
    return this.#uploadHeader(id);
  }

  discardUpload(id: string): boolean {
    this.#writing();
    if (
      this.#db.prepare("DELETE FROM uploads WHERE id=?").run(id).changes !== 1n
    )
      throw refusal("upload_not_found", "staging upload is no longer retained");
    return true;
  }

  remove(id: string, expected: string): boolean {
    this.#writing();
    this.document(id).requireHead(expected);
    if (
      this.#db.prepare("DELETE FROM documents WHERE id=?").run(id).changes !==
      1n
    )
      throw new Error("deliverables: document removal is unconfirmed");
    return true;
  }

  close(): void {
    this.#db.close();
  }
}
