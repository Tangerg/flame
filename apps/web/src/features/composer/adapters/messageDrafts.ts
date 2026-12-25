import { create } from "zustand";
import { useShallow } from "zustand/react/shallow";
import { fileToInputImage } from "@/features/composer/adapters/imageFiles";
import { type MessageDraft, type MessageDrafts } from "@/features/composer/application/state";
import { ComposerDraft } from "@/features/composer/domain/composerDraft";

type SessionMessageDraft = MessageDraft & { readonly sessionId: string };

const newAttachmentId = () => crypto.randomUUID();

export function createMessageDrafts(): MessageDrafts & {
  discardSession(sessionId: string): void;
} {
  const useDrafts = create<ReadonlyMap<string, SessionMessageDraft>>()(() => new Map());
  const update = (messageId: string, change: Partial<MessageDraft>) =>
    useDrafts.setState((drafts) => {
      const current = drafts.get(messageId);
      return current ? new Map(drafts).set(messageId, { ...current, ...change }) : drafts;
    }, true);
  const keep = (kept: (messageId: string, draft: SessionMessageDraft) => boolean) =>
    useDrafts.setState(
      (drafts) => new Map([...drafts].filter(([id, draft]) => kept(id, draft))),
      true,
    );
  const change: MessageDrafts["change"] = (messageId, edit) => {
    const current = useDrafts.getState().get(messageId)?.draft;
    if (!current) return undefined;
    const draft = edit(current);
    if (draft !== current) update(messageId, { draft });
    return draft;
  };
  return {
    useDraft: (messageId) => useDrafts((drafts) => drafts.get(messageId) ?? null),
    useEditedMessages: (sessionId) =>
      useDrafts(
        useShallow((drafts) =>
          [...drafts].flatMap(([id, draft]) => (draft.sessionId === sessionId ? [id] : [])),
        ),
      ),
    begin: (sessionId, messageId, input) => {
      const draft = ComposerDraft.fromInput(input, newAttachmentId);
      useDrafts.setState(
        (drafts) => new Map(drafts).set(messageId, { sessionId, draft, restoresFiles: false }),
        true,
      );
    },
    change,
    setRestoresFiles: (messageId, restoresFiles) => update(messageId, { restoresFiles }),
    addImageFiles: async (messageId, files) => {
      const images = files.map((file) => ({ file, id: newAttachmentId(), name: file.name }));
      change(messageId, (draft) =>
        draft.beginImageRead(images.map(({ id, name }) => ({ id, name }))),
      );
      for (const { file, id } of images) {
        const read = await fileToInputImage(file).then(
          (image) => ({ status: "ready", image }) as const,
          () => ({ status: "failed" }) as const,
        );
        change(messageId, (draft) => draft.settleImageRead(id, read));
      }
    },
    discard: (messageId) => {
      const discarded = useDrafts.getState().get(messageId)?.draft;
      keep((id) => id !== messageId);
      return discarded;
    },
    discardSession: (sessionId) => keep((_, draft) => draft.sessionId !== sessionId),
  };
}
