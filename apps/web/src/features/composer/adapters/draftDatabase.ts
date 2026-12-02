import { z } from "zod";
import {
  type DurableComposerDraft,
  type ComposerDraft,
  type DurableDraftAttachment,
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
const attachmentRecord = z.discriminatedUnion("kind", [
  z
    .object({ kind: z.literal("text"), id: z.string().min(1), revision: z.string().min(1) })
    .strict(),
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
  return part.kind === "text" ? { kind: "text", id: part.id, revision: part.revision } : part;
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

  async read(runtimeStore: string): Promise<ReadonlyMap<string, DurableComposerDraft>> {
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
    for (const value of drafts) {
      const saved = draftRecord.parse(value);
      const restore = (part: StoredAttachment): DurableDraftAttachment => {
        if (part.kind === "reference") return part;
        const row = byRevision.get(part.revision);
        if (row?.session !== saved.session)
          throw new Error("saved draft text attachment is missing");
        return { ...part, text: row.text };
      };
      texts.set(saved.session, {
        content: DraftContent.of(saved.content),
        beforeEditor: saved.beforeEditor.map(restore),
        afterEditor: saved.afterEditor.map(restore),
      });
    }
    this.recovery.delete(runtimeStore);
    return texts;
  }

  async write(runtimeStore: string, drafts: ReadonlyMap<string, ComposerDraft>): Promise<void> {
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
              .filter((part) => part.kind === "text")
              .map((part) => part.revision),
          );
          // The chip keeps its identity when edited. Its immutable body revision
          // lets ordinary typing commit only the draft layout.
          for (const part of [...beforeEditor, ...afterEditor]) {
            if (part.kind === "text" && !previousRevisions.delete(part.revision)) {
              bodyStore.add({ runtimeStore, session, revision: part.revision, text: part.text });
            }
          }
          for (const revision of previousRevisions)
            bodyStore.delete([runtimeStore, session, revision]);
          if (content.isEmpty && !beforeEditor.length && !afterEditor.length)
            draftStore.delete([runtimeStore, session]);
          else
            draftStore.put({
              runtimeStore,
              session,
              content: content.segments,
              beforeEditor: beforeEditor.map(storedAttachment),
              afterEditor: afterEditor.map(storedAttachment),
            });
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
