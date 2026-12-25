import type { SessionModel } from "@flame/runtime-client/wire";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import { create } from "zustand";
import { fileToInputImage } from "@/features/composer/adapters/imageFiles";
import {
  DraftContent,
  type ComposerDraftReference,
  type ComposerReference,
  type ImageReadResult,
  type LeadingSlashCommandEdit,
} from "@/features/composer/domain/draft";
import {
  type ComposerPersistenceState,
  type ComposerSubmission,
} from "@/features/composer/application/state";
import { Composer } from "@/features/composer/domain/composer";
import { ComposerDraft } from "@/features/composer/domain/composerDraft";
import { DraftDatabase } from "@/features/composer/adapters/draftDatabase";
const SAVED: ComposerPersistenceState = { status: "saved" };

interface ComposerState {
  composer: Composer;
  unassignedModel: SessionModel | undefined;
  persistenceState: ComposerPersistenceState;
  pendingInputDeliveries: ReadonlyMap<string, InputDeliveryClaim>;
  /** What waits to go out. Any change to the draft makes it another draft, which does not. */
  heldDraft: ComposerDraft | null;
}

interface InputDeliveryClaim {
  readonly detachedDraft?: ComposerDraft;
}

export interface DraftCapture {
  current(): boolean;
  replace(input: DraftPart[]): boolean;
  recover(
    input: DraftPart[],
    policy: "preserveCurrent" | "replaceCaptured",
    draftId?: string,
    acknowledge?: () => void,
  ): "active" | "stored" | "retired";
}

interface ComposerActions {
  checkpoint(content: DraftContent): void;
  addReference(reference: ComposerReference): void;
  putReference(reference: ComposerDraftReference): void;
  removeReference(id: string): void;
  startFileReference(prefix: string): void;
  startSlashCommand(command?: string): void;
  editLeadingSlashCommand(command: string, edit: LeadingSlashCommandEdit): boolean;
  setUnassignedModel(model: SessionModel): void;
  clear(): void;
  takeBackSend(): boolean;
  captureSubmission(sessionId?: string): ComposerSubmission;
  replaceDraft(input: DraftPart[]): void;
  captureDraft(sessionId?: string): DraftCapture;
  addImageFiles(files: File[]): void;
  removeAttachment(id: string): void;
  addPaste(text: string): void;
  editTextAttachment(id: string, text: string): boolean;
  moveTextToEditor(id: string, text: string): void;
  moveDraft(from: string, to: string): void;
  loadSession(sessionId: string): void;
  discardSession(sessionId: string): void;
  historyPrev(): boolean;
  historyNext(): boolean;
}
interface RuntimeDrafts {
  readonly runtimeStore: string | null;
  state: ComposerState;
  // A failed or abandoned read returns to unread so it can be retried.
  hydration: "unread" | "reading" | "loaded";
  writing: boolean;
  authored: boolean;
  textTouched: Set<string>;
  dirty: Map<string, ComposerDraft>;
  delivered: Set<string>;
  transfers: Map<string, { sessionId: string; acknowledge?: () => void }>;
}
interface ImageRead {
  target: RuntimeDrafts;
  sessionId: string;
  id: string;
  file: File;
  controller: AbortController;
}

// The session draft a state change authors. A replaced draft is new text even
// when it reads the same, so it supersedes the stored draft.
interface DraftAuthoring {
  sessionId: string;
  text: "compared" | "replaced";
}

const newAttachmentId = () => crypto.randomUUID();

function inputDeliveries(
  state: ComposerState,
  sessionId: string,
  claim?: InputDeliveryClaim,
): ReadonlyMap<string, InputDeliveryClaim> {
  const deliveries = new Map(state.pendingInputDeliveries);
  if (claim) deliveries.set(sessionId, claim);
  else deliveries.delete(sessionId);
  return deliveries;
}

function recoverableDrafts(state: ComposerState) {
  let { composer } = state;
  for (const [sessionId, { detachedDraft }] of state.pendingInputDeliveries) {
    if (detachedDraft)
      composer =
        composer.recoverDraft(sessionId, detachedDraft, newAttachmentId)?.composer ?? composer;
  }
  return composer.durableDrafts();
}

export function createComposerStore() {
  const database = new DraftDatabase();
  const stores = new Map<string, RuntimeDrafts>();
  let storageGeneration: object = {};
  let disposed = false;
  const runtimeDrafts = (runtimeStore: string | null): RuntimeDrafts => ({
    runtimeStore,
    state: {
      composer: Composer.empty(),
      unassignedModel: undefined,
      persistenceState: runtimeStore === null ? { status: "loading" } : SAVED,
      pendingInputDeliveries: new Map(),
      heldDraft: null,
    },
    hydration: runtimeStore === null ? "loaded" : "unread",
    writing: false,
    authored: false,
    textTouched: new Set(),
    dirty: new Map(),
    delivered: new Set(),
    transfers: new Map(),
  });
  let current = runtimeDrafts(null);
  const reads: ImageRead[] = [];
  let activeRead: ImageRead | null = null;
  const persistenceListeners = new Set<() => void>();

  function present(owner: RuntimeDrafts) {
    if (disposed) return;
    if (owner === current) useComposerStore.setState(owner.state);
    for (const listener of persistenceListeners) listener();
  }
  function persistence(owner: RuntimeDrafts, state: ComposerPersistenceState) {
    owner.state = { ...owner.state, persistenceState: state };
    present(owner);
  }
  async function flush(owner: RuntimeDrafts) {
    if (
      disposed ||
      owner.runtimeStore === null ||
      owner.hydration !== "loaded" ||
      owner.writing ||
      !owner.dirty.size ||
      owner.state.persistenceState.status === "failed" ||
      owner.state.persistenceState.status === "recovery-required"
    )
      return;
    owner.writing = true;
    const batch = new Map(owner.dirty);
    try {
      // Persist the handoff id with the editor checkpoint. A crash between
      // this commit and journal cleanup cannot insert the same draft twice.
      const transfers = [...owner.transfers].filter(([, item]) => batch.has(item.sessionId));
      const delivered = new Map<string, string[]>();
      for (const [id, { sessionId }] of transfers)
        delivered.set(sessionId, [...(delivered.get(sessionId) ?? []), id]);
      await database.write(owner.runtimeStore, batch, delivered);
      for (const [id, { acknowledge }] of transfers) {
        owner.delivered.add(id);
        if (!acknowledge) continue;
        acknowledge();
        owner.transfers.delete(id);
      }
      for (const [session, draft] of batch)
        if (owner.dirty.get(session) === draft) owner.dirty.delete(session);
      persistence(owner, owner.dirty.size ? { status: "pending" } : SAVED);
    } catch (cause) {
      persistence(owner, { status: "failed", operation: "save", cause });
    } finally {
      owner.writing = false;
    }
    if (!disposed && owner.state.persistenceState.status === "pending") void flush(owner);
  }
  async function hydrate(owner: RuntimeDrafts) {
    if (owner.runtimeStore === null || owner.hydration === "reading") return;
    owner.hydration = "reading";
    persistence(owner, { status: "loading" });
    try {
      const { drafts: loaded, delivered } = await database.read(owner.runtimeStore);
      if (disposed) return;
      owner.hydration = "loaded";
      // Until the original command is acknowledged a subsequent edit
      // must keep the handoff marker in the saved revision.
      for (const [id, sessionId] of delivered) {
        owner.delivered.add(id);
        owner.transfers.set(id, { sessionId });
      }
      owner.state = {
        ...owner.state,
        composer: owner.state.composer.hydrateDrafts(loaded, owner.textTouched),
      };
      persistence(owner, owner.dirty.size ? { status: "pending" } : SAVED);
      void flush(owner);
    } catch (cause) {
      persistence(
        owner,
        owner.authored
          ? { status: "recovery-required", cause }
          : { status: "failed", operation: "read", cause },
      );
    } finally {
      if (owner.hydration === "reading") owner.hydration = "unread";
    }
  }
  function settle(read: ImageRead, result: ImageReadResult) {
    if (disposed || read.controller.signal.aborted) return;
    const owner = read.target;
    const { composer: before, heldDraft } = owner.state;
    const composer = before.settleImageRead(read.sessionId, read.id, result);
    owner.state = {
      ...owner.state,
      composer,
      // A held send waits for its images. One that cannot be read is worth another look first.
      heldDraft:
        heldDraft === before.draft
          ? result.status === "ready"
            ? composer.draft
            : null
          : heldDraft,
    };
    present(owner);
  }
  function pumpReads() {
    if (disposed || activeRead) return;
    const read = reads.shift();
    if (!read) return;
    activeRead = read;
    void fileToInputImage(read.file, read.controller.signal)
      .then(
        (image) => settle(read, { status: "ready", image }),
        () => settle(read, { status: "failed" }),
      )
      .finally(() => {
        if (activeRead === read) activeRead = null;
        pumpReads();
      });
  }
  function cancelReads(owner: RuntimeDrafts, sessionId?: string, id?: string) {
    const matches = (read: ImageRead) =>
      read.target === owner &&
      (sessionId === undefined || read.sessionId === sessionId) &&
      (id === undefined || read.id === id);
    const canceled = [
      ...reads.filter(matches),
      ...(activeRead && matches(activeRead) ? [activeRead] : []),
    ];
    for (let i = reads.length - 1; i >= 0; i--) if (matches(reads[i]!)) reads.splice(i, 1);
    for (const read of canceled) {
      // The user can revisit this store and remove a canceled attachment.
      owner.state = {
        ...owner.state,
        composer: owner.state.composer.settleImageRead(read.sessionId, read.id, {
          status: "failed",
        }),
      };
      read.controller.abort();
    }
    if (canceled.length) present(owner);
  }

  const useComposerStore = create<ComposerState & ComposerActions>()((_set, get) => {
    const publish = (
      change: Partial<ComposerState> | ((state: ComposerState) => Partial<ComposerState>),
      authoring: DraftAuthoring | DraftAuthoring[] | null = {
        sessionId: current.state.composer.activeSessionId,
        text: "compared",
      },
      owner = current,
    ) => {
      const beforeState = owner.state;
      const next = {
        ...beforeState,
        ...(typeof change === "function" ? change(beforeState) : change),
      };
      const authoredDrafts = !authoring ? [] : Array.isArray(authoring) ? authoring : [authoring];
      for (const { sessionId, text } of authoredDrafts) {
        const before = beforeState.composer.activate(sessionId).draft;
        const after = next.composer.activate(sessionId).draft;
        const textChanged = text === "replaced" || !before.hasSameDurableContent(after);
        const authored = textChanged || before !== after;
        if (authored) {
          owner.authored = true;
          if (
            beforeState.persistenceState.status === "failed" &&
            beforeState.persistenceState.operation === "read"
          )
            next.persistenceState = {
              status: "recovery-required",
              cause: beforeState.persistenceState.cause,
            };
          else if (beforeState.persistenceState.status === "recovery-required")
            next.persistenceState = { ...beforeState.persistenceState };
          else if (beforeState.persistenceState.status === "failed")
            next.persistenceState = { ...beforeState.persistenceState };
        }
        if (textChanged && owner.runtimeStore !== null) {
          owner.textTouched.add(sessionId);
          // A restart before the receipt must preserve both the submitted text
          // and any subsequent typing in the saved draft.
          const captured = next.pendingInputDeliveries.get(sessionId)?.detachedDraft;
          owner.dirty.set(
            sessionId,
            captured ? after.prependRecoveredInput(captured, newAttachmentId) : after,
          );
          if (
            owner.hydration === "loaded" &&
            next.persistenceState.status !== "failed" &&
            next.persistenceState.status !== "recovery-required"
          )
            next.persistenceState = { status: "pending" };
        }
      }
      owner.state = next;
      present(owner);
      void flush(owner);
    };
    const edit = (
      change: Parameters<Composer["edit"]>[0],
      text: DraftAuthoring["text"] = "compared",
      sessionId = current.state.composer.activeSessionId,
    ) =>
      publish((state) => ({ composer: state.composer.edit(change, sessionId) }), {
        sessionId,
        text,
      });
    return {
      ...current.state,
      checkpoint: (content) => edit((draft) => draft.withContent(content)),
      addReference: (reference) =>
        edit((draft) => draft.addReference({ ...reference, id: newAttachmentId() })),
      putReference: (reference) =>
        edit(
          (draft) => draft.putReference(reference),
          "compared",
          current.state.composer.holderOf(reference.id),
        ),
      removeReference: (id) =>
        edit(
          (draft) => draft.removeAttachment(id),
          "compared",
          current.state.composer.holderOf(id),
        ),
      startFileReference: (prefix) => edit((draft) => draft.startFileReference(prefix)),
      startSlashCommand: (command) =>
        edit((draft) => draft.withContent(draft.content.startSlashCommand(command))),
      editLeadingSlashCommand: (command, action) => {
        const previous = get().composer.draft.content;
        const content = previous.editLeadingSlashCommand(command, action);
        if (content === previous) return false;
        edit((draft) => draft.withContent(content));
        return true;
      },
      setUnassignedModel: (model) => {
        if (!current.state.composer.activeSessionId) publish({ unassignedModel: model }, null);
      },
      clear: () => {
        cancelReads(current, current.state.composer.activeSessionId);
        publish((state) => ({ composer: state.composer.clear() }), {
          sessionId: current.state.composer.activeSessionId,
          text: "replaced",
        });
      },
      takeBackSend: () => {
        const held = get().heldDraft === get().composer.draft;
        if (held) publish({ heldDraft: null }, null);
        return held;
      },
      captureSubmission: (sessionId = get().composer.activeSessionId) => {
        const owner = current;
        const generation = storageGeneration;
        const { draft } = get().composer.activate(sessionId);
        const model = sessionId ? undefined : owner.state.unassignedModel;
        return {
          sessionId,
          draft,
          model,
          claimInputDelivery: () => {
            const { composer, pendingInputDeliveries } = owner.state;
            if (
              generation !== storageGeneration ||
              composer.activate(sessionId).draft !== draft ||
              pendingInputDeliveries.has(sessionId)
            )
              return null;
            let claim: InputDeliveryClaim = {};
            const ownsDelivery = () =>
              !disposed && owner.state.pendingInputDeliveries.get(sessionId) === claim;
            publish(
              { pendingInputDeliveries: inputDeliveries(owner.state, sessionId, claim) },
              null,
            );
            return {
              sessionId,
              detachDraft: () => {
                if (!ownsDelivery()) return false;
                const before = owner.state.composer;
                const composer = before.detachDraft(sessionId, draft);
                if (before === composer) return false;
                claim = { detachedDraft: draft };
                publish(
                  {
                    composer,
                    pendingInputDeliveries: inputDeliveries(owner.state, sessionId, claim),
                  },
                  null,
                  owner,
                );
                return current === owner && composer.activeSessionId === sessionId;
              },
              settle: (action) => {
                if (!ownsDelivery()) return false;
                const before = owner.state.composer;
                let composer = before;
                if (action === "consume") composer = before.consumeDraft(sessionId, draft);
                else if (claim.detachedDraft)
                  composer =
                    before.recoverDraft(sessionId, claim.detachedDraft, newAttachmentId)
                      ?.composer ?? before;
                const changed =
                  before.activate(sessionId).draft !== composer.activate(sessionId).draft;
                publish(
                  {
                    composer,
                    pendingInputDeliveries: inputDeliveries(owner.state, sessionId),
                  },
                  claim.detachedDraft || changed ? { sessionId, text: "replaced" } : null,
                  owner,
                );
                return changed && current === owner && composer.activeSessionId === sessionId;
              },
            };
          },
          hold: () => {
            const { composer } = owner.state;
            if (composer.activeSessionId === sessionId && composer.draft === draft)
              publish({ heldDraft: draft }, null, owner);
          },
          consume: () => {
            if (generation !== storageGeneration) return false;
            const current = get().composer;
            const matches = draft.attachmentsReady && current.activate(sessionId).draft === draft;
            publish(
              { composer: current.consumeDraft(sessionId, draft) },
              { sessionId, text: matches ? "replaced" : "compared" },
            );
            return matches && current.activeSessionId === sessionId;
          },
        };
      },
      replaceDraft: (input) => {
        cancelReads(current, current.state.composer.activeSessionId);
        edit(() => ComposerDraft.fromInput(input, newAttachmentId), "replaced");
      },
      captureDraft: (sessionId = get().composer.activeSessionId) => {
        const target = current;
        const generation = storageGeneration;
        const draft = get().composer.activate(sessionId).draft;
        const isCurrent = () => {
          const composer = get().composer;
          return (
            generation === storageGeneration &&
            composer.activeSessionId === sessionId &&
            composer.draft === draft
          );
        };
        return {
          current: isCurrent,
          replace(input) {
            if (!isCurrent()) return false;
            get().replaceDraft(input);
            return true;
          },
          recover(input, policy, draftId, acknowledge) {
            if (generation !== storageGeneration) return "retired";
            if (draftId) {
              if (target.delivered.has(draftId)) {
                const original = target.transfers.get(draftId);
                if (original && original.sessionId !== sessionId) return "retired";
                if (acknowledge) {
                  acknowledge();
                  target.transfers.delete(draftId);
                }
                return "stored";
              }
              if (target.transfers.has(draftId)) return "stored";
              if (target.hydration !== "loaded") return "retired";
            }
            const recovery = target.state.composer.recoverDraft(
              sessionId,
              ComposerDraft.fromInput(input, newAttachmentId, !!draftId),
              newAttachmentId,
              policy === "replaceCaptured" ? draft : undefined,
            );
            if (!recovery) return "retired";
            if (draftId) {
              if (acknowledge && target.runtimeStore !== null)
                target.transfers.set(draftId, { sessionId, acknowledge });
              else target.delivered.add(draftId);
            }
            publish({ composer: recovery.composer }, { sessionId, text: "replaced" });
            if (recovery.replaced) cancelReads(target, sessionId);
            if (target.runtimeStore === null) acknowledge?.();
            return target.state.composer.activeSessionId === sessionId ? "active" : "stored";
          },
        };
      },
      addImageFiles: (files) => {
        if (!files.length || disposed) return;
        const owner = current;
        const sessionId = owner.state.composer.activeSessionId;
        const selected = files.map((file) => ({ id: newAttachmentId(), name: file.name }));
        edit((draft) => draft.beginImageRead(selected));
        files.forEach((file, index) =>
          reads.push({
            target: owner,
            sessionId,
            file,
            id: selected[index]!.id,
            controller: new AbortController(),
          }),
        );
        pumpReads();
      },
      removeAttachment: (id) => {
        cancelReads(current, current.state.composer.activeSessionId, id);
        edit((draft) => draft.removeAttachment(id));
      },
      addPaste: (text) => edit((draft) => draft.appendText(text, newAttachmentId())),
      editTextAttachment: (id, text) => {
        edit((draft) => draft.editText(id, text, newAttachmentId));
        return get().composer.draft.attachment(id)?.kind === "text";
      },
      moveTextToEditor: (id, text) => edit((draft) => draft.moveTextToEditor(id, text)),
      moveDraft: (from, to) => {
        const { composer } = current.state;
        const next = composer.moveDraft(from, to, newAttachmentId);
        if (next === composer) return;
        // FileReaders belong to the moved draft, including reads still queued.
        for (const read of activeRead ? [activeRead, ...reads] : reads)
          if (read.target === current && read.sessionId === from) read.sessionId = to;
        publish({ composer: next, ...(!from && { unassignedModel: undefined }) }, [
          { sessionId: from, text: "compared" },
          { sessionId: to, text: "compared" },
        ]);
      },
      loadSession: (sessionId) =>
        publish((s) => ({ composer: s.composer.activate(sessionId), heldDraft: null }), null),
      discardSession: (sessionId) => {
        cancelReads(current, sessionId);
        const { composer } = current.state;
        publish(
          {
            composer: composer.discardSession(sessionId),
            pendingInputDeliveries: inputDeliveries(current.state, sessionId),
          },
          {
            sessionId,
            text: "replaced",
          },
        );
      },
      historyPrev: () => {
        const recalled = get().composer.recallOlder();
        if (!recalled) return false;
        publish({ composer: recalled });
        return true;
      },
      historyNext: () => {
        const recalled = get().composer.recallNewer();
        if (!recalled) return false;
        publish({ composer: recalled });
        return true;
      },
    };
  });

  function activateStore(runtimeStore: string | null): boolean {
    if (disposed || current.runtimeStore === runtimeStore) return false;
    cancelReads(current);
    storageGeneration = {};
    if (runtimeStore === null) {
      current = runtimeDrafts(null);
    } else {
      current = stores.get(runtimeStore) ?? runtimeDrafts(runtimeStore);
      stores.set(runtimeStore, current);
    }
    present(current);
    if (current.hydration === "unread" && current.state.persistenceState.status === "saved")
      void hydrate(current);
    return true;
  }
  function retryPersistence() {
    if (disposed || current.state.persistenceState.status !== "failed") return;
    if (current.state.persistenceState.operation === "read") void hydrate(current);
    else {
      persistence(current, { status: "pending", retrying: true });
      void flush(current);
    }
  }
  const unconfirmed = () =>
    [...stores.values()].filter(
      (owner) =>
        owner.dirty.size > 0 ||
        owner.state.persistenceState.status === "failed" ||
        owner.state.persistenceState.status === "recovery-required",
    );
  return {
    store: useComposerStore,
    draftKey(conversationKey: string) {
      return JSON.stringify([current.runtimeStore, conversationKey]);
    },
    activateStore,
    retryPersistence,
    hasUnconfirmedDrafts: () => unconfirmed().length > 0,
    subscribePersistence: (listener: () => void) => {
      persistenceListeners.add(listener);
      return () => {
        persistenceListeners.delete(listener);
      };
    },
    getRecoveryDrafts: () =>
      JSON.stringify(
        {
          targets: unconfirmed().map((owner) => ({
            active: owner === current,
            stored:
              owner.runtimeStore === null
                ? undefined
                : database.recoveryRecords(owner.runtimeStore),
            drafts: Object.fromEntries(recoverableDrafts(owner.state)),
          })),
        },
        null,
        2,
      ),
    dispose() {
      if (disposed) return;
      for (const owner of new Set([current, ...stores.values()])) cancelReads(owner);
      disposed = true;
      storageGeneration = {};
      database.close();
      persistenceListeners.clear();
    },
  };
}
