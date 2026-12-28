import * as stylex from "@stylexjs/stylex";
import { useMemo, useRef, type ReactNode } from "react";
import { FileResult } from "./file-name";
import { InlineAutocomplete } from "./inline-autocomplete";
import { isFindKey, isImeKey } from "./keyboard";
import { Notice } from "./notice";
import { color, layout, radius, space, surface, type } from "./tokens.stylex";

const inset = `calc(${layout.compactGutter} - ${layout.controlGap})`;

const styles = stylex.create({
  view: {
    display: "grid",
    gridTemplateRows: "auto minmax(0, 1fr)",
    gridTemplateColumns: "minmax(0, 1fr)",
    flex: "1 1 0",
    minWidth: 0,
    minHeight: 0,
  },
  header: {
    paddingInline: layout.controlGap,
    paddingBlockStart: layout.controlGap,
  },
  field: {
    "--control-height-md": "var(--control-height-sm)",
    "--field-text-size": "var(--fs-ui-sm)",
    "--search-field-inset": inset,
    borderRadius: radius.row,
  },
  // The results lie over the files, which keep their place under them.
  below: { gridArea: "2 / 1", minWidth: 0, minHeight: 0 },
  files: { display: "flex", flexDirection: "column" },
  covered: { visibility: "hidden" },
  results: {
    overflowY: "auto",
    overscrollBehavior: "contain",
    paddingBlock: layout.controlGap,
    scrollPaddingBlock: layout.controlGap,
  },
  status: { paddingInline: layout.compactGutter, color: color.muted },
  row: {
    display: "flex",
    marginInline: layout.controlGap,
    paddingInline: inset,
    paddingBlock: space.s1,
    lineHeight: "1.25rem",
    borderRadius: radius.row,
    cursor: "var(--cursor-interactive)",
    backgroundColor: {
      default: null,
      ":is([data-highlighted])": surface.navHover,
    },
  },
  current: {
    backgroundColor: {
      default: surface.navCurrent,
      ":is([data-highlighted])": surface.navCurrentHover,
    },
  },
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
  const matches = useMemo(() => paths?.map((id) => ({ id })), [paths]);
  const results = failure || (pending && !matches) ? [] : matches;
  const covered = results !== undefined;
  const slot = (...style: stylex.StyleXStyles[]) =>
    stylex.props(...style).className;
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
        )
          return;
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
        inputRef={input}
        label={labels.results}
        placeholder={labels.filter}
        clearLabel={labels.clear}
        value={query}
        onValueChange={onQueryChange}
        results={results}
        classNames={{
          header: slot(styles.header),
          field: slot(styles.field),
          list: slot(styles.below, styles.results),
        }}
        emptyContent={
          <div {...stylex.props(styles.status, type.uiSm)}>
            {failure ? (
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
            ) : (
              <p role="status">{pending ? labels.loading : labels.none}</p>
            )}
          </div>
        }
        renderItem={({ id: path }) => {
          const current = path === currentPath;
          return (
            <div
              aria-current={current || undefined}
              onClick={() => input.current && onOpen(path, input.current)}
              {...stylex.props(
                styles.row,
                type.uiSm,
                current && styles.current,
              )}
            >
              <FileResult path={path} />
            </div>
          );
        }}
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
