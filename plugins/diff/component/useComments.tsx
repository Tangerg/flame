import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import type { HeldReferences, Translate } from "@flame/component-sdk";
import {
  ReviewNote,
  ReviewNoteEditor,
  type DiffLineRange,
  type ReviewNotePlace,
  type ReviewView,
} from "@flame/ui";
import {
  commentsText,
  commentSubject,
  placeComment,
  type CommentPlace,
  type CommentSubject,
  type ReviewComment,
} from "./comments";
import type { VisualDiff } from "./visualDiff";

/** Comments wait in the draft as one reference. They last as long as it does. */
export interface Review {
  readonly id: string;
  readonly comments: readonly ReviewComment[];
}

interface Editing extends CommentSubject {
  readonly id: string;
}

/** The comment that was being written when the reader left the page. */
export interface UnsavedComment {
  readonly editing?: Editing;
  readonly written: string;
}

const NO_COMMENTS: readonly ReviewComment[] = [];
const unobserved = () => () => undefined;

/** The reader's comments on the changes, each at the lines that it is about. */
export function useComments({
  references,
  hostPath,
  accepted,
  view,
  review: heldReview,
  onReview,
  unsaved,
  onRefusal,
  t,
}: {
  references: HeldReferences | undefined;
  hostPath: string;
  accepted: VisualDiff | undefined;
  view: ReviewView;
  review: Review | undefined;
  onReview(review: Review | undefined): void;
  unsaved: UnsavedComment | undefined;
  /** Tells whether the draft refused the comments that were given to it last. */
  onRefusal(refused: boolean): void;
  t: Translate;
}) {
  const { reader } = view;
  const [review, setReview] = useState(heldReview);
  const [editing, setEditing] = useState(unsaved?.editing);
  const written = useRef(unsaved?.written ?? "");
  const attached = useSyncExternalStore(
    references?.subscribe ?? unobserved,
    () => review !== undefined && references?.has(review.id) === true,
  );
  const comments = attached && review ? review.comments : NO_COMMENTS;

  const { places, notes, subject } = useMemo(() => {
    const places = new Map<string, CommentPlace>();
    const notes = new Map<string, ReviewNotePlace[]>();
    let subject: { path: string; lines: DiffLineRange } | undefined;
    if (accepted) {
      const written = comments.filter(({ id }) => id !== editing?.id);
      for (const comment of [...written, ...(editing ? [editing] : [])]) {
        if (comment.mode !== accepted.comparison.mode) continue;
        const place = placeComment(accepted, comment);
        if (!place) continue;
        places.set(comment.id, place);
        const { path, lines } = place;
        notes.set(path, [
          ...(notes.get(path) ?? []),
          { id: comment.id, lines },
        ]);
        if (comment === editing && lines) subject = { path, lines };
      }
    }
    return { places, notes, subject };
  }, [accepted, comments, editing]);

  const put = useCallback(
    (id: string, comments: readonly ReviewComment[]) =>
      accepted !== undefined &&
      references?.put(id, {
        label: t("comment.count", { count: comments.length }),
        text: commentsText(hostPath, comments, accepted),
      }) === true,
    [accepted, hostPath, references, t],
  );
  // The draft says where the comments are now, so it follows lines that move.
  useEffect(() => {
    if (attached && review) put(review.id, review.comments);
  }, [attached, review, put]);

  function keep(next: readonly ReviewComment[]): boolean {
    const id = attached && review ? review.id : crypto.randomUUID();
    if (next.length === 0) {
      references?.remove(id);
    } else if (!put(id, next)) {
      onRefusal(true);
      return false;
    }
    onRefusal(false);
    const kept = next.length === 0 ? undefined : { id, comments: next };
    setReview(kept);
    onReview(kept);
    return true;
  }

  function save(comment: Editing, text: string): boolean {
    const next = { ...comment, text };
    return keep(
      comments.some(({ id }) => id === comment.id)
        ? comments.map((kept) => (kept.id === comment.id ? next : kept))
        : [...comments, next],
    );
  }

  function edit(next: Editing, text = "") {
    // Starting elsewhere keeps what was being written.
    if (editing && written.current.trim()) {
      if (!save(editing, written.current.trim())) return;
    }
    written.current = text;
    view.focusNote(next.id);
    setEditing(next);
  }

  function closeEditor(id: string, kept: boolean) {
    written.current = "";
    view.focusNote(kept ? id : undefined);
    setEditing(undefined);
    if (!kept) reader.current?.focus();
  }

  const latest = useRef({ edit, accepted });
  useLayoutEffect(() => {
    latest.current = { edit, accepted };
  });
  const commentOn = useCallback(
    (path: string, lines?: DiffLineRange) => {
      const { accepted, edit } = latest.current;
      if (!accepted) return;
      // A comment on a whole file is written above its lines, which may have
      // passed while its header stayed.
      if (!lines) reader.current?.showStart(path);
      edit({
        id: crypto.randomUUID(),
        ...commentSubject(accepted, path, lines),
      });
    },
    [reader],
  );
  const canComment = references !== undefined;
  const comment = useMemo(
    () =>
      canComment ? { label: t("comment.add"), select: commentOn } : undefined,
    [canComment, commentOn, t],
  );

  const detailOf = ({ lines, outdated }: CommentPlace) =>
    outdated
      ? t("comment.outdated")
      : lines && lines.start < lines.end
        ? t("comment.lines", { start: lines.start, end: lines.end })
        : undefined;

  function renderNote(id: string) {
    const place = places.get(id);
    if (!place) return null;
    const kept = comments.find((comment) => comment.id === id);
    if (editing?.id === id) {
      return (
        <ReviewNoteEditor
          key={id}
          detail={detailOf(place)}
          text={written.current}
          savedText={kept?.text}
          labels={{
            field: t("comment.add"),
            placeholder: t("comment.placeholder"),
            save: t(kept ? "common.save" : "comment.add"),
            cancel: t("common.cancel"),
          }}
          takesFocus={view.takesFocus(id)}
          onTextChange={(text) => {
            written.current = text;
          }}
          onSave={(text) => {
            if (save(editing, text)) closeEditor(id, true);
          }}
          onCancel={() => closeEditor(id, kept !== undefined)}
        />
      );
    }
    return (
      kept && (
        <ReviewNote
          key={id}
          detail={detailOf(place)}
          removal={{
            label: t("comment.remove"),
            remove() {
              keep(comments.filter((comment) => comment !== kept));
              reader.current?.focus();
            },
          }}
          takesFocus={view.takesFocus(id)}
          onEdit={() => {
            const { text, ...subject } = kept;
            edit(subject, text);
          }}
        >
          {kept.text}
        </ReviewNote>
      )
    );
  }

  return {
    /** Starts a comment on some lines, or on a whole file. */
    comment,
    /** The notes of each file, by its path. */
    notes,
    /** The lines that the open editor is about. */
    subject,
    renderNote,
    unsaved: (): UnsavedComment => ({ editing, written: written.current }),
  };
}
