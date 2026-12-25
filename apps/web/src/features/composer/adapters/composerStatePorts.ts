import { useMemo, useSyncExternalStore } from "react";
import { useShallow } from "zustand/react/shallow";
import { type AgentSessions } from "@/features/agent/public/services";
import { followRuntime, type RuntimeStream } from "@/features/connection/public/services";
import {
  type ComposerEditor,
  type ComposerFocusPresentation,
  type ComposerStatePort,
  type RequestDraftReplacementConfirmation,
} from "@/features/composer/application/state";
import { createComposerStore, type DraftCapture } from "@/features/composer/adapters/composerStore";
export function createComposer(
  sessions: Pick<
    AgentSessions,
    "getLifecycleSnapshot" | "subscribeLifecycle" | "subscribeDeleted" | "conversationKey"
  >,
  stream: RuntimeStream,
) {
  const owner = createComposerStore();
  const useComposerStore = owner.store;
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
  const presentDraft = () => {
    const { activeSessionId, draft } = useComposerStore.getState().composer;
    if (editor?.draftKey === draftKey(activeSessionId)) editor.restore(draft.content);
  };
  const withDraftConfirmation = (
    requestConfirmation: RequestDraftReplacementConfirmation,
    begin: (capture: DraftCapture) => boolean,
    sessionId?: string,
  ): void => {
    const state = useComposerStore.getState();
    const { draft } = state.composer;
    const capture = state.captureDraft(sessionId);
    if (!capture.current()) return;
    const apply = () => capture.current() && begin(capture);
    if (draft.isEmpty) apply();
    else requestConfirmation(apply);
  };
  const access: ComposerStatePort = {
    useDraftKey: () => useComposerStore((state) => draftKey(state.composer.activeSessionId)),
    initialContent: () => useComposerStore.getState().composer.draft.content,
    registerEditor: (value) => {
      editor = value;
      return () => {
        if (editor === value) editor = null;
      };
    },
    checkpoint: (content) => useComposerStore.getState().checkpoint(content),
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
          if (!delivery) return null;
          return {
            sessionId: delivery.sessionId,
            detachDraft: () => {
              const detached = delivery.detachDraft();
              if (detached) presentDraft();
              return detached;
            },
            settle: (action) => {
              const changed = delivery.settle(action);
              if (changed) presentDraft();
              return changed;
            },
          };
        },
        consume: () => {
          const consumed = submission.consume();
          if (consumed) presentDraft();
          return consumed;
        },
      };
    },
    captureDraftRecovery: (sessionId) => {
      const { recover } = useComposerStore.getState().captureDraft(sessionId);
      return (input, draftId, acknowledge) => {
        const outcome = recover(input, "preserveCurrent", draftId, acknowledge);
        if (outcome === "active") presentDraft();
        return outcome !== "retired";
      };
    },
    replaceDraft: (input, requestConfirmation) => {
      if (useComposerStore.getState().composer.draft.matchesInput(input)) {
        presentFocus(focus);
        return;
      }
      withDraftConfirmation(requestConfirmation, ({ replace }) => {
        if (!replace(input)) return false;
        presentDraft();
        presentFocus(focus);
        return true;
      });
    },
    beginDraftRecovery: (sessionId, requestConfirmation, begin) =>
      withDraftConfirmation(
        requestConfirmation,
        ({ recover }) => {
          const target = focusTarget;
          const started = begin((input, draftId, acknowledge) => {
            const outcome = recover(input, "replaceCaptured", draftId, acknowledge);
            if (outcome === "retired") return false;
            if (outcome === "stored") return true;
            presentDraft();
            // A fast rollback can settle before the original presentation request.
            const element = target?.element;
            if (
              element &&
              focusTarget === target &&
              element.ownerDocument.activeElement === element
            ) {
              editor?.focus();
            }
            return true;
          });
          if (started) presentFocus(() => focus());
          return started;
        },
        sessionId,
      ),
    captureAddReference: () => {
      const source = inputScope;
      return (reference) => {
        if (disposed || source !== inputScope) return false;
        useComposerStore.getState().addReference(reference);
        presentFocus(focus, "reference");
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
    useAddPaste: () => useComposerStore((state) => state.addPaste),
    useEditTextAttachment: () => useComposerStore((state) => state.editTextAttachment),
    useMoveTextToEditor: () => (id, text) => {
      useComposerStore.getState().moveTextToEditor(id, text);
      presentDraft();
    },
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
    const stopDeletion = sessions.subscribeDeleted((sessionId) =>
      useComposerStore.getState().discardSession(sessionId),
    );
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
