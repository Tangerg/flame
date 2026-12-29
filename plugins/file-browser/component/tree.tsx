import {
  failureText,
  type CapturedWorkspaceFiles,
  type Translate,
} from "@flame/component-sdk";
import type { ChangeKind, FileChange } from "@flame/runtime-client/wire";
import {
  SquareAlert,
  SquareArrowRight,
  SquareDot,
  SquareMinus,
  SquarePlus,
} from "@flame/icons/react";
import { FileFilter } from "@flame/ui";
import {
  FileTree,
  type FileTreeDirectory,
  type FileTreeMark,
} from "@flame/ui/virtual-tree";
import { useMemo, useState } from "react";

const MARKS: Record<ChangeKind, Pick<FileTreeMark, "icon" | "tone">> = {
  added: { icon: SquarePlus, tone: "success" },
  untracked: { icon: SquarePlus, tone: "success" },
  modified: { icon: SquareDot },
  renamed: { icon: SquareArrowRight },
  deleted: { icon: SquareMinus, tone: "danger" },
  conflict: { icon: SquareAlert, tone: "danger" },
};

function workingTree(
  data: readonly Readonly<FileChange>[] | undefined,
  t: Translate,
) {
  const marks = new Map<string, FileTreeMark>();
  const folder = { label: t("below") };
  for (const change of data ?? []) {
    marks.set(change.path, {
      ...MARKS[change.kind],
      label: t(change.kind),
      previous: change.oldPath
        ? { path: change.oldPath, label: t("previousPath") }
        : undefined,
    });
    for (const path of [change.path, change.oldPath]) {
      if (!path) continue;
      let slash = path.lastIndexOf("/");
      while (slash > 0) {
        const parent = path.slice(0, slash);
        if (!marks.has(parent)) marks.set(parent, folder);
        slash = path.lastIndexOf("/", slash - 1);
      }
    }
  }
  return marks;
}

export function WorkspaceTree({
  files,
  locale,
  t,
}: {
  files: CapturedWorkspaceFiles;
  locale: string;
  t: Translate;
}) {
  const [query, setQuery] = useState("");
  const { paths, isPending, error, refetch } = files.useSearch(query);
  const { lastFilePath, expandedDirs } = files.useNavigation();
  const data = files.useChanges();
  const marks = useMemo(() => workingTree(data, t), [data, t]);
  return (
    <FileFilter
      labels={{
        filter: t("filter"),
        clear: t("common.clearSearch"),
        results: t("results"),
        none: t("noMatch"),
        loading: t("common.loading"),
      }}
      query={query}
      onQueryChange={setQuery}
      paths={paths}
      currentPath={lastFilePath}
      pending={isPending}
      failure={
        error
          ? {
              message: failureText(error, t, t("searchFailed")),
              retryLabel: t("common.retry"),
              onRetry: () => void refetch(),
            }
          : undefined
      }
      onOpen={(path, field) => files.open(path, field)}
    >
      <FileTree
        locale={locale}
        labels={{
          title: t("title"),
          loading: t("common.loading"),
          empty: t("empty"),
          more: t("more"),
          copy: t("copy"),
          close: t("common.close"),
          retry: t("common.retry"),
        }}
        expanded={expandedDirs}
        onExpandedChange={files.setExpandedDirs}
        currentPath={lastFilePath}
        onOpen={files.open}
        marks={marks}
        reveal={
          files.reveal && {
            label: t("reveal"),
            onReveal: files.reveal,
            failureText: (error) => failureText(error, t, t("revealFailed")),
          }
        }
        useDirectory={function useDirectory(path, enabled): FileTreeDirectory {
          const directory = files.useDirectory(path, enabled);
          const {
            pages,
            isFetching,
            hasNextPage,
            isError,
            isFetchNextPageError,
            fetchNextPage,
            refetch,
          } = directory;
          const entries = useMemo(
            () => pages?.flatMap((page) => page.items),
            [pages],
          );
          const last = pages?.at(-1);
          return {
            entries,
            busy: isFetching,
            more: hasNextPage
              ? {
                  manual: last?.budgetExhausted,
                  onLoad: () => void fetchNextPage(),
                }
              : undefined,
            failure: isError
              ? {
                  message: failureText(
                    directory.error,
                    t,
                    t(last ? "refreshFailed" : "readFailed"),
                  ),
                  onRetry: () =>
                    void (isFetchNextPageError ? fetchNextPage() : refetch()),
                }
              : undefined,
          };
        }}
      />
    </FileFilter>
  );
}
