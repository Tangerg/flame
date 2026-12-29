import type { ImageReadResult } from "@/features/composer/domain/draft";
import { fileToInputImage } from "./imageFiles";
import type { RuntimeDrafts } from "./runtimeDrafts";

interface ImageRead {
  readonly drafts: RuntimeDrafts;
  sessionId: string;
  readonly id: string;
  readonly file: File;
  readonly controller: AbortController;
}

/** Reads chosen images one after another into the drafts that wait for them. */
export class ImageReads {
  private waiting: ImageRead[] = [];
  private active: ImageRead | null = null;

  add(
    drafts: RuntimeDrafts,
    sessionId: string,
    images: readonly { readonly id: string; readonly file: File }[],
  ) {
    for (const { id, file } of images) {
      this.waiting.push({ drafts, sessionId, id, file, controller: new AbortController() });
    }
    this.readNext();
  }

  /** A draft that moves takes its reads along, including those still queued. */
  move(drafts: RuntimeDrafts, from: string, to: string) {
    for (const read of this.unfinished()) {
      if (read.drafts === drafts && read.sessionId === from) read.sessionId = to;
    }
  }

  /** Cancels every read of these drafts, or only those of a session or of one image. */
  cancel(drafts: RuntimeDrafts, sessionId?: string, id?: string) {
    const canceled = this.unfinished().filter(
      (read) =>
        read.drafts === drafts &&
        (sessionId === undefined || read.sessionId === sessionId) &&
        (id === undefined || read.id === id),
    );
    if (!canceled.length) return;
    this.waiting = this.waiting.filter((read) => !canceled.includes(read));
    for (const { controller } of canceled) {
      controller.abort();
    }
    // The user can revisit this store and remove a canceled attachment.
    drafts.publish((state) => ({
      composer: canceled.reduce(
        (composer, read) => composer.settleImageRead(read.sessionId, read.id, { status: "failed" }),
        state.composer,
      ),
    }));
  }

  private unfinished(): ImageRead[] {
    return this.active ? [this.active, ...this.waiting] : this.waiting;
  }

  private readNext() {
    if (this.active) return;
    const read = this.waiting.shift();
    if (!read) return;
    this.active = read;
    void fileToInputImage(read.file, read.controller.signal)
      .then(
        (image) => settle(read, { status: "ready", image }),
        () => settle(read, { status: "failed" }),
      )
      .finally(() => {
        this.active = null;
        this.readNext();
      });
  }
}

function settle({ drafts, sessionId, id, controller }: ImageRead, result: ImageReadResult) {
  if (controller.signal.aborted) return;
  drafts.publish((before) => {
    const composer = before.composer.settleImageRead(sessionId, id, result);
    if (before.heldDraft !== before.composer.draft) return { composer };
    // A held send waits for its images. One that cannot be read is worth another look first.
    return { composer, heldDraft: result.status === "ready" ? composer.draft : null };
  });
}
