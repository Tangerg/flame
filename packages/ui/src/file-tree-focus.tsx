import {
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentPropsWithRef,
  type RefObject,
} from "react";
import { ListLayout, type Tree } from "react-aria-components";
import { useContentVisible } from "./content-visibility";

export class FileTreeLayout extends ListLayout<unknown> {
  protected override shouldInvalidateEverything(
    context: Parameters<ListLayout<unknown>["update"]>[0],
  ): boolean {
    const { heightChanged, widthChanged } = context;
    return super.shouldInvalidateEverything(
      heightChanged && !widthChanged
        ? { ...context, sizeChanged: false }
        : context,
    );
  }
}

export function useReveal(
  tree: RefObject<HTMLDivElement | null>,
  rows: FileTreeLayout,
  lastFilePath: string | null,
  expandedDirs: readonly string[],
  onExpandedChange: (paths: string[]) => void,
) {
  const visible = useContentVisible();
  const revealed = useRef<string | null>(null);
  const pending = useRef<string | null>(null);
  useLayoutEffect(() => {
    if (!visible || revealed.current === lastFilePath) return;
    revealed.current = lastFilePath;
    pending.current = null;
    if (!lastFilePath || lastFilePath.startsWith("/")) return;
    pending.current = lastFilePath;
    const parts = lastFilePath.split("/").slice(0, -1);
    const closed = parts
      .map((_, depth) => parts.slice(0, depth + 1).join("/"))
      .filter((folder) => !expandedDirs.includes(folder));
    if (closed.length > 0) onExpandedChange([...expandedDirs, ...closed]);
  }, [visible, lastFilePath, expandedDirs, onExpandedChange]);
  return {
    arrange(state: FileTreeState) {
      const viewport = tree.current;
      const path = pending.current;
      if (!viewport || path === null || !hasFocusableFile(state, path)) return;
      const row = rows.getLayoutInfo(path)?.rect;
      if (!row) return;
      pending.current = null;
      const { scrollTop, clientHeight } = viewport;
      if (row.y < scrollTop || row.maxY > scrollTop + clientHeight) {
        viewport.scrollTop = row.y - (clientHeight - row.height) / 2;
      }
    },
    cancel() {
      pending.current = null;
    },
  };
}

type FileTreeState = Parameters<
  NonNullable<ComponentPropsWithRef<typeof Tree>["render"]>
>[1]["state"];

function hasFocusableFile(state: FileTreeState, path: string): boolean {
  return (
    !state.selectionManager.isDisabled(path) &&
    [...state.collection].some(
      (item) => item.type === "item" && item.key === path,
    )
  );
}

export function TreeScrollPort({
  restoreFileFocus,
  state,
  tree,
  onArranged,
  ...props
}: ComponentPropsWithRef<"div"> & {
  state: FileTreeState;
  restoreFileFocus: RefObject<((path: string) => boolean) | null>;
  tree: RefObject<HTMLDivElement | null>;
  onArranged(state: FileTreeState): void;
}) {
  useLayoutEffect(() => onArranged(state));
  const visible = useContentVisible();
  const [returningPath, setReturningPath] = useState<string | null>(null);
  const parkingFocus = useRef(false);
  const { selectionManager } = state;
  useImperativeHandle(
    restoreFileFocus,
    () => (path) => {
      const viewport = tree.current;
      if (!visible || !viewport) return false;
      parkingFocus.current = true;
      viewport.focus({ preventScroll: true });
      parkingFocus.current = false;
      if (viewport.ownerDocument.activeElement !== viewport) return false;
      // React Aria can still render the previous collection in the return commit.
      setReturningPath(path);
      return true;
    },
    [tree, visible],
  );
  useLayoutEffect(() => {
    if (returningPath === null) return;
    const viewport = tree.current;
    if (
      !visible ||
      !viewport ||
      viewport.ownerDocument.activeElement !== viewport
    ) {
      setReturningPath(null);
      return;
    }
    if (hasFocusableFile(state, returningPath)) {
      if (!selectionManager.isFocused) selectionManager.setFocused(true);
      selectionManager.setFocusedKey(returningPath);
    }
  }, [returningPath, selectionManager, state, tree, visible]);

  return (
    <div
      {...props}
      onFocusCapture={(event) => {
        props.onFocusCapture?.(event);
        const { currentTarget: viewport, target } = event;
        if (target === viewport && parkingFocus.current) {
          selectionManager.setFocusedKey(null);
          selectionManager.setFocused(true);
        }
        if (
          returningPath === null ||
          target === viewport ||
          !viewport.contains(target)
        ) {
          return;
        }
        setReturningPath(null);
        if (
          !(target instanceof HTMLElement) ||
          target.dataset.filePath !== returningPath
        ) {
          return;
        }
        const bounds = target.getBoundingClientRect();
        const top = viewport.getBoundingClientRect().top + viewport.clientTop;
        const bottom = top + viewport.clientHeight;
        if (bounds.top < top) {
          viewport.scrollTop += bounds.top - top;
        } else if (bounds.bottom > bottom) {
          viewport.scrollTop += bounds.bottom - bottom;
        }
      }}
      onBlurCapture={(event) => {
        props.onBlurCapture?.(event);
        if (!event.currentTarget.contains(event.relatedTarget)) {
          setReturningPath(null);
        }
      }}
    />
  );
}
