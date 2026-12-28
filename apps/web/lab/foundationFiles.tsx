import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  EmptyState,
  FileFilter,
  type FileMatch,
  FileMatches,
  FilePath,
  FileResult,
  FormField,
  Input,
  ListRow,
  ReaderDialog,
  RecordButton,
  RecordGroup,
  SearchOverlay,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  browser: { display: "flex", height: "min(21rem, 80dvh)", minWidth: 0 },
  list: { minHeight: 0, overflowY: "auto" },
});

const paths = [
  "src/reader/index.ts",
  "tests/reader/index.ts",
  "src/theme/index.ts",
  "src/reader/selection.ts",
  "src/reader/annotations.ts",
  "tests/reader/annotations.ts",
  "src/theme/spacing.css",
  "notes/设计/排版规范.md",
  "docs/reader/shortcuts.md",
  "docs/reader/screenshots/annotated-page.png",
];
const longPath =
  "projects/library/packages/reader/src/features/annotations/selection/SelectionMenu.tsx";
const translatedPath = "工作区/図書館/دليل القراءة/阅读笔记.md";

function matching(query: string) {
  const words = query.toLowerCase().trim().split(/\s+/);
  return paths.filter((path) => words.every((word) => path.toLowerCase().includes(word)));
}

export function FilePathExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [path, setPath] = useState(variant === views.unicode.id ? translatedPath : longPath);
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <FormField label={copy.pathValue}>
        <Input
          dir="ltr"
          value={path}
          autoCapitalize="off"
          autoCorrect="off"
          spellCheck={false}
          onChange={(event) => {
            setPath(event.target.value);
            observe("pathChange", event.target.value.length);
          }}
        />
      </FormField>
      <FilePath
        path={path}
        variant={
          variant === views.wrapped.id ? "wrap" : variant === views.literal.id ? "code" : "inspect"
        }
      />
    </div>
  );
}

function FileRows({
  files,
  current,
  onSelect,
}: {
  files: readonly string[];
  current: string;
  onSelect(path: string): void;
}) {
  return (
    <RecordGroup variant="list">
      {files.map((path) => (
        <ListRow key={path}>
          <RecordButton aria-current={path === current || undefined} onClick={() => onSelect(path)}>
            <FileResult path={path} />
          </RecordButton>
        </ListRow>
      ))}
    </RecordGroup>
  );
}

export function FileResultExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [current, setCurrent] = useState(paths[0]!);
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      {variant === views.kinds.id ? (
        <>
          <FileResult path="src/reader" type="directory" />
          <FileResult path="docs/reader/shortcuts.md" />
          <FileResult path="src/reader/current" type="symlink" />
        </>
      ) : (
        <>
          <FileRows
            files={paths.slice(0, 3)}
            current={current}
            onSelect={(path) => {
              setCurrent(path);
              observe("select", path);
            }}
          />
          <output aria-label={copy.pathValue}>
            <FilePath path={current} variant="code" />
          </output>
        </>
      )}
    </div>
  );
}

const hits: FileMatch[] = [
  { path: paths[0]!, line: 9, text: 'export { Selection } from "./selection";' },
  { path: paths[1]!, line: 35, text: 'expect(current.selection.text).toBe("river");' },
  {
    path: paths[0]!,
    line: 139,
    text: "return document.getElementById(reader.activeSection)?.ownerDocument.getSelection();",
  },
  { path: longPath, line: 21, text: "const range = selection.getRangeAt(0);" },
];

export function FileMatchesExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [opened, setOpened] = useState<FileMatch>();
  const origin = useRef<HTMLButtonElement>(null);
  const scrolling = variant === views.scrolling.id;
  const results: FileMatch[] =
    variant === views.list.id
      ? paths.slice(0, 5).map((path) => ({ path }))
      : scrolling
        ? paths
            .filter((path) => path.endsWith(".ts"))
            .concat(longPath)
            .map((path, index) => ({
              path,
              line: index + 1,
              text: "const selection = reader.selection;",
            }))
        : hits;
  return (
    <>
      <FileMatches
        label={copy.fileResults}
        hits={results}
        highlight={{ words: ["selection"], ignoreCase: true }}
        more={scrolling ? copy.filesFirst.replace("{count}", String(results.length)) : undefined}
        onOpen={(path, line, button) => {
          origin.current = button;
          setOpened(results.find((hit) => hit.path === path && hit.line === line));
          observe("open", line === undefined ? path : `${path}:${line}`);
        }}
      />
      <ReaderDialog
        open={!!opened}
        title={opened?.path ?? copy.fileResults}
        source={opened?.line ? copy.lineNumber.replace("{first}", String(opened.line)) : undefined}
        finalFocus={origin}
        onClose={() => setOpened(undefined)}
        closeLabel={copy.close}
      >
        {opened?.text ?? opened?.path}
      </ReaderDialog>
    </>
  );
}

export function FileFilterExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [query, setQuery] = useState(
    variant === views.list.id ? "" : variant === views.noMatches.id ? ".pdf" : "reader ts",
  );
  const [current, setCurrent] = useState(paths[0]!);
  const [failed, setFailed] = useState(variant === views.retry.id);
  function select(path: string) {
    setCurrent(path);
    setQuery("");
    observe("open", path);
  }
  return (
    <div {...stylex.props(styles.browser)}>
      <FileFilter
        labels={{
          filter: copy.filterFiles,
          clear: copy.clear,
          results: copy.fileResults,
          none: copy.noMatchingFiles,
          loading: copy.loadingFiles,
        }}
        query={query}
        onQueryChange={(value) => {
          setFailed(false);
          setQuery(value);
          observe("query", value.length);
        }}
        paths={query.trim() ? matching(query) : undefined}
        currentPath={current}
        failure={
          failed
            ? {
                message: copy.searchFailed,
                retryLabel: copy.retryRead,
                onRetry: () => {
                  setFailed(false);
                  observe("retry");
                },
              }
            : undefined
        }
        onOpen={select}
      >
        <div {...stylex.props(styles.list)}>
          <FileRows files={paths} current={current} onSelect={select} />
        </div>
      </FileFilter>
    </div>
  );
}

export function SearchOverlayExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState(variant === views.noMatches.id ? ".pdf" : "");
  const [current, setCurrent] = useState<string>();
  const options = (files: string[]) =>
    files.map((path) => ({
      key: path,
      children: <FileResult path={path} />,
      onSelect() {
        setCurrent(path);
        observe("select", path);
      },
    }));
  return (
    <div {...stylex.props(foundationStyles.pair)}>
      <Button
        aria-haspopup="dialog"
        variant="outline"
        onClick={() => {
          setOpen(true);
          observe("open");
        }}
      >
        {copy.openSearch}
      </Button>
      {current && (
        <output>
          <FilePath path={current} variant="wrap" />
        </output>
      )}
      <SearchOverlay
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) setQuery("");
          observe("openChange", next);
        }}
        label={copy.openSearch}
        placeholder={copy.findFile}
        query={{ value: query, onChange: setQuery }}
        empty={<EmptyState size="compact" title={copy.noMatchingFiles} />}
        options={(value) => {
          const matches = matching(value);
          if (variant !== views.grouped.id) return options(matches);
          const recent = paths.slice(0, 2);
          return {
            groups: [
              {
                key: "recent",
                label: copy.recentFiles,
                items: options(matches.filter((path) => recent.includes(path))),
              },
              {
                key: "other",
                label: copy.otherFiles,
                items: options(matches.filter((path) => !recent.includes(path))),
              },
            ],
          };
        }}
      />
    </div>
  );
}
