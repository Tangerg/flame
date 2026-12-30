import * as stylex from "@stylexjs/stylex";
import { useMemo, useRef, type ReactNode } from "react";
import { FileResult } from "../basic/file-name";
import { InlineAutocomplete } from "./inline-autocomplete";
import { isFindKey, isImeKey } from "../keyboard";
import { Notice } from "../basic/notice";

const styles = stylex.create({
  view: {
    display: "grid",
    gridTemplateRows: "auto minmax(0, 1fr)",
    gridTemplateColumns: "minmax(0, 1fr)",
    flex: "1 1 0",
    minWidth: 0,
    minHeight: 0,
  },
  // The results lie over the files, which keep their place under them.
  below: { gridArea: "2 / 1", minWidth: 0, minHeight: 0 },
  files: { display: "flex", flexDirection: "column" },
  covered: { visibility: "hidden" },
});

/** Finds a file by its name, above the files it looks through. */
export function FileFilter({
  labels,
  query,
  onQueryChange,
  paths,
  currentPath,
  pending,
  failure,
  onOpen,
  children,
}: {
  labels: {
    filter: string;
    clear: string;
    results: string;
    none: string;
    loading: string;
  };
  query: string;
  onQueryChange(query: string): void;
  /** What was found. Without a query there is nothing to show but the files. */
  paths: readonly string[] | undefined;
  currentPath: string | null;
  pending?: boolean;
  failure?: { message: string; retryLabel: string; onRetry(): void };
  onOpen(path: string, field: HTMLElement): void;
  children: ReactNode;
}) {
  const input = useRef<HTMLInputElement>(null);
  const files = useRef<HTMLDivElement>(null);
  const matches = useMemo(
    () => paths?.map((id) => ({ id, label: <FileResult path={id} /> })),
    [paths],
  );
  const results = failure || (pending && !matches) ? [] : matches;
  const covered = results !== undefined;
  return (
    <div
      onKeyDown={(event) => {
        if (event.defaultPrevented || !isFindKey(event.nativeEvent)) return;
        event.preventDefault();
        input.current?.focus();
        input.current?.select();
      }}
      // The field would keep the arrow for a list it does not have.
      onKeyDownCapture={(event) => {
        if (
          covered ||
          event.key !== "ArrowDown" ||
          event.target !== input.current ||
          isImeKey(event.nativeEvent)
        ) {
          return;
        }
        const target = files.current?.querySelector<HTMLElement>(
          '[role="treegrid"], button:not(:disabled)',
        );
        if (!target) return;
        event.preventDefault();
        event.stopPropagation();
        target.focus();
      }}
      {...stylex.props(styles.view)}
    >
      <InlineAutocomplete
        label={labels.results}
        variant="compact"
        search={{
          ref: input,
          label: labels.filter,
          clearLabel: labels.clear,
          value: query,
          onValueChange: onQueryChange,
        }}
        results={results}
        listClassName={stylex.props(styles.below).className}
        currentId={currentPath}
        onSelect={({ id }, field) => onOpen(id, field)}
        empty={
          failure ? (
            <Notice
              status="danger"
              action={{
                label: failure.retryLabel,
                onClick: failure.onRetry,
                finalFocus: input,
                isPending: pending,
              }}
            >
              {failure.message}
            </Notice>
          ) : pending ? (
            labels.loading
          ) : (
            labels.none
          )
        }
      />
      <div
        ref={files}
        inert={covered}
        {...stylex.props(styles.below, styles.files, covered && styles.covered)}
      >
        {children}
      </div>
    </div>
  );
}
