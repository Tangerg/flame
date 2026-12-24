import * as stylex from "@stylexjs/stylex";
import { useMemo, useRef, type ReactNode } from "react";
import { FileIcon } from "./file-icon";
import { FileName } from "./file-name";
import { InlineAutocomplete } from "./inline-autocomplete";
import { isFindKey, isImeKey } from "./keyboard";
import { color, layout, radius, space, surface, type } from "./tokens.stylex";
import { vocab } from "./vocabulary";

const inset = `calc(${layout.compactGutter} - ${layout.controlGap})`;

const styles = stylex.create({
  view: {
    containerName: "files",
    containerType: "inline-size",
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
    columnGap: space.s1_5,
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
  status,
  onOpen,
  children,
}: {
  labels: { filter: string; clear: string; results: string };
  query: string;
  onQueryChange(query: string): void;
  /** What was found. Without a query there is nothing to show but the files. */
  paths: readonly string[] | undefined;
  currentPath: string | null;
  /** Stands where the results would be when there are none. */
  status: ReactNode;
  onOpen(path: string, field: HTMLElement): void;
  children: ReactNode;
}) {
  const input = useRef<HTMLInputElement>(null);
  const files = useRef<HTMLDivElement>(null);
  const results = useMemo(() => paths?.map((id) => ({ id })), [paths]);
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
        event.preventDefault();
        event.stopPropagation();
        files.current
          ?.querySelector<HTMLElement>('[role="treegrid"]')
          ?.focus({ preventScroll: true });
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
          <div {...stylex.props(styles.status, type.uiSm)}>{status}</div>
        }
        renderItem={({ id: path }) => {
          const current = path === currentPath;
          return (
            <div
              aria-label={path}
              aria-current={current || undefined}
              title={path}
              onClick={() => input.current && onOpen(path, input.current)}
              {...stylex.props(
                styles.row,
                type.uiSm,
                current && styles.current,
              )}
            >
              <span {...stylex.props(vocab.firstLine)}>
                <FileIcon path={path} />
              </span>
              <FileName path={path} />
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
