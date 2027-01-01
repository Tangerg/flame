import {
  Commands,
  Database,
  JSONColumn,
  readPage,
  type Page,
  type PageRequest,
} from "@flame/backend-sdk/sqlite";
import { z } from "zod";
import {
  schemas,
  type Asset,
  type Revision,
  type SuggestionValue,
  type ThreadValue,
} from "../contracts/capability";
import { inspectionSchema } from "../contracts/content";
import { processingSchema } from "../contracts/evidence";
import { LIMITS } from "../contracts/limits";
import { Annotations } from "./annotations";
import { recordedAssessment, type RecordedAssessment } from "./assessment";
import { Chunks } from "./chunks";
import { Document } from "./document";
import { refusal } from "./refusal";
import { Uploads } from "./uploads";

// What was found out about the content of a revision when it was published.
const evidenceSchema = z.strictObject({
  inspection: inspectionSchema,
  processing: processingSchema.optional(),
});
export type Evidence = z.infer<typeof evidenceSchema>;

export interface PreparedRevision {
  readonly revision: Revision;
  readonly bytes: Uint8Array;
  readonly evidence: Evidence;
}

export interface AssetFile {
  readonly asset: Asset;
  readonly bytes: Uint8Array;
}

function column<T>(name: string, schema: z.ZodType<T>): JSONColumn<T> {
  return new JSONColumn(name, z.toJSONSchema(schema));
}

const HEADER = column("header", schemas.header);
const REVISION = column("revision", schemas.revision);
const EVIDENCE = column("evidence", evidenceSchema);
const ASSET = column("asset", schemas.asset);
const ASSESSMENT = column("assessment", recordedAssessment);
const THREAD = column("thread", schemas.thread);
const SUGGESTION = column("suggestion", schemas.suggestion);

const SCHEMA = [
  Commands.schema,
  `CREATE TABLE documents (
    sequence INTEGER PRIMARY KEY,
    ${HEADER.definition},
    id ${HEADER.member("id")} NOT NULL UNIQUE,
    project ${HEADER.member("project")}
  )`,
  `CREATE TABLE revisions (
    sequence INTEGER PRIMARY KEY,
    ${REVISION.definition},
    id ${REVISION.member("id")} NOT NULL UNIQUE,
    document_id ${REVISION.member("documentId")} NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    ${EVIDENCE.definition}
  )`,
  `CREATE TABLE assets (
    ${ASSET.definition},
    id ${ASSET.member("id")} NOT NULL UNIQUE,
    revision_id TEXT NOT NULL REFERENCES revisions(id) ON DELETE CASCADE
  )`,
  Chunks.schema("asset_chunks", "assets"),
  `CREATE TABLE assessments (
    sequence INTEGER PRIMARY KEY,
    ${ASSESSMENT.definition},
    id ${ASSESSMENT.member("id")} NOT NULL UNIQUE,
    revision_id ${ASSESSMENT.member("revision")} NOT NULL REFERENCES revisions(id) ON DELETE CASCADE
  )`,
  ...Annotations.schema("threads", THREAD),
  ...Annotations.schema("suggestions", SUGGESTION),
  ...Uploads.schema,
];

// An upload counts with its whole size from the start.
const USED = `SELECT
  (SELECT coalesce(sum(octet_length(revision)+octet_length(evidence)),0) FROM revisions) +
  (SELECT coalesce(sum(length(bytes)),0) FROM asset_chunks) +
  (SELECT coalesce(sum(octet_length(assessment)),0) FROM assessments) +
  (SELECT coalesce(sum(octet_length(thread)),0) FROM threads) +
  (SELECT coalesce(sum(octet_length(suggestion)),0) FROM suggestions) +
  (SELECT coalesce(sum(size),0) FROM uploads) AS used`;

export class Archive {
  readonly commands: Commands;
  readonly uploads: Uploads;
  readonly threads: Annotations<ThreadValue>;
  readonly suggestions: Annotations<SuggestionValue>;
  readonly #db: Database;
  readonly #chunks: Chunks;

  constructor(path: string) {
    const db = Database.open(path, SCHEMA, [
      "foreign_keys=ON",
      "auto_vacuum=FULL",
    ]);
    this.#db = db;
    this.#chunks = new Chunks(db, "asset_chunks");
    this.commands = new Commands(db);
    this.uploads = new Uploads(db);
    this.threads = new Annotations(db, "threads", THREAD, () =>
      refusal(
        "thread_not_found",
        "comment thread was not found in this deliverable",
      ),
    );
    this.suggestions = new Annotations(db, "suggestions", SUGGESTION, () =>
      refusal(
        "suggestion_not_found",
        "suggestion was not found in this deliverable",
      ),
    );
  }

  /** Applies a change unless the archive would then hold too much. */
  change<T>(apply: () => T): T {
    const value = apply();
    if ((this.#db.prepare(USED).get()!.used as bigint) > LIMITS.archiveBytes) {
      throw refusal(
        "archive_capacity",
        "deliverable archive capacity is exhausted; remove retained files or discard uploads",
      );
    }
    return value;
  }

  document(id: string): Document {
    const row = this.#db
      .prepare("SELECT header FROM documents WHERE id=?")
      .get(id);
    if (!row) throw refusal("document_not_found", "deliverable was not found");
    return new Document(HEADER.from(row.header));
  }

  documents(project: string | undefined, page: PageRequest) {
    return readPage(
      this.#db,
      `SELECT sequence,header,octet_length(header) AS size,
        json_extract(revision,'$.author.origin') AS origin,
        json_extract(revision,'$.author.invocationId') AS invocation,
        json_extract(revision,'$.operation') AS operation,
        (SELECT count(*) FROM threads WHERE document_id=documents.id AND status='open') AS opened,
        (SELECT count(*) FROM suggestions WHERE document_id=documents.id AND status='pending') AS pending
      FROM documents
      JOIN (SELECT id AS revision_id, revision FROM revisions)
        ON revision_id=json_extract(header,'$.head')
      WHERE (? IS NULL OR project=?)`,
      [project ?? null, project ?? null],
      page,
      (row) => ({
        ...HEADER.from(row.header),
        ...(row.origin === "model" && {
          headCall: {
            invocationId: row.invocation as string,
            operation: row.operation as Revision["operation"],
          },
        }),
        openThreads: Number(row.opened),
        pendingSuggestions: Number(row.pending),
      }),
    );
  }

  revision(documentId: string, id: string): Revision {
    const row = this.#db
      .prepare("SELECT revision FROM revisions WHERE document_id=? AND id=?")
      .get(documentId, id);
    if (!row) {
      throw refusal(
        "revision_not_found",
        "native revision was not found in this deliverable",
      );
    }
    return REVISION.from(row.revision);
  }

  revisions(documentId: string, page: PageRequest): Page<Revision> {
    return readPage(
      this.#db,
      "SELECT sequence,revision,octet_length(revision) AS size FROM revisions WHERE document_id=?",
      [documentId],
      page,
      (row) => REVISION.from(row.revision),
    );
  }

  evidence({ id }: Revision): Evidence {
    return EVIDENCE.from(
      this.#db.prepare("SELECT evidence FROM revisions WHERE id=?").get(id)
        ?.evidence,
    );
  }

  assessments({ id }: Pick<Revision, "id">): RecordedAssessment[] {
    return this.#db
      .prepare(
        "SELECT assessment FROM assessments WHERE revision_id=? ORDER BY sequence",
      )
      .all(id)
      .map((row) => ASSESSMENT.from(row.assessment));
  }

  /** Publishes the first revision of a new deliverable. */
  create(
    prepared: PreparedRevision,
    title: string,
    project?: string,
  ): Revision {
    const document = Document.create(title, prepared.revision, project);
    this.#db
      .prepare("INSERT INTO documents(header) VALUES(?)")
      .run(HEADER.of(document.snapshot()));
    return this.#publish(prepared);
  }

  /** Publishes the next revision of a deliverable. */
  revise(prepared: PreparedRevision): Revision {
    const { documentId } = prepared.revision;
    const document = this.document(documentId).revise(prepared.revision);
    this.#db
      .prepare("UPDATE documents SET header=? WHERE id=?")
      .run(HEADER.of(document.snapshot()), documentId);
    return this.#publish(prepared);
  }

  #publish({ revision, bytes, evidence }: PreparedRevision): Revision {
    this.#db
      .prepare("INSERT INTO revisions(revision,evidence) VALUES(?,?)")
      .run(REVISION.of(revision), EVIDENCE.of(evidence));
    this.attach(revision.id, { asset: revision.native, bytes });
    return revision;
  }

  /** Keeps an assessment together with the files that it names. */
  assess(assessment: RecordedAssessment, files: readonly AssetFile[]): void {
    if (
      this.assessments({ id: assessment.revision }).length >= LIMITS.assessments
    ) {
      throw refusal(
        "assessment_capacity",
        "the revision holds its maximum number of renders and reviews",
      );
    }
    this.#db
      .prepare("INSERT INTO assessments(assessment) VALUES(?)")
      .run(ASSESSMENT.of(assessment));
    for (const file of files) {
      this.attach(assessment.revision, file);
    }
  }

  attach(revisionId: string, { asset, bytes }: AssetFile): Asset {
    this.#db
      .prepare("INSERT INTO assets(asset,revision_id) VALUES(?,?)")
      .run(ASSET.of(asset), revisionId);
    this.#chunks.write(asset.id, bytes);
    return asset;
  }

  asset(id: string): Asset {
    const row = this.#db.prepare("SELECT asset FROM assets WHERE id=?").get(id);
    if (!row) {
      throw refusal(
        "asset_not_found",
        "deliverable asset is no longer retained",
      );
    }
    return ASSET.from(row.asset);
  }

  bytes({ id }: Asset): Uint8Array {
    return this.#chunks.read(id);
  }

  /** The part of a file that begins at an offset. */
  chunk({ id }: Asset, offset: number): Uint8Array {
    const chunk = this.#chunks.at(id, offset);
    if (!chunk) {
      throw refusal(
        "download_offset",
        "continue a download at the next offset of its previous part",
      );
    }
    return chunk;
  }

  remove(id: string, expected: string): boolean {
    this.document(id).requireHead(expected);
    this.#db.prepare("DELETE FROM documents WHERE id=?").run(id);
    return true;
  }

  close(): void {
    this.#db.close();
  }
}
