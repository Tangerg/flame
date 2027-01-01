import * as stylex from "@stylexjs/stylex";
import type { KeyboardEvent, ReactNode, Ref } from "react";
import { isImeKey, isUndoKey } from "../keyboard";
import { RecordGroup } from "./records";
import { layout } from "../tokens.stylex";

const styles = stylex.create({
  root: { minWidth: 0 },
  columns: {
    display: "flex",
    flexWrap: "wrap",
    // The fill of what is chosen reaches past the text.
    gap: layout.sectionGap,
    alignItems: "flex-start",
  },
  editor: { flex: "3 1 22rem", minWidth: 0 },
  inspector: { flex: "2 1 16rem", minWidth: 0 },
});

export interface EditorSurfaceProps {
  ref?: Ref<HTMLDivElement>;
  label: string;
  children: ReactNode;
  inspector?: ReactNode;
  onUndo?(): void;
  onClearSelection?(): void;
}

export function EditorSurface({
  ref,
  label,
  children,
  inspector,
  onUndo,
  onClearSelection,
}: EditorSurfaceProps) {
  function keys(event: KeyboardEvent<HTMLDivElement>) {
    const target = event.target as HTMLElement;
    if (
      event.defaultPrevented ||
      isImeKey(event.nativeEvent) ||
      !event.currentTarget.contains(target)
    ) {
      return;
    }
    if (event.key === "Escape" && onClearSelection) {
      event.preventDefault();
      event.stopPropagation();
      if (!event.repeat) onClearSelection();
      return;
    }
    if (
      onUndo &&
      isUndoKey(event.nativeEvent) &&
      !target.isContentEditable &&
      !target.closest("input,textarea,select")
    ) {
      event.preventDefault();
      event.stopPropagation();
      onUndo();
    }
  }
  return (
    <div
      ref={ref}
      data-slot="editor-surface"
      tabIndex={-1}
      role="group"
      aria-label={label}
      aria-keyshortcuts={onUndo ? "Control+z Meta+z" : undefined}
      onKeyDown={keys}
      {...stylex.props(styles.root, !!inspector && styles.columns)}
    >
      <RecordGroup data-slot="editor-main" {...stylex.props(styles.editor)}>
        {children}
      </RecordGroup>
      {inspector && (
        <RecordGroup
          data-slot="editor-inspector"
          {...stylex.props(styles.inspector)}
        >
          {inspector}
        </RecordGroup>
      )}
    </div>
  );
}
