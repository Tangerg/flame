import { useCallback, useRef, useState, type RefObject } from "react";
import { useFontSize } from "./font-scale";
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
  reader?: RefObject<ReviewReader | null>;
} = {}) {
  const localReader = useRef<ReviewReader>(null);
  const reader = externalReader ?? localReader;
  const position = useRef(initial?.position);
  const pendingNote = useRef<string>(undefined);
  const [preferSplit, setSplit] = useState(initial?.split ?? false);
  const [canSplit, setCanSplit] = useState(false);
  const font = useFontSize();
  const [folds, setFolds] = useState<ReadonlyMap<string, boolean>>(
    () => initial?.folds ?? new Map(),
  );

  const measure = useCallback(
    (node: HTMLDivElement | null) => {
      if (!node) return;
      const resize = () => {
        const width = node.clientWidth;
        if (width) setCanSplit(width >= 2 * Math.max(176, 13 * font));
      };
      resize();
      const observer = new ResizeObserver(resize);
      observer.observe(node);
      return () => observer.disconnect();
    },
    [font],
  );

  const attach = useCallback(
    (source: ReviewReader | null) => {
      reader.current = source;
      return () => {
        position.current = source?.position();
        reader.current = null;
      };
    },
    [reader],
  );

  const fold = useCallback((path: string, collapsed: boolean | undefined) => {
    setFolds((current) => {
      const next = new Map(current);
      if (collapsed === undefined) next.delete(path);
      else next.set(path, collapsed);
      return next;
    });
  }, []);

  const focusNote = useCallback((id: string | undefined) => {
    pendingNote.current = id;
  }, []);

  const isCollapsed = useCallback(
    (file: ReviewSourceFile) => folds.get(file.path) ?? file.collapsed ?? false,
    [folds],
  );

  return {
    reader,
    attach,
    position,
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
    takesFocus: (id: string) => () => {
      if (id !== pendingNote.current) return false;
      pendingNote.current = undefined;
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
