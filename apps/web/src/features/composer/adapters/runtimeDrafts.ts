import type { SessionModel } from "@flame/runtime-client/wire";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import type { ComposerPersistenceState } from "@/features/composer/application/state";
import { Composer } from "@/features/composer/domain/composer";
import { ComposerDraft } from "@/features/composer/domain/composerDraft";
import type { DraftDatabase } from "./draftDatabase";

export interface ComposerState {
  composer: Composer;
  unassignedModel: SessionModel | undefined;
  persistenceState: ComposerPersistenceState;
  pendingInputDeliveries: ReadonlyMap<string, InputDeliveryClaim>;
  /** What waits to go out. Any change to the draft makes it another draft, which does not. */
  heldDraft: ComposerDraft | null;
}

export interface InputDeliveryClaim {
  readonly detachedDraft?: ComposerDraft;
}

/**
 * The session draft a state change authors. A replaced draft is new text even
 * when it reads the same, so it supersedes the stored draft.
 */
export interface DraftAuthoring {
  sessionId: string;
  text: "compared" | "replaced";
}

/** Whether a recovered draft is on screen, kept for its session, or came too late. */
export type DraftRecovery = "active" | "stored" | "retired";

const SAVED: ComposerPersistenceState = { status: "saved" };

export const newAttachmentId = () => crypto.randomUUID();

/** Nothing is saved any more until the reader retries or rescues the drafts. */
const isHalted = ({ status }: ComposerPersistenceState) =>
  status === "failed" || status === "recovery-required";

/** The drafts that belong to one Runtime store. They are saved as they change. */
export class RuntimeDrafts {
  private current: ComposerState;
  // A failed or abandoned read returns to unread so it can be retried.
  private hydration: "unread" | "reading" | "loaded";
  private writing = false;
  private authored = false;
  private readonly textTouched = new Set<string>();
  private readonly dirty = new Map<string, ComposerDraft>();
  private readonly delivered = new Set<string>();
  private readonly transfers = new Map<string, { sessionId: string; acknowledge?: () => void }>();

  /** Without a store the drafts wait in memory for the Runtime to connect. */
  constructor(
    readonly runtimeStore: string | null,
    private readonly database: DraftDatabase,
    private readonly present: (drafts: RuntimeDrafts) => void,
  ) {
    this.hydration = runtimeStore === null ? "loaded" : "unread";
    this.current = {
      composer: Composer.empty(),
      unassignedModel: undefined,
      persistenceState: runtimeStore === null ? { status: "loading" } : SAVED,
      pendingInputDeliveries: new Map(),
      heldDraft: null,
    };
  }

  get state(): ComposerState {
    return this.current;
  }

  /** Whether a draft may be lost with this window. */
  get isUnconfirmed(): boolean {
    return this.dirty.size > 0 || isHalted(this.current.persistenceState);
  }

  /** What the reader can copy when the drafts cannot be saved. */
  recoveryRecord() {
    let { composer } = this.current;
    for (const [sessionId, { detachedDraft }] of this.current.pendingInputDeliveries) {
      if (detachedDraft) {
        composer = composer.recoverDraft(sessionId, detachedDraft, newAttachmentId) ?? composer;
      }
    }
    return {
      stored:
        this.runtimeStore === null ? undefined : this.database.recoveryRecords(this.runtimeStore),
      drafts: Object.fromEntries(composer.durableDrafts()),
    };
  }

  /** Changes the state and saves the drafts that the reader authors with it. */
  publish(
    change: Partial<ComposerState> | ((state: ComposerState) => Partial<ComposerState>),
    ...authored: DraftAuthoring[]
  ) {
    const next = {
      ...this.current,
      ...(typeof change === "function" ? change(this.current) : change),
    };
    for (const authoring of authored) {
      next.persistenceState = this.author(authoring, next);
    }
    this.current = next;
    this.present(this);
    void this.flush();
  }

  /** Notes what has to be saved of an authored draft, and returns how saving stands then. */
  private author(
    { sessionId, text }: DraftAuthoring,
    next: ComposerState,
  ): ComposerPersistenceState {
    const before = this.current.composer.activate(sessionId).draft;
    const after = next.composer.activate(sessionId).draft;
    const textChanged = text === "replaced" || !before.hasSameDurableContent(after);
    if (!textChanged && before === after) return next.persistenceState;
    this.authored = true;
    const isSaved = textChanged && this.runtimeStore !== null;
    if (isSaved) {
      this.textTouched.add(sessionId);
      // A restart before the receipt must preserve both the submitted text
      // and any subsequent typing in the saved draft.
      const captured = next.pendingInputDeliveries.get(sessionId)?.detachedDraft;
      this.dirty.set(
        sessionId,
        captured ? after.prependRecoveredInput(captured, newAttachmentId) : after,
      );
    }
    const { persistenceState } = this.current;
    if (persistenceState.status === "failed" && persistenceState.operation === "read") {
      return { status: "recovery-required", cause: persistenceState.cause };
    }
    // A new object renders the notice again, which reads the drafts it offers to copy.
    if (isHalted(persistenceState)) return { ...persistenceState };
    return isSaved && this.hydration === "loaded" ? { status: "pending" } : next.persistenceState;
  }

  /**
   * Puts input back into a session's draft. Input with an id arrives once,
   * however often it is handed over, and is acknowledged once it is saved.
   */
  recover(
    sessionId: string,
    input: DraftPart[],
    draftId?: string,
    acknowledge?: () => void,
  ): DraftRecovery {
    if (draftId) {
      if (this.delivered.has(draftId)) {
        const original = this.transfers.get(draftId);
        if (original && original.sessionId !== sessionId) return "retired";
        if (acknowledge) {
          acknowledge();
          this.transfers.delete(draftId);
        }
        return "stored";
      }
      if (this.transfers.has(draftId)) return "stored";
      if (this.hydration !== "loaded") return "retired";
    }
    const composer = this.current.composer.recoverDraft(
      sessionId,
      ComposerDraft.fromInput(input, newAttachmentId, !!draftId),
      newAttachmentId,
    );
    if (!composer) return "retired";
    if (draftId) {
      if (acknowledge && this.runtimeStore !== null) {
        this.transfers.set(draftId, { sessionId, acknowledge });
      } else {
        this.delivered.add(draftId);
      }
    }
    this.publish({ composer }, { sessionId, text: "replaced" });
    if (this.runtimeStore === null) acknowledge?.();
    return this.current.composer.activeSessionId === sessionId ? "active" : "stored";
  }

  /** Reads the saved drafts the first time these are shown. A failed read waits for the reader. */
  load() {
    if (this.hydration === "unread" && this.current.persistenceState.status === "saved") {
      void this.hydrate();
    }
  }

  retry() {
    const { persistenceState } = this.current;
    if (persistenceState.status !== "failed") return;
    if (persistenceState.operation === "read") {
      void this.hydrate();
    } else {
      this.report({ status: "pending", retrying: true });
      void this.flush();
    }
  }

  private report(persistenceState: ComposerPersistenceState) {
    this.current = { ...this.current, persistenceState };
    this.present(this);
  }

  private async flush() {
    if (
      this.runtimeStore === null ||
      this.hydration !== "loaded" ||
      this.writing ||
      !this.dirty.size ||
      isHalted(this.current.persistenceState)
    ) {
      return;
    }
    this.writing = true;
    const batch = new Map(this.dirty);
    try {
      // Persist the handoff id with the editor checkpoint. A crash between
      // this commit and journal cleanup cannot insert the same draft twice.
      const transfers = [...this.transfers].filter(([, item]) => batch.has(item.sessionId));
      const delivered = new Map<string, string[]>();
      for (const [id, { sessionId }] of transfers) {
        delivered.set(sessionId, [...(delivered.get(sessionId) ?? []), id]);
      }
      await this.database.write(this.runtimeStore, batch, delivered);
      for (const [id, { acknowledge }] of transfers) {
        this.delivered.add(id);
        if (!acknowledge) continue;
        acknowledge();
        this.transfers.delete(id);
      }
      for (const [session, draft] of batch) {
        if (this.dirty.get(session) === draft) this.dirty.delete(session);
      }
      this.report(this.dirty.size ? { status: "pending" } : SAVED);
    } catch (cause) {
      this.report({ status: "failed", operation: "save", cause });
    } finally {
      this.writing = false;
    }
    if (this.current.persistenceState.status === "pending") void this.flush();
  }

  private async hydrate() {
    if (this.runtimeStore === null || this.hydration === "reading") return;
    this.hydration = "reading";
    this.report({ status: "loading" });
    try {
      const { drafts, delivered } = await this.database.read(this.runtimeStore);
      this.hydration = "loaded";
      // Until the original command is acknowledged a subsequent edit
      // must keep the handoff marker in the saved revision.
      for (const [id, sessionId] of delivered) {
        this.delivered.add(id);
        this.transfers.set(id, { sessionId });
      }
      this.current = {
        ...this.current,
        composer: this.current.composer.hydrateDrafts(drafts, this.textTouched),
      };
      this.report(this.dirty.size ? { status: "pending" } : SAVED);
      void this.flush();
    } catch (cause) {
      this.report(
        this.authored
          ? { status: "recovery-required", cause }
          : { status: "failed", operation: "read", cause },
      );
    } finally {
      if (this.hydration === "reading") this.hydration = "unread";
    }
  }
}
