import { z } from "zod";
import type { Content } from "@flame/runtime-client/wire";
import { validateWire } from "@flame/runtime-client/validation";
import type {
  DurableComposerDraft,
  ComposerDraft,
  DurableDraftAttachment,
} from "@/features/composer/domain/composerDraft";
import { DraftContent } from "@/features/composer/domain/draft";

const DATABASE = "flame.composer.ordered-drafts";
const VERSION = 1;
const DRAFT_STORE = "drafts";
const TEXT_STORE = "textAttachments";
const RUNTIME_STORE_INDEX = "runtimeStore";
const STORES = [DRAFT_STORE, TEXT_STORE];
const draftSegment = z.discriminatedUnion("kind", [
  z.object({ kind: z.literal("text"), text: z.string().min(1) }).strict(),
  z.object({ kind: z.literal("file"), path: z.string().min(1) }).strict(),
]);
const bodyIdentity = { id: z.string().min(1), revision: z.string().min(1) };
const attachmentRecord = z.discriminatedUnion("kind", [
  z.strictObject({
    ...bodyIdentity,
    kind: z.literal("image"),
    name: z.string().optional(),
    label: z.string().optional(),
    mime: z.string().min(1),
  }),
  z.strictObject({
    ...bodyIdentity,
    kind: z.literal("attachment"),
    label: z.string(),
    content: z.custom<Content>((value) => validateWire("Content", value).length === 0),
  }),
  z.object({ kind: z.literal("text"), ...bodyIdentity }).strict(),
  z
    .object({
      kind: z.literal("reference"),
      id: z.string().min(1),
      label: z.string().min(1),
      text: z.string().min(1),
    })
    .strict(),
]);
const draftRecord = z
  .object({
    runtimeStore: z.string().min(1),
    session: z.string(),
    content: z.array(draftSegment),
    deliveries: z.array(z.string().min(1)).min(1).optional(),
    beforeEditor: z.array(attachmentRecord),
    afterEditor: z.array(attachmentRecord),
  })
  .strict()
  .refine(({ beforeEditor, afterEditor }) => {
    const ids = [...beforeEditor, ...afterEditor].map((part) => part.id);
    return new Set(ids).size === ids.length;
  }, "saved draft repeats an attachment id");
type StoredAttachment = z.infer<typeof attachmentRecord>;

function storedAttachment(part: DurableDraftAttachment): StoredAttachment {
  if (part.kind === "reference") return part;
  const { id, revision, kind } = part;
  switch (kind) {
    case "text":
      return { kind, id, revision };
    case "image":
      return { kind, id, revision, name: part.name, label: part.label, mime: part.mime };
    case "attachment":
      return { kind, id, revision, label: part.label, content: part.content };
  }
}
const textBodyRecord = z
  .object({
    revision: z.string().min(1),
    runtimeStore: z.string().min(1),
    session: z.string(),
    text: z.string(),
  })
  .strict();

function requestResult<T>(request: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
}

function completion(transaction: IDBTransaction, failure: { cause?: unknown }): Promise<void> {
  return new Promise((resolve, reject) => {
    transaction.oncomplete = () => resolve();
    transaction.onerror = () => {
      failure.cause ??= transaction.error;
    };
    transaction.onabort = () =>
      reject(
        failure.cause ??
          transaction.error ??
          new DOMException("draft transaction aborted", "AbortError"),
      );
  });
}

/** Only transaction completion confirms a revision. Request success can still be rolled back. */
export class DraftDatabase {
  private readonly recovery = new Map<string, unknown>();
  recoveryRecords(runtimeStore: string): unknown {
    return structuredClone(this.recovery.get(runtimeStore));
  }
  private connection: Promise<IDBDatabase> | null = null;
  private closed = false;

  private open(): Promise<IDBDatabase> {
    if (this.closed) return Promise.reject(new Error("draft database is closed"));
    if (!this.connection) {
      this.connection = new Promise<IDBDatabase>((resolve, reject) => {
        const request = indexedDB.open(DATABASE, VERSION);
        let refused = false;
        request.onupgradeneeded = () => {
          const db = request.result;
          db.createObjectStore(DRAFT_STORE, {
            keyPath: [RUNTIME_STORE_INDEX, "session"],
          }).createIndex(RUNTIME_STORE_INDEX, RUNTIME_STORE_INDEX);
          db.createObjectStore(TEXT_STORE, {
            keyPath: [RUNTIME_STORE_INDEX, "session", "revision"],
          }).createIndex(RUNTIME_STORE_INDEX, RUNTIME_STORE_INDEX);
        };
        request.onblocked = () => {
          refused = true;
          reject(new Error("draft storage is blocked by another window"));
        };
        request.onerror = () => reject(request.error);
        request.onsuccess = () => {
          const db = request.result;
          if (refused || this.closed) {
            db.close();
            reject(new Error("draft database is closed"));
            return;
          }
          db.onversionchange = () => {
            db.close();
            this.connection = null;
          };
          resolve(db);
        };
      }).catch((cause: unknown) => {
        this.connection = null;
        throw cause;
      });
    }
    return this.connection;
  }

  async read(runtimeStore: string) {
    const db = await this.open();
    const transaction = db.transaction(STORES, "readonly");
    const done = completion(transaction, {});
    const [drafts, bodies] = await Promise.all([
      requestResult<unknown[]>(
        transaction.objectStore(DRAFT_STORE).index(RUNTIME_STORE_INDEX).getAll(runtimeStore),
      ),
      requestResult<unknown[]>(
        transaction.objectStore(TEXT_STORE).index(RUNTIME_STORE_INDEX).getAll(runtimeStore),
      ),
      done,
    ]);
    this.recovery.set(runtimeStore, { drafts, bodies });
    const byRevision = new Map(
      bodies.map((value) => {
        const body = textBodyRecord.parse(value);
        return [body.revision, body] as const;
      }),
    );
    const texts = new Map<string, DurableComposerDraft>();
    const delivered = new Map<string, string>();
    for (const value of drafts) {
      const saved = draftRecord.parse(value);
      for (const id of saved.deliveries ?? []) {
        if (delivered.has(id)) throw new Error("draft recovery id is not unique");
        delivered.set(id, saved.session);
      }
      const restore = (part: StoredAttachment): DurableDraftAttachment => {
        if (part.kind === "reference") return part;
        const row = byRevision.get(part.revision);
        if (row?.session !== saved.session) throw new Error("saved draft attachment is missing");
        if (part.kind === "text") return { ...part, text: row.text };
        if (part.kind === "image") return { ...part, status: "ready", data: row.text };
        return { ...part, data: row.text };
      };
      texts.set(saved.session, {
        content: DraftContent.of(saved.content),
        beforeEditor: saved.beforeEditor.map(restore),
        afterEditor: saved.afterEditor.map(restore),
      });
    }
    this.recovery.delete(runtimeStore);
    return { drafts: texts, delivered };
  }

  async write(
    runtimeStore: string,
    drafts: ReadonlyMap<string, ComposerDraft>,
    deliveries: ReadonlyMap<string, string[]>,
  ): Promise<void> {
    const db = await this.open();
    const transaction = db.transaction(STORES, "readwrite");
    const failure: { cause?: unknown } = {};
    const done = completion(transaction, failure);
    const draftStore = transaction.objectStore(DRAFT_STORE);
    const bodyStore = transaction.objectStore(TEXT_STORE);
    const abort = (cause: unknown) => {
      failure.cause = cause;
      transaction.abort();
    };
    for (const [session, draft] of drafts) {
      const { content, beforeEditor, afterEditor } = draft.durableContent();
      const request = draftStore.get([runtimeStore, session]);
      request.onsuccess = () => {
        try {
          const previous =
            request.result === undefined ? undefined : draftRecord.parse(request.result);
          const previousRevisions = new Set(
            (previous ? [...previous.beforeEditor, ...previous.afterEditor] : [])
              .filter((part) => part.kind !== "reference")
              .map((part) => part.revision),
          );
          // The chip keeps its identity when edited. Its immutable body revision
          // lets ordinary typing commit only the draft layout.
          for (const part of [...beforeEditor, ...afterEditor]) {
            if (part.kind !== "reference" && !previousRevisions.delete(part.revision)) {
              bodyStore.add({
                runtimeStore,
                session,
                revision: part.revision,
                text: part.kind === "text" ? part.text : part.data,
              });
            }
          }
          for (const revision of previousRevisions) {
            bodyStore.delete([runtimeStore, session, revision]);
          }
          if (
            content.isEmpty &&
            !beforeEditor.length &&
            !afterEditor.length &&
            !deliveries.has(session)
          ) {
            draftStore.delete([runtimeStore, session]);
          } else {
            draftStore.put({
              runtimeStore,
              session,
              content: content.segments,
              deliveries: deliveries.get(session),
              beforeEditor: beforeEditor.map(storedAttachment),
              afterEditor: afterEditor.map(storedAttachment),
            });
          }
        } catch (cause) {
          abort(cause);
        }
      };
    }
    await done;
  }

  close(): void {
    this.closed = true;
    void this.connection?.then(
      (db) => db.close(),
      () => undefined,
    );
  }
}
