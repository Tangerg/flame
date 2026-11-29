import { create } from "zustand";
import { fileToInputImage } from "@/features/composer/public/input";
import { countLines } from "@/features/composer/public/largePaste";
import {
  DraftContent,
  type ComposerDraftInput,
  type ComposerImage,
  type ComposerReference,
  type ImageReadResult,
  type LeadingSlashCommandEdit,
} from "@/features/composer/domain/draft";
import {
  type ComposerModelPreference,
  type ComposerPersistenceState,
  type ComposerSubmission,
} from "@/features/composer/application/state";
import { Composer, ComposerDraft } from "@/features/composer/domain/composer";
import { DraftDatabase } from "@/features/composer/adapters/draftDatabase";
const SAVED: ComposerPersistenceState = { status: "saved" };

interface ComposerState {
  composer: Composer;
  modelPreference: ComposerModelPreference;
  persistenceState: ComposerPersistenceState;
  pendingInputDeliveries: ReadonlySet<string>;
}

export interface DraftCapture {
  current(): boolean;
  replace(input: ComposerDraftInput): boolean;
  recover(
    input: ComposerDraftInput,
    policy: "preserveCurrent" | "replaceCaptured",
  ): "active" | "stored" | "retired";
}

interface ComposerActions {
  checkpoint(content: DraftContent): void;
  addReference(reference: ComposerReference): void;
  removeReference(id: string): void;
  startFileReference(): void;
  startSlashCommand(): void;
  editLeadingSlashCommand(command: string, edit: LeadingSlashCommandEdit): boolean;
  setModel(preference: ComposerModelPreference): void;
  clear(): void;
  captureSubmission(): ComposerSubmission;
  replaceDraft(input: ComposerDraftInput): void;
  captureDraft(sessionId?: string): DraftCapture;
  addImages(images: readonly Omit<ComposerImage, "id">[]): void;
  addImageFiles(files: File[]): void;
  removeImage(id: string): void;
  addPaste(text: string): void;
  removePaste(id: string): void;
  editPaste(id: string, text: string): boolean;
  restorePaste(id: string, text: string): void;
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

function authoredDraft(input: ComposerDraftInput): ComposerDraft {
  const images = (input.images ?? []).map((image) => ({ ...image, id: crypto.randomUUID() }));
  const references = (input.references ?? []).map((reference) => ({
    ...reference,
    id: crypto.randomUUID(),
  }));
  return ComposerDraft.restore(DraftContent.fromText(input.text))
    .withImages(images)
    .withReferences(references);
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
      modelPreference: { kind: "session" },
      persistenceState: runtimeStore === null ? { status: "loading" } : SAVED,
      pendingInputDeliveries: new Set(),
    },
    hydration: runtimeStore === null ? "loaded" : "unread",
    writing: false,
    authored: false,
    textTouched: new Set(),
    dirty: new Map(),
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
  function setInputDelivery(owner: RuntimeDrafts, sessionId: string, pending: boolean) {
    const deliveries = new Set(owner.state.pendingInputDeliveries);
    if (pending) deliveries.add(sessionId);
    else deliveries.delete(sessionId);
    owner.state = { ...owner.state, pendingInputDeliveries: deliveries };
    present(owner);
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
      await database.write(owner.runtimeStore, batch);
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
      const loaded = await database.read(owner.runtimeStore);
      if (disposed) return;
      owner.hydration = "loaded";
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
    owner.state = {
      ...owner.state,
      composer: owner.state.composer.settleImageRead(read.sessionId, read.id, result),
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
      authoring: DraftAuthoring | null = {
        sessionId: current.state.composer.activeSessionId,
        text: "compared",
      },
    ) => {
      const owner = current;
      const beforeState = owner.state;
      const next = {
        ...beforeState,
        ...(typeof change === "function" ? change(beforeState) : change),
      };
      if (authoring !== null) {
        const { sessionId } = authoring;
        const before = beforeState.composer.activate(sessionId).draft;
        const after = next.composer.activate(sessionId).draft;
        const textChanged = authoring.text === "replaced" || !before.hasSameText(after);
        const authored = textChanged || !before.hasSameAttachments(after);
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
          owner.dirty.set(sessionId, after);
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
    ) =>
      publish((state) => ({ composer: state.composer.edit(change) }), {
        sessionId: current.state.composer.activeSessionId,
        text,
      });
    return {
      ...current.state,
      checkpoint: (content) => edit((draft) => draft.withContent(content)),
      addReference: (reference) =>
        edit((draft) => draft.addReference({ ...reference, id: crypto.randomUUID() })),
      removeReference: (id) => edit((draft) => draft.removeReference(id)),
      startFileReference: () =>
        edit((draft) => draft.withContent(draft.content.startFileReference())),
      startSlashCommand: () =>
        edit((draft) => draft.withContent(draft.content.startSlashCommand())),
      editLeadingSlashCommand: (command, action) => {
        const previous = get().composer.draft.content;
        const content = previous.editLeadingSlashCommand(command, action);
        if (content === previous) return false;
        edit((draft) => draft.withContent(content));
        return true;
      },
      setModel: (modelPreference) => publish({ modelPreference }, null),
      clear: () => {
        cancelReads(current, current.state.composer.activeSessionId);
        publish((state) => ({ composer: state.composer.clear() }), {
          sessionId: current.state.composer.activeSessionId,
          text: "replaced",
        });
      },
      captureSubmission: () => {
        const owner = current;
        const generation = storageGeneration;
        const { activeSessionId: sessionId, draft } = get().composer;
        return {
          value: draft.value,
          images: draft.images,
          attachmentsReady: draft.attachmentsReady,
          pastes: draft.pastes,
          references: draft.references,
          claimInputDelivery: () => {
            const { composer, pendingInputDeliveries } = owner.state;
            if (
              generation !== storageGeneration ||
              composer.activeSessionId !== sessionId ||
              composer.draft !== draft ||
              pendingInputDeliveries.has(sessionId)
            )
              return null;
            setInputDelivery(owner, sessionId, true);
            return { sessionId, release: () => setInputDelivery(owner, sessionId, false) };
          },
          consume: (historyText) => {
            if (generation !== storageGeneration) return false;
            const current = get().composer;
            const matches = draft.attachmentsReady && current.activate(sessionId).draft === draft;
            publish(
              { composer: current.consumeDraft(sessionId, draft, historyText) },
              { sessionId, text: matches ? "replaced" : "compared" },
            );
            return matches && current.activeSessionId === sessionId;
          },
        };
      },
      replaceDraft: (input) => {
        cancelReads(current, current.state.composer.activeSessionId);
        edit(() => authoredDraft(input), "replaced");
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
          recover(input, policy) {
            if (generation !== storageGeneration) return "retired";
            const recovery = target.state.composer.recoverDraft(
              sessionId,
              authoredDraft(input),
              policy === "replaceCaptured" ? draft : undefined,
            );
            if (!recovery) return "retired";
            publish({ composer: recovery.composer }, { sessionId, text: "replaced" });
            if (recovery.replaced) cancelReads(target, sessionId);
            return target.state.composer.activeSessionId === sessionId ? "active" : "stored";
          },
        };
      },
      addImages: (images) =>
        edit((draft) =>
          draft.appendImages(images.map((image) => ({ ...image, id: crypto.randomUUID() }))),
        ),
      addImageFiles: (files) => {
        if (!files.length || disposed) return;
        const owner = current;
        const sessionId = owner.state.composer.activeSessionId;
        const selected = files.map((file) => ({ id: crypto.randomUUID(), name: file.name }));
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
      removeImage: (id) => {
        cancelReads(current, current.state.composer.activeSessionId, id);
        edit((draft) => draft.removeImage(id));
      },
      addPaste: (text) =>
        edit((draft) =>
          draft.withPastes([
            ...draft.pastes,
            { id: crypto.randomUUID(), text, lines: countLines(text) },
          ]),
        ),
      removePaste: (id) =>
        edit((draft) => draft.withPastes(draft.pastes.filter((paste) => paste.id !== id))),
      editPaste: (id, text) => {
        edit((draft) => draft.editPaste(id, text));
        return get().composer.draft.pastes.some((paste) => paste.id === id);
      },
      restorePaste: (id, text) => edit((draft) => draft.restorePaste(id, text)),
      loadSession: (sessionId) =>
        publish((s) => ({ composer: s.composer.activate(sessionId) }), null),
      discardSession: (sessionId) => {
        cancelReads(current, sessionId);
        publish((s) => ({ composer: s.composer.discardSession(sessionId) }), {
          sessionId,
          text: "replaced",
        });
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
    draftKey(sessionId: string) {
      return JSON.stringify([current.runtimeStore, sessionId]);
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
            drafts: Object.fromEntries(owner.state.composer.durableDraftTexts()),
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
