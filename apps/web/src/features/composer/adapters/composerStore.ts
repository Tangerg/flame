import { create } from "zustand";
import type { SessionModel } from "@flame/runtime-client/wire";
import type { DraftPart } from "@/features/agent/public/contentBlock";
import type {
  ComposerInputDelivery,
  ComposerSubmission,
} from "@/features/composer/application/state";
import type { Composer } from "@/features/composer/domain/composer";
import type { ComposerDraft, DraftTextBlocks } from "@/features/composer/domain/composerDraft";
import type {
  ComposerDraftReference,
  ComposerReference,
  DraftContent,
  LeadingSlashCommandEdit,
} from "@/features/composer/domain/draft";
import { DraftDatabase } from "./draftDatabase";
import { ImageReads } from "./imageReads";
import {
  RuntimeDrafts,
  newAttachmentId,
  type ComposerState,
  type DraftAuthoring,
  type DraftRecovery,
  type InputDeliveryClaim,
} from "./runtimeDrafts";

export interface DraftCapture {
  current(): boolean;
  recover(input: DraftPart[], draftId?: string, acknowledge?: () => void): DraftRecovery;
}

interface ComposerActions {
  checkpoint(content: DraftContent, blocks?: DraftTextBlocks): void;
  addReference(reference: ComposerReference): void;
  putReference(reference: ComposerDraftReference): void;
  removeReference(id: string): void;
  startFileReference(prefix: string): void;
  startSlashCommand(command?: string): void;
  editLeadingSlashCommand(command: string, edit: LeadingSlashCommandEdit): boolean;
  setUnassignedModel(model: SessionModel | undefined): void;
  clear(): void;
  takeBackSend(): boolean;
  captureSubmission(sessionId?: string): ComposerSubmission;
  captureDraft(sessionId?: string): DraftCapture;
  addImageFiles(files: File[]): void;
  removeAttachment(id: string): void;
  moveDraft(from: string, to: string): void;
  loadSession(sessionId: string): void;
  discardSession(sessionId: string): void;
  historyPrev(): boolean;
  historyNext(): boolean;
}

function inputDeliveries(
  state: ComposerState,
  sessionId: string,
  claim?: InputDeliveryClaim,
): ReadonlyMap<string, InputDeliveryClaim> {
  const deliveries = new Map(state.pendingInputDeliveries);
  if (claim) {
    deliveries.set(sessionId, claim);
  } else {
    deliveries.delete(sessionId);
  }
  return deliveries;
}

export function createComposerStore() {
  const database = new DraftDatabase();
  const stores = new Map<string, RuntimeDrafts>();
  const reads = new ImageReads();
  const persistenceListeners = new Set<() => void>();
  let current = new RuntimeDrafts(null, database, present);
  // Renewed with every change of store, so what was captured before knows that it is over.
  let activation = {};
  let disposed = false;

  function present(drafts: RuntimeDrafts) {
    if (disposed) return;
    if (drafts === current) useComposerStore.setState(drafts.state);
    for (const listener of persistenceListeners) {
      listener();
    }
  }

  const activeSessionId = () => current.state.composer.activeSessionId;

  function edit(
    change: Parameters<Composer["edit"]>[0],
    text: DraftAuthoring["text"] = "compared",
    sessionId = activeSessionId(),
  ) {
    current.publish((state) => ({ composer: state.composer.edit(change, sessionId) }), {
      sessionId,
      text,
    });
  }

  function recall(recalled: Composer | null): boolean {
    if (!recalled) return false;
    current.publish(
      { composer: recalled },
      { sessionId: recalled.activeSessionId, text: "compared" },
    );
    return true;
  }

  function inputDelivery(
    drafts: RuntimeDrafts,
    sessionId: string,
    draft: ComposerDraft,
    initial: InputDeliveryClaim,
  ): ComposerInputDelivery {
    let claim = initial;
    const isShown = () => drafts === current && activeSessionId() === sessionId;
    const isClaimed = () =>
      !disposed && drafts.state.pendingInputDeliveries.get(sessionId) === claim;
    return {
      sessionId,
      draft,
      detachDraft: () => {
        if (!isClaimed()) return false;
        const before = drafts.state.composer;
        const composer = before.detachDraft(sessionId, draft);
        if (before === composer) return false;
        claim = { detachedDraft: draft };
        drafts.publish({
          composer,
          pendingInputDeliveries: inputDeliveries(drafts.state, sessionId, claim),
        });
        return isShown();
      },
      moveTo: (next) => {
        if (isClaimed()) {
          const pendingInputDeliveries = new Map(drafts.state.pendingInputDeliveries);
          pendingInputDeliveries.delete(sessionId);
          pendingInputDeliveries.set(next, claim);
          move(drafts, sessionId, next, { pendingInputDeliveries });
        }
        return inputDelivery(drafts, next, draft, claim);
      },
      settle: (action) => {
        if (!isClaimed()) return false;
        const before = drafts.state.composer;
        let composer = before;
        if (action === "consume") {
          composer = before.consumeDraft(sessionId, draft);
        } else if (claim.detachedDraft) {
          composer = before.recoverDraft(sessionId, claim.detachedDraft, newAttachmentId) ?? before;
        }
        const changed = before.activate(sessionId).draft !== composer.activate(sessionId).draft;
        const settled = {
          composer,
          pendingInputDeliveries: inputDeliveries(drafts.state, sessionId),
        };
        if (claim.detachedDraft || changed) {
          drafts.publish(settled, { sessionId, text: "replaced" });
        } else {
          drafts.publish(settled);
        }
        return changed && isShown();
      },
    };
  }

  /** What is on its way moves with the draft, so both are saved in the new place. */
  function move(
    drafts: RuntimeDrafts,
    from: string,
    to: string,
    change?: Pick<ComposerState, "pendingInputDeliveries">,
  ) {
    const { composer } = drafts.state;
    const next = composer.moveDraft(from, to, newAttachmentId);
    if (next === composer) return;
    reads.move(drafts, from, to);
    drafts.publish(
      { ...change, composer: next, ...(!from && { unassignedModel: undefined }) },
      { sessionId: from, text: "replaced" },
      { sessionId: to, text: "replaced" },
    );
  }

  function captureSubmission(sessionId: string): ComposerSubmission {
    const drafts = current;
    const captured = activation;
    const { draft } = drafts.state.composer.activate(sessionId);

    function claimInputDelivery(): ComposerInputDelivery | null {
      const { composer, pendingInputDeliveries } = drafts.state;
      if (
        captured !== activation ||
        !draft.attachmentsReady ||
        composer.activate(sessionId).draft !== draft ||
        pendingInputDeliveries.has(sessionId)
      ) {
        return null;
      }
      const claim: InputDeliveryClaim = {};
      drafts.publish({
        pendingInputDeliveries: inputDeliveries(drafts.state, sessionId, claim),
      });
      return inputDelivery(drafts, sessionId, draft, claim);
    }

    return {
      sessionId,
      draft,
      model: sessionId ? undefined : drafts.state.unassignedModel,
      claimInputDelivery,
      hold: () => {
        const { composer } = drafts.state;
        if (composer.activeSessionId === sessionId && composer.draft === draft) {
          drafts.publish({ heldDraft: draft });
        }
      },
      consume: () => {
        if (captured !== activation) return false;
        const { composer } = drafts.state;
        const matches = draft.attachmentsReady && composer.activate(sessionId).draft === draft;
        drafts.publish(
          { composer: composer.consumeDraft(sessionId, draft) },
          { sessionId, text: matches ? "replaced" : "compared" },
        );
        return matches && composer.activeSessionId === sessionId;
      },
    };
  }

  function captureDraft(sessionId: string): DraftCapture {
    const drafts = current;
    const captured = activation;
    const { draft } = drafts.state.composer.activate(sessionId);
    return {
      current: () => {
        const { composer } = drafts.state;
        return (
          captured === activation &&
          composer.activeSessionId === sessionId &&
          composer.draft === draft
        );
      },
      recover: (input, draftId, acknowledge) =>
        captured === activation
          ? drafts.recover(sessionId, input, draftId, acknowledge)
          : "retired",
    };
  }

  const useComposerStore = create<ComposerState & ComposerActions>()(() => ({
    ...current.state,
    checkpoint: (content, blocks) => edit((draft) => draft.withContent(content, blocks)),
    addReference: (reference) =>
      edit((draft) => draft.addReference({ ...reference, id: newAttachmentId() })),
    putReference: (reference) =>
      edit(
        (draft) => draft.putReference(reference),
        "compared",
        current.state.composer.holderOf(reference.id),
      ),
    removeReference: (id) =>
      edit((draft) => draft.removeAttachment(id), "compared", current.state.composer.holderOf(id)),
    startFileReference: (prefix) => edit((draft) => draft.startFileReference(prefix)),
    startSlashCommand: (command) =>
      edit((draft) => draft.withContent(draft.content.startSlashCommand(command))),
    editLeadingSlashCommand: (command, action) => {
      const previous = current.state.composer.draft.content;
      const content = previous.editLeadingSlashCommand(command, action);
      if (content === previous) return false;
      edit((draft) => draft.withContent(content));
      return true;
    },
    setUnassignedModel: (model) => {
      if (!activeSessionId()) current.publish({ unassignedModel: model });
    },
    clear: () => {
      const sessionId = activeSessionId();
      reads.cancel(current, sessionId);
      current.publish((state) => ({ composer: state.composer.clear() }), {
        sessionId,
        text: "replaced",
      });
    },
    takeBackSend: () => {
      const { heldDraft, composer } = current.state;
      if (heldDraft !== composer.draft) return false;
      current.publish({ heldDraft: null });
      return true;
    },
    captureSubmission: (sessionId = activeSessionId()) => captureSubmission(sessionId),
    captureDraft: (sessionId = activeSessionId()) => captureDraft(sessionId),
    addImageFiles: (files) => {
      if (!files.length || disposed) return;
      const images = files.map((file) => ({ file, id: newAttachmentId(), name: file.name }));
      edit((draft) => draft.beginImageRead(images.map(({ id, name }) => ({ id, name }))));
      reads.add(current, activeSessionId(), images);
    },
    removeAttachment: (id) => {
      reads.cancel(current, activeSessionId(), id);
      edit((draft) => draft.removeAttachment(id));
    },
    moveDraft: (from, to) => move(current, from, to),
    loadSession: (sessionId) =>
      current.publish((state) => {
        const composer = state.composer.activate(sessionId);
        // A held draft can move on with the Session that was opened for the message before it.
        return { composer, heldDraft: composer.draft === state.heldDraft ? composer.draft : null };
      }),
    discardSession: (sessionId) => {
      reads.cancel(current, sessionId);
      current.publish(
        (state) => ({
          composer: state.composer.discardSession(sessionId),
          pendingInputDeliveries: inputDeliveries(state, sessionId),
        }),
        { sessionId, text: "replaced" },
      );
    },
    historyPrev: () => recall(current.state.composer.recallOlder()),
    historyNext: () => recall(current.state.composer.recallNewer()),
  }));

  function activateStore(runtimeStore: string | null): boolean {
    if (disposed || current.runtimeStore === runtimeStore) return false;
    reads.cancel(current);
    activation = {};
    if (runtimeStore === null) {
      current = new RuntimeDrafts(null, database, present);
    } else {
      current = stores.get(runtimeStore) ?? new RuntimeDrafts(runtimeStore, database, present);
      stores.set(runtimeStore, current);
    }
    present(current);
    current.load();
    return true;
  }

  const unconfirmed = () => [...stores.values()].filter((drafts) => drafts.isUnconfirmed);
  return {
    store: useComposerStore,
    draftKey(conversationKey: string) {
      return JSON.stringify([current.runtimeStore, conversationKey]);
    },
    activateStore,
    retryPersistence: () => current.retry(),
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
          targets: unconfirmed().map((drafts) => ({
            active: drafts === current,
            ...drafts.recoveryRecord(),
          })),
        },
        null,
        2,
      ),
    dispose() {
      if (disposed) return;
      for (const drafts of new Set([current, ...stores.values()])) {
        reads.cancel(drafts);
      }
      disposed = true;
      activation = {};
      database.close();
      persistenceListeners.clear();
    },
  };
}
