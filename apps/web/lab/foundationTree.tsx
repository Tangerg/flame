import { SquareArrowRight, SquarePlus } from "@flame/icons/react";
import { Button, FilePath, vocab } from "@flame/ui";
import { FileTree, type FileTreeEntry, type FileTreeMark } from "@flame/ui/virtual-tree";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  tree: { height: "min(21rem, 74dvh)", minWidth: 0 },
});

const entry = (path: string, kind: FileTreeEntry["kind"] = "file"): FileTreeEntry => ({
  path,
  kind,
  name: path.slice(path.lastIndexOf("/") + 1),
});
const root = [
  entry("notes", "directory"),
  entry("photos", "directory"),
  entry("current", "symlink"),
  entry("README.md"),
];
const notes = [
  entry("notes/archive", "directory"),
  entry("notes/pier.md"),
  entry("notes/ferry-timetable-and-riverbank-survey-observations.md"),
  entry("notes/route.csv"),
];
const index = "notes/archive/index.md";
const pages = Array.from({ length: 60 }, (_, i) =>
  entry("notes/entry-" + String(i + 1).padStart(2, "0") + ".md"),
);

export function FileTreeExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const scrolling = variant === views.scrolling.id;
  const retry = variant === views.retry.id;
  const partial = variant === views.loadMoreFiles.id;
  const [expanded, setExpanded] = useState<string[]>(["notes"]);
  const [selection, setSelection] = useState<{ path: string; restore?: () => boolean }>();
  const current = selection?.path ?? null;
  const jump = current === index ? "README.md" : index;
  const [ready, setReady] = useState(false);
  const returnButton = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (selection?.restore) returnButton.current?.focus();
  }, [selection]);
  const marks = new Map<string, FileTreeMark>([
    ["notes", { label: copy.treeBelow }],
    [
      "notes/pier.md",
      {
        label: copy.renamedFile,
        icon: SquareArrowRight,
        previous: { path: "drafts/landing.md", label: copy.renamedFrom },
      },
    ],
    ["notes/route.csv", { label: copy.fileCreated, icon: SquarePlus, tone: "success" }],
  ]);
  return (
    <>
      <div {...stylex.props(styles.tree, vocab.column)}>
        <FileTree
          locale={locale}
          labels={{
            title: copy.treeTitle,
            loading: copy.loadingFiles,
            empty: copy.noFiles,
            more: copy.treeMore,
            retry: copy.retryRead,
            copy: copy.treeCopy,
            close: copy.close,
          }}
          expanded={expanded}
          onExpandedChange={(paths) => {
            setExpanded(paths);
            observe("folders", paths.join(", "));
          }}
          currentPath={current}
          marks={scrolling ? undefined : marks}
          useDirectory={(path, enabled) => {
            if (!enabled) return {};
            if (path === "") return { entries: variant === views.empty.id ? [] : root };
            if (path === "notes/archive") return { entries: [entry(index)] };
            if (path !== "notes") return { entries: [] };
            if (variant === views.loading.id) return { busy: true };
            if (retry && !ready) {
              return {
                entries: notes.slice(0, 2),
                failure: {
                  message: copy.filesUnavailable,
                  onRetry: () => {
                    setReady(true);
                    observe("retry", path);
                  },
                },
              };
            }
            if (partial && !ready) {
              return {
                entries: notes.slice(0, 2),
                more: {
                  manual: true,
                  onLoad: () => {
                    setReady(true);
                    observe("more", path);
                  },
                },
              };
            }
            return { entries: scrolling ? [...pages, ...notes] : notes };
          }}
          onOpen={(path, _origin, restore) => {
            setSelection({ path, restore });
            observe("open", path);
          }}
          reveal={
            retry
              ? {
                  label: copy.treeReveal,
                  onReveal: async () => {
                    throw new Error(copy.folderMissing);
                  },
                  failureText: () => copy.folderMissing,
                }
              : undefined
          }
        />
      </div>
      {current && <FilePath path={current} variant="inspect" />}
      {(selection?.restore || scrolling) && (
        <div {...stylex.props(vocab.line)}>
          {scrolling && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                setSelection({ path: jump });
                observe("locate", jump);
              }}
            >
              {copy.treeJump.replace("{file}", jump.slice(jump.lastIndexOf("/") + 1))}
            </Button>
          )}
          {selection?.restore && (
            <Button
              ref={returnButton}
              size="sm"
              variant="tertiary"
              onClick={() => {
                observe("return", selection?.restore?.() ?? false);
              }}
            >
              {copy.treeReturn}
            </Button>
          )}
        </div>
      )}
    </>
  );
}
