import { encodeTarget, parseTarget, type RenderTarget } from "./targets";

export interface Selection {
  readonly id: string;
  readonly revision: string;
}

interface DocumentSelection extends Selection {
  readonly changes?: true;
  readonly object?: string;
  readonly render?: RenderTarget;
}

interface NavigationSnapshot {
  readonly selection?: DocumentSelection;
  readonly link?:
    | { status: "opening" }
    | { status: "unknown"; target: string }
    | { status: "failed"; error: unknown };
}

/** Nothing is opened, so the list of documents shows. */
export function showsArchive({ selection, link }: NavigationSnapshot): boolean {
  return selection === undefined && link === undefined;
}

function sameSelection(a?: Selection, b?: Selection): boolean {
  return a?.id === b?.id && a?.revision === b?.revision;
}

function selectionTarget(selection?: DocumentSelection): string | null {
  return selection
    ? encodeTarget({
        document: selection.id,
        revision: selection.revision,
        object: selection.object,
        render: selection.render,
      })
    : null;
}

export class DocumentNavigation {
  #view: NavigationSnapshot = {};
  // A head read can outlive the link that requested it.
  #pendingLink?: AbortController;
  readonly #listeners = new Set<() => void>();

  constructor(
    private readonly signal: AbortSignal,
    private readonly readHead: (
      id: string,
      signal: AbortSignal,
    ) => Promise<string>,
    private readonly changed: (previous?: Selection, next?: Selection) => void,
    private readonly replaceTarget?: (target: string | null) => void,
  ) {}

  snapshot = () => this.#view;

  subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  open = (selection: DocumentSelection) => {
    if (this.signal.aborted) return;
    this.#retireLink();
    this.#choose({ ...selection });
  };

  replace(previous: Selection | undefined, next: Selection) {
    if (
      !this.signal.aborted &&
      !this.#pendingLink &&
      sameSelection(this.#view.selection, previous)
    ) {
      this.#choose(next);
    }
  }

  clear = (previous: Selection) => {
    if (!this.signal.aborted && sameSelection(this.#view.selection, previous)) {
      const link = this.#view.link;
      this.#select(undefined, link);
      if (!link) this.replaceTarget?.(null);
    }
  };

  showArchive = () => {
    if (this.signal.aborted) return;
    this.#retireLink();
    this.#choose();
  };

  async openLink(value: string) {
    if (this.signal.aborted) return;
    const current = this.#view.selection;
    if (!this.#view.link && value === selectionTarget(current)) {
      if (current?.object || current?.render) {
        this.#publish({ selection: { ...current } });
      }
      return;
    }
    this.#retireLink();
    const target = parseTarget(value);
    if (!target) {
      this.#publish({
        ...this.#view,
        link: { status: "unknown", target: value },
      });
      return;
    }
    const request = new AbortController();
    this.#pendingLink = request;
    const signal = AbortSignal.any([this.signal, request.signal]);
    try {
      if (target.revision === undefined) {
        this.#publish({ ...this.#view, link: { status: "opening" } });
      }
      const revision =
        target.revision ?? (await this.readHead(target.document, signal));
      if (!signal.aborted) {
        this.#select({
          id: target.document,
          revision,
          object: target.object,
          render: target.render,
        });
      }
    } catch (error) {
      if (!signal.aborted) {
        this.#publish({ ...this.#view, link: { status: "failed", error } });
      }
    } finally {
      if (this.#pendingLink === request) this.#pendingLink = undefined;
    }
  }

  #retireLink() {
    this.#pendingLink?.abort();
    this.#pendingLink = undefined;
  }

  #choose(selection?: DocumentSelection) {
    this.#select(selection);
    this.replaceTarget?.(selectionTarget(selection));
  }

  #select(selection?: DocumentSelection, link?: NavigationSnapshot["link"]) {
    const previous = this.#view.selection;
    if (!sameSelection(previous, selection)) this.changed(previous, selection);
    this.#publish({ selection, link });
  }

  #publish(view: NavigationSnapshot) {
    this.#view = view;
    for (const listener of this.#listeners) {
      listener();
    }
  }
}
