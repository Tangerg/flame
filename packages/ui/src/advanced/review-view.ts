import { useCallback, useRef, useState, type Ref } from "react";
import { useSharedRef } from "../shared-ref";
import { useDiffWidth } from "./diff-layout";
import type {
  ReviewPosition,
  ReviewReader,
  ReviewSourceFile,
} from "./source-renderers";

export interface ReviewBookmark {
  readonly split: boolean;
  readonly folds: ReadonlyMap<string, boolean>;
  readonly position?: ReviewPosition;
}

export function useReviewView({
  initial,
  reader: externalReader,
}: {
  initial?: Partial<ReviewBookmark>;
  reader?: Ref<ReviewReader>;
} = {}) {
  const reader = useRef<ReviewReader>(null);
  const position = useRef(initial?.position);
  const pendingNote = useRef<string>(undefined);
  const [preferSplit, setSplit] = useState(initial?.split ?? false);
  const { measure, canSplit } = useDiffWidth();
  const [folds, setFolds] = useState<ReadonlyMap<string, boolean>>(
    () => initial?.folds ?? new Map(),
  );

  const keep = useCallback((source: ReviewReader | null) => {
    reader.current = source;
    return () => {
      position.current = source?.position();
      reader.current = null;
    };
  }, []);
  const attach = useSharedRef(keep, externalReader);
  const initialPosition = () => position.current;

  const fold = useCallback((path: string, collapsed: boolean | undefined) => {
    setFolds((current) => {
      const next = new Map(current);
      if (collapsed === undefined) {
        next.delete(path);
      } else {
        next.set(path, collapsed);
      }
      return next;
    });
  }, []);

  const focusNote = (id: string | undefined) => {
    pendingNote.current = id;
  };

  const isCollapsed = useCallback(
    (file: ReviewSourceFile) => folds.get(file.path) ?? file.collapsed ?? false,
    [folds],
  );

  return {
    reader,
    attach,
    initialPosition,
    measure,
    canSplit,
    split: canSplit && preferSplit,
    setSplit,
    isCollapsed,
    foldAll(files: readonly ReviewSourceFile[], collapsed: boolean) {
      setFolds(new Map(files.map(({ path }) => [path, collapsed])));
    },
    fold,
    focusNote,
    takesFocus: (id: string) => (editor?: HTMLElement) => {
      if (id !== pendingNote.current) return false;
      pendingNote.current = undefined;
      if (editor) reader.current?.show(editor);
      return true;
    },
    bookmark(): ReviewBookmark {
      return {
        split: preferSplit,
        folds,
        position: reader.current?.position() ?? position.current,
      };
    },
  };
}

export type ReviewView = ReturnType<typeof useReviewView>;
