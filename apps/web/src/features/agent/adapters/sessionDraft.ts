import type { Navigator } from "@/lib/navigation";
import type { AgentSessionStore } from "./agentSessionStore";
import type { AgentSessionStatePort } from "@/features/agent/application/session/sessionAccess";
import type { Message } from "@/features/agent/public/sessionView";

type SessionDraftPort = Pick<
  AgentSessionStatePort,
  | "useDraftPlace"
  | "getDraftPlace"
  | "setDraftPlace"
  | "startDraft"
  | "beginDraftOpening"
  | "useDraftOpening"
  | "useOpeningMessage"
  | "useObservedSessionId"
  | "conversationKey"
  | "subscribeDraftOpened"
>;

/** Owns the page a conversation starts on, until its first message gives it a Session. */
export function createSessionDraft(
  navigation: Navigator,
  sessionStore: AgentSessionStore,
  goToSession: (id: string) => void,
) {
  const useStore = sessionStore.store;
  const openedListeners = new Set<(sessionId: string) => void>();
  let draftKey: string = crypto.randomUUID();
  const conversationKeys = new Map<string, string>();

  const port: SessionDraftPort = {
    useDraftPlace: () => useStore((state) => state.draftPlace),
    getDraftPlace: () => useStore.getState().draftPlace,
    setDraftPlace: (place) => useStore.getState().setDraftPlace(place),
    startDraft: (place) => {
      if (place) useStore.getState().setDraftPlace(place);
      goToSession("");
    },
    beginDraftOpening: (message) => {
      if (useStore.getState().draftOpening) return null;
      let opening: { message?: Message; sessionId?: string } = { message };
      useStore.getState().setDraftOpening(opening);
      const owned = () => useStore.getState().draftOpening === opening;
      return {
        prepare(sessionId) {
          if (!owned()) return;
          opening = { message, sessionId };
          useStore.getState().setDraftOpening(opening);
        },
        show() {
          const { sessionId } = opening;
          if (!sessionId || !owned() || navigation.get().session) return false;
          conversationKeys.set(sessionId, draftKey);
          draftKey = crypto.randomUUID();
          for (const listener of openedListeners) {
            listener(sessionId);
          }
          // Only the Session changes. What is open around the conversation stays.
          navigation.go({ ...navigation.get(), session: sessionId }, { replace: true });
          return true;
        },
        release() {
          if (owned()) useStore.getState().setDraftOpening(null);
        },
      };
    },
    useDraftOpening: () => useStore((state) => state.draftOpening !== null),
    useOpeningMessage: () => {
      const isDraft = navigation.useLocation((location) => !location.session);
      return useStore((state) => (isDraft ? state.draftOpening?.message : undefined));
    },
    useObservedSessionId: () => {
      const active = navigation.useLocation((location) => location.session);
      return useStore((state) => state.draftOpening?.sessionId) ?? active;
    },
    conversationKey: (sessionId) =>
      sessionId ? (conversationKeys.get(sessionId) ?? sessionId) : draftKey,
    subscribeDraftOpened: (listener) => {
      openedListeners.add(listener);
      return () => openedListeners.delete(listener);
    },
  };
  return {
    port,
    forgetSession: (sessionId: string) => conversationKeys.delete(sessionId),
    dispose() {
      openedListeners.clear();
    },
  };
}
