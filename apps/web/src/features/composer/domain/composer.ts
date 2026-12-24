import { DraftContent, type ImageReadResult } from "./draft";
import { ComposerDraft, type DurableComposerDraft } from "./composerDraft";

const SCRATCH_SESSION_ID = "";
const HISTORY_CAP = 50;

type Recall =
  { readonly active: false } | { readonly active: true; at: number; saved: DraftContent };

const NOT_RECALLING: Recall = { active: false };

export class Composer {
  private constructor(
    private readonly drafts: ReadonlyMap<string, ComposerDraft>,
    private readonly rings: ReadonlyMap<string, readonly string[]>,
    readonly activeSessionId: string,
    private readonly recall: Recall,
  ) {}

  static empty(): Composer {
    return new Composer(
      new Map([[SCRATCH_SESSION_ID, ComposerDraft.empty()]]),
      new Map(),
      SCRATCH_SESSION_ID,
      NOT_RECALLING,
    );
  }

  static restoreDrafts(texts: ReadonlyMap<string, DurableComposerDraft>): Composer {
    const drafts = new Map<string, ComposerDraft>();
    for (const [sessionId, text] of texts) {
      drafts.set(sessionId, ComposerDraft.restore(text));
    }
    return new Composer(drafts, new Map(), SCRATCH_SESSION_ID, NOT_RECALLING);
  }

  get draft(): ComposerDraft {
    return this.drafts.get(this.activeSessionId) ?? ComposerDraft.empty();
  }

  get isRecalling(): boolean {
    return this.recall.active;
  }

  sessionsWithInput(): string[] {
    return [...this.drafts].flatMap(([sessionId, draft]) =>
      sessionId !== SCRATCH_SESSION_ID && draft.hasInput ? [sessionId] : [],
    );
  }

  durableDrafts(): Map<string, DurableComposerDraft> {
    const texts = new Map<string, DurableComposerDraft>();
    for (const [sessionId, draft] of this.drafts) {
      const saved = draft.durableContent();
      if (!saved.content.isEmpty || saved.beforeEditor.length || saved.afterEditor.length)
        texts.set(sessionId, saved);
    }
    return texts;
  }

  hydrateDrafts(
    texts: ReadonlyMap<string, DurableComposerDraft>,
    touched: ReadonlySet<string>,
  ): Composer {
    const restored = Composer.restoreDrafts(texts);
    const drafts = new Map(this.drafts);
    for (const [sessionId, draft] of restored.drafts) {
      if (!touched.has(sessionId)) {
        const current = drafts.get(sessionId);
        drafts.set(sessionId, current ? current.hydrate(draft) : draft);
      }
    }
    return new Composer(drafts, this.rings, this.activeSessionId, this.recall);
  }

  // An unchanged draft is not an edit, so restoring recalled text into the editor keeps the recall.
  edit(
    change: (draft: ComposerDraft) => ComposerDraft,
    sessionId = this.activeSessionId,
  ): Composer {
    const current = this.drafts.get(sessionId) ?? ComposerDraft.empty();
    const draft = change(current);
    if (draft === current) return this;
    const recall = sessionId === this.activeSessionId ? NOT_RECALLING : this.recall;
    return this.replaceDraft(draft, recall, sessionId);
  }

  /** The session whose draft holds an attachment. */
  holderOf(attachmentId: string): string | undefined {
    for (const [sessionId, draft] of this.drafts)
      if (draft.attachment(attachmentId)) return sessionId;
  }

  clear(): Composer {
    return this.replaceDraft(ComposerDraft.empty(), NOT_RECALLING);
  }

  settleImageRead(sessionId: string, id: string, result: ImageReadResult): Composer {
    const draft = this.drafts.get(sessionId);
    if (!draft) return this;
    const settled = draft.settleImageRead(id, result);
    if (settled === draft) return this;
    return new Composer(
      new Map(this.drafts).set(sessionId, settled),
      this.rings,
      this.activeSessionId,
      this.recall,
    );
  }

  consumeDraft(sessionId: string, draft: ComposerDraft): Composer {
    if (!draft.attachmentsReady || !this.drafts.has(sessionId)) return this;
    return this.record(draft.value, sessionId).detachDraft(sessionId, draft);
  }

  detachDraft(sessionId: string, draft: ComposerDraft): Composer {
    if (this.drafts.get(sessionId) !== draft) return this;
    return this.replaceDraft(
      ComposerDraft.empty(),
      sessionId === this.activeSessionId ? NOT_RECALLING : this.recall,
      sessionId,
    );
  }

  activate(sessionId: string): Composer {
    const admitted = this.drafts.has(sessionId);
    if (admitted && sessionId === this.activeSessionId) return this;
    const drafts = admitted
      ? this.drafts
      : new Map(this.drafts).set(sessionId, ComposerDraft.empty());
    return new Composer(drafts, this.rings, sessionId, NOT_RECALLING);
  }

  moveDraft(from: string, to: string, newId: () => string): Composer {
    const moving = this.drafts.get(from);
    if (!moving || moving.isEmpty || from === to) return this;
    const waiting = this.drafts.get(to) ?? ComposerDraft.empty();
    const drafts = new Map(this.drafts)
      .set(to, waiting.prependRecoveredInput(moving, newId))
      .set(from, ComposerDraft.empty());
    return new Composer(drafts, this.rings, this.activeSessionId, NOT_RECALLING);
  }

  recoverDraft(
    sessionId: string,
    recovered: ComposerDraft,
    newId: () => string,
    replaceIfUnchanged?: ComposerDraft,
  ) {
    const current = this.drafts.get(sessionId);
    if (!current) return null;
    const replaced = current === replaceIfUnchanged;
    const draft = replaced ? recovered : current.prependRecoveredInput(recovered, newId);
    const recall = sessionId === this.activeSessionId ? NOT_RECALLING : this.recall;
    return { composer: this.replaceDraft(draft, recall, sessionId), replaced };
  }

  discardSession(sessionId: string): Composer {
    if (sessionId === SCRATCH_SESSION_ID) return this;
    const drafts = new Map(this.drafts);
    const rings = new Map(this.rings);
    drafts.delete(sessionId);
    rings.delete(sessionId);
    return new Composer(drafts, rings, this.activeSessionId, NOT_RECALLING);
  }

  private record(text: string, sessionId: string): Composer {
    if (!text.trim()) return this;
    const ring = this.rings.get(sessionId) ?? [];
    const recorded =
      ring[ring.length - 1] === text
        ? this
        : this.withRing([...ring, text].slice(-HISTORY_CAP), sessionId);
    return sessionId === this.activeSessionId ? recorded.withRecall(NOT_RECALLING) : recorded;
  }

  recallOlder(): Composer | null {
    const ring = this.ring();
    if (ring.length === 0) return null;
    const at = this.recall.active ? Math.min(this.recall.at + 1, ring.length - 1) : 0;
    const saved = this.recall.active ? this.recall.saved : this.draft.content;
    return this.replaceDraft(
      this.draft.withContent(DraftContent.fromText(ring[ring.length - 1 - at]!)),
      {
        active: true,
        at,
        saved,
      },
    );
  }

  recallNewer(): Composer | null {
    if (!this.recall.active) return null;
    const at = this.recall.at - 1;
    const ring = this.ring();
    if (at < 0) return this.replaceDraft(this.draft.withContent(this.recall.saved), NOT_RECALLING);
    return this.replaceDraft(
      this.draft.withContent(DraftContent.fromText(ring[ring.length - 1 - at]!)),
      {
        ...this.recall,
        at,
      },
    );
  }

  private ring(): readonly string[] {
    return this.rings.get(this.activeSessionId) ?? [];
  }

  private withRing(ring: readonly string[], sessionId: string): Composer {
    return new Composer(
      this.drafts,
      new Map(this.rings).set(sessionId, ring),
      this.activeSessionId,
      this.recall,
    );
  }

  private withRecall(recall: Recall): Composer {
    return new Composer(this.drafts, this.rings, this.activeSessionId, recall);
  }

  private replaceDraft(
    draft: ComposerDraft,
    recall: Recall,
    sessionId = this.activeSessionId,
  ): Composer {
    return new Composer(
      new Map(this.drafts).set(sessionId, draft),
      this.rings,
      this.activeSessionId,
      recall,
    );
  }
}
