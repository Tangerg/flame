import { useMemo, useSyncExternalStore } from "react";
import { useShallow } from "zustand/react/shallow";
import { type AgentSessions } from "@/features/agent/public/services";
import { followRuntime, type RuntimeStream } from "@/features/connection/public/services";
import {
  type ComposerEditor,
  type ComposerFocusPresentation,
  type ComposerInputDelivery,
  type ComposerStatePort,
} from "@/features/composer/application/state";
import { createComposerStore } from "@/features/composer/adapters/composerStore";
import { createMessageDrafts } from "@/features/composer/adapters/messageDrafts";
export function createComposer(
  sessions: Pick<
    AgentSessions,
    "getLifecycleSnapshot" | "subscribeLifecycle" | "subscribeDeleted" | "conversationKey"
  >,
  stream: RuntimeStream,
) {
  const owner = createComposerStore();
  const useComposerStore = owner.store;
  const messageDrafts = createMessageDrafts();
  const draftKey = (sessionId: string) => owner.draftKey(sessions.conversationKey(sessionId));
  let stopSessionSync: (() => void) | null = null;
  let disposed = false;
  let inputScope = {};
  const inputScopeListeners = new Set<() => void>();
  const subscribeInputScope = (listener: () => void) => {
    inputScopeListeners.add(listener);
    return () => {
      inputScopeListeners.delete(listener);
    };
  };
  const captureImageIntake = (source = inputScope) => {
    const current = () => !disposed && inputScope === source;
    return {
      current,
      addFiles(files: File[]) {
        if (current()) useComposerStore.getState().addImageFiles(files);
      },
    };
  };
  const advanceInputScope = () => {
    inputScope = {};
    inputScopeListeners.forEach((listener) => listener());
  };
  const stopInputScope = useComposerStore.subscribe((state, previous) => {
    if (state.composer.activeSessionId !== previous.composer.activeSessionId) advanceInputScope();
  });

  let editor: ComposerEditor | null = null;
  let focusTarget: {
    element: HTMLElement | null;
  } | null = null;
  let focusPresentation: { present: ComposerFocusPresentation } | null = null;
  const focus = () => {
    const target = focusTarget;
    if (!target?.element) return;
    const element = target.element;
    element.focus();
    if (editor?.element === element) editor.focus();
  };
  const presentFocus: ComposerFocusPresentation = (deliver, source) => {
    const target = focusTarget;
    const focusOriginalTarget = () => {
      if (focusTarget === target) deliver();
    };
    if (focusPresentation) focusPresentation.present(focusOriginalTarget, source);
    else focusOriginalTarget();
  };
  // Draft transitions run once in the domain; a mounted editor then shows their result.
  const presentDraft = (reason?: "submitted") => {
    const { activeSessionId, draft } = useComposerStore.getState().composer;
    if (editor?.draftKey === draftKey(activeSessionId))
      editor.restore(draft, reason === "submitted");
  };
  const presentDelivery = (delivery: ComposerInputDelivery): ComposerInputDelivery => ({
    ...delivery,
    detachDraft: () => {
      const detached = delivery.detachDraft();
      if (detached) presentDraft("submitted");
      return detached;
    },
    moveTo: (sessionId) => presentDelivery(delivery.moveTo(sessionId)),
    settle: (action) => {
      const changed = delivery.settle(action);
      if (changed) presentDraft(action === "consume" ? "submitted" : undefined);
      return changed;
    },
  });
  const access: ComposerStatePort = {
    messageDrafts,
    useDraftKey: () => useComposerStore((state) => draftKey(state.composer.activeSessionId)),
    currentDraft: () => useComposerStore.getState().composer.draft,
    registerEditor: (value) => {
      editor = value;
      return () => {
        if (editor === value) editor = null;
      };
    },
    checkpoint: (content, blocks) => useComposerStore.getState().checkpoint(content, blocks),
    focus,
    captureFocus: () => {
      const target = focusTarget;
      const document = target?.element?.ownerDocument ?? window.document;
      const origin = document.activeElement;
      const source = inputScope;
      return () => {
        if (
          !disposed &&
          inputScope === source &&
          document.activeElement === origin &&
          focusTarget === target
        )
          focus();
      };
    },
    captureEditorFocusReturn: (target) => {
      const capturedEditor = editor;
      const capturedTarget = focusTarget;
      const source = inputScope;
      if (!capturedEditor || capturedTarget?.element !== capturedEditor.element) return null;
      const element = capturedEditor.element;
      if (target) {
        if (target !== element) return null;
      } else {
        const selection = element.ownerDocument.getSelection();
        if (
          !selection ||
          !element.contains(selection.anchorNode) ||
          !element.contains(selection.focusNode)
        )
          return null;
      }
      return () =>
        !disposed &&
        inputScope === source &&
        editor === capturedEditor &&
        focusTarget === capturedTarget &&
        capturedEditor.restoreFocusWithSelection();
    },
    registerFocusTarget: (element) => {
      const target = { element };
      focusTarget = target;
      return () => {
        if (focusTarget === target) focusTarget = null;
      };
    },
    registerFocusPresentation: (present) => {
      const presentation = { present };
      focusPresentation = presentation;
      return () => {
        if (focusPresentation === presentation) focusPresentation = null;
      };
    },
    useText: () => useComposerStore((state) => state.composer.draft.value),
    usePlainText: () => useComposerStore((state) => state.composer.draft.plainText),
    captureInsertion: (insertion) => {
      const target = editor;
      const source = inputScope;
      const state = useComposerStore.getState();
      if (!target || target.draftKey !== draftKey(state.composer.activeSessionId)) return null;
      const draft = state.captureDraft();
      const current = () =>
        !disposed && inputScope === source && editor === target && draft.current();
      if (insertion.kind === "file") {
        const insert = target.captureFileReferenceInsertion();
        return () => current() && insert();
      }
      return () => {
        // Restore focus before projecting the starter so Lexical can commit the new caret.
        if (!current() || !target.restoreFocusWithSelection() || !current()) return false;
        if (insertion.kind === "command") state.startSlashCommand(insertion.command);
        else state.startFileReference(insertion.prefix);
        presentDraft();
        return true;
      };
    },
    editLeadingSlashCommand: (command, action) => {
      if (!useComposerStore.getState().editLeadingSlashCommand(command, action)) return false;
      presentDraft();
      return true;
    },
    useDraftLoading: () => useComposerStore((state) => state.persistenceState.status === "loading"),
    usePersistenceState: () => useComposerStore((state) => state.persistenceState),
    retryPersistence: owner.retryPersistence,
    getRecoveryDrafts: owner.getRecoveryDrafts,
    useInputDeliveryPending: () =>
      useComposerStore((state) => state.pendingInputDeliveries.has(state.composer.activeSessionId)),
    takeBackSend: () => !disposed && useComposerStore.getState().takeBackSend(),
    useSendHeld: () => useComposerStore((state) => state.heldDraft === state.composer.draft),
    moveDraft: (from, to) => {
      if (!disposed) useComposerStore.getState().moveDraft(from, to);
    },
    captureSubmission: (sessionId) => {
      const submission = useComposerStore.getState().captureSubmission(sessionId);
      return {
        ...submission,
        claimInputDelivery: () => {
          const delivery = submission.claimInputDelivery();
          return delivery && presentDelivery(delivery);
        },
        consume: () => {
          const consumed = submission.consume();
          if (consumed) presentDraft("submitted");
          return consumed;
        },
      };
    },
    captureDraftRecovery: (sessionId) => {
      const { recover } = useComposerStore.getState().captureDraft(sessionId);
      return (input, draftId, acknowledge) => {
        const outcome = recover(input, draftId, acknowledge);
        if (outcome === "active") presentDraft();
        return outcome !== "retired";
      };
    },
    captureAddReference: () => {
      const source = inputScope;
      return (reference) => {
        if (disposed || source !== inputScope) return false;
        useComposerStore.getState().addReference(reference);
        // Selecting the passage took the document selection out of the draft.
        const restore = editor && access.captureEditorFocusReturn(editor.element);
        presentFocus(() => {
          if (editor && editor.element === editor.element.ownerDocument.activeElement) return;
          if (restore) restore();
          else focus();
        }, "reference");
        return true;
      };
    },
    captureHeldReferences: () => {
      const source = inputScope;
      const has = (id: string) => useComposerStore.getState().composer.holderOf(id) !== undefined;
      return {
        has,
        put: (reference) => {
          if (disposed || (source !== inputScope && !has(reference.id))) return false;
          useComposerStore.getState().putReference(reference);
          return true;
        },
        remove: (id) => {
          if (!disposed) useComposerStore.getState().removeReference(id);
        },
        subscribe: (listener) => useComposerStore.subscribe(listener),
      };
    },
    useAttachments: (side) => useComposerStore((state) => state.composer.draft[side]),
    hasInput: () => useComposerStore.getState().composer.draft.hasInput,
    useHasInput: () => useComposerStore((state) => state.composer.draft.hasInput),
    useSessionsWithInput: () =>
      useComposerStore(useShallow((state) => state.composer.sessionsWithInput())),
    useHasImages: () => useComposerStore((state) => state.composer.draft.hasImages),
    useAttachmentsReady: () => useComposerStore((state) => state.composer.draft.attachmentsReady),
    useReadingImages: () => useComposerStore((state) => state.composer.draft.readingImages),
    useAddImageFiles: () => useComposerStore((state) => state.addImageFiles),
    captureImageIntake,
    useImageIntake: () => {
      const source = useSyncExternalStore(
        subscribeInputScope,
        () => inputScope,
        () => inputScope,
      );
      return useMemo(() => captureImageIntake(source), [source]);
    },
    useRemoveAttachment: () => useComposerStore((state) => state.removeAttachment),
    recallPreviousHistory: () => {
      const recalled = useComposerStore.getState().historyPrev();
      if (recalled) presentDraft();
      return recalled;
    },
    recallNextHistory: () => {
      const recalled = useComposerStore.getState().historyNext();
      if (recalled) presentDraft();
      return recalled;
    },
    useUnassignedModel: () => useComposerStore((state) => state.unassignedModel),
    useSetUnassignedModel: () => useComposerStore((state) => state.setUnassignedModel),
  };
  function dispose() {
    if (disposed) return;
    disposed = true;
    advanceInputScope();
    inputScopeListeners.clear();
    focusTarget = null;
    focusPresentation = null;
    stopInputScope();
    stopSessionSync?.();
    stopSessionSync = null;
    owner.dispose();
  }

  function start(): () => void {
    if (disposed) throw new Error("Composer is disposed");
    stopSessionSync?.();
    const sync = ({
      storeNamespace,
      activeSessionId,
    }: ReturnType<AgentSessions["getLifecycleSnapshot"]>) => {
      if (owner.activateStore(storeNamespace)) advanceInputScope();
      useComposerStore.getState().loadSession(activeSessionId);
    };
    const stopProcess = followRuntime(stream, stream.process, advanceInputScope);
    const stopLifecycle = sessions.subscribeLifecycle(sync);
    const stopDeletion = sessions.subscribeDeleted((sessionId) => {
      useComposerStore.getState().discardSession(sessionId);
      messageDrafts.discardSession(sessionId);
    });
    sync(sessions.getLifecycleSnapshot());
    const stop = () => {
      stopProcess();
      stopLifecycle();
      stopDeletion();
    };
    stopSessionSync = stop;

    return () => {
      stop();
      if (stopSessionSync === stop) stopSessionSync = null;
    };
  }

  return {
    access,
    store: useComposerStore,
    hasUnconfirmedDrafts: owner.hasUnconfirmedDrafts,
    subscribePersistence: owner.subscribePersistence,
    // The caller's lifetime owns only this session sync; the composer itself belongs to
    // whoever created it, so a restarted plugin cannot dispose drafts the UI still reads.
    start,
    dispose,
  };
}
export type ComposerOwner = ReturnType<typeof createComposer>;
