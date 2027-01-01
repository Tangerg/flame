import {
  useCallback,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react";
import {
  CursorPager,
  useContextState,
  contributionTopic,
  observeRuntimeSnapshot,
  snapshotWithdrawn,
  type WorkbenchContext,
} from "@flame/component-sdk";
import type { PageDirection } from "@flame/ui";
import { distinctIdPrefixes } from "@flame/ui/workspace-labels";
import { METHODS } from "../contracts/methods";
import { LIMITS } from "../contracts/limits";
import type {
  Asset,
  CommandMethod,
  CommandSubject,
  DocumentRead,
  Notice,
  Revision,
  RevisionSummary,
} from "./types";
import { bindDeliverableOperations } from "./operations";
import { readCatalog } from "./capabilities";
import { useProjections } from "./useProjections";
import {
  COMMAND_EFFECTS,
  useDeliverableCommands,
} from "./useDeliverableCommands";
import { preparedFile, useAssetSave } from "./useAssetSave";
import {
  useCommentDrafts,
  useReviewDrafts,
  useSuggestionChoices,
} from "./annotationDrafts";
import {
  DocumentNavigation,
  showsArchive,
  type Selection,
} from "./documentNavigation";

interface RevisionPage {
  entries: RevisionSummary[];
  known: ReadonlyMap<string, RevisionSummary>;
  next?: string;
}

// What was read for another document is not shown with this one.
function readFor<Read extends { input: { id: string } }>(
  id: string | undefined,
  read: Read | undefined,
) {
  return read?.input.id === id ? read : undefined;
}

function distinguishVersions(known: Map<string, RevisionSummary>) {
  const groups = Map.groupBy(known.values(), ({ createdAt, operation }) => {
    const second = new Date(createdAt).setMilliseconds(0);
    return operation + " " + (Number.isFinite(second) ? second : createdAt);
  });
  for (const group of groups.values()) {
    if (group.length < 2) continue;
    const codes = distinctIdPrefixes(group.map(({ id }) => id));
    for (const entry of group) {
      const code = codes.get(entry.id)!;
      if (entry.code !== code) known.set(entry.id, { ...entry, code });
    }
  }
}

function commandNotice(
  method: CommandMethod,
  result: unknown,
  document?: DocumentRead,
): Notice | undefined {
  const notice = COMMAND_EFFECTS[method].notice;
  if (!notice) return undefined;
  if (notice === "asset") {
    return { kind: "asset", ...preparedFile(result as Asset, document) };
  }
  if (notice === "revision") {
    const revision = result as Revision;
    return {
      kind: "command",
      message: `result.${revision.operation}`,
      revision,
    };
  }
  return { kind: "command", message: notice };
}

// A file that is ready stays on offer; what was said of another version goes.
function noticeFor(revision: string | undefined, notice: Notice | undefined) {
  switch (notice?.kind) {
    case "error":
    case "save":
      return undefined;
    case "command":
      return notice.revision?.id === revision ? notice : undefined;
    default:
      return notice;
  }
}

export function useDeliverables(context: WorkbenchContext, locale: string) {
  const operations = useMemo(
    () => bindDeliverableOperations(context),
    [context],
  );
  // Inside a Project the archive lists and records only that Project's documents.
  const project = context.project?.id;
  const scoped = useMemo(() => (project ? { project } : {}), [project]);
  const [owner] = useState(() => new AbortController());
  const signal = useMemo(
    () => AbortSignal.any([context.signal, owner.signal]),
    [context.signal, owner],
  );
  const { values, query, abort, withdraw } = useProjections(
    context,
    operations,
    signal,
  );
  const support = values[METHODS.catalog];
  const { catalog, error: catalogError } = readCatalog(support?.value);
  const archivePager = useMemo(
    () =>
      new CursorPager(signal, (before, readSignal) =>
        operations.query(
          METHODS.list,
          { limit: LIMITS.pageSize, ...scoped, ...(before ? { before } : {}) },
          readSignal,
        ),
      ),
    [signal, operations, scoped],
  );
  const list = useSyncExternalStore(
    archivePager.subscribe,
    archivePager.snapshot,
  );
  const [notice, setNotice] = useContextState<Notice>(context);
  const navigation = useMemo(
    () =>
      new DocumentNavigation(
        signal,
        async (id, signal) => {
          const history = await operations.query(
            METHODS.history,
            { id, limit: 1 },
            signal,
          );
          const head = history.entries[0];
          if (!head) throw new Error("This deliverable has no revisions.");
          return head.id;
        },
        (previous, next) => {
          setNotice((current) => noticeFor(next?.revision, current));
          abort(METHODS.read);
          if (previous?.id === next?.id) return;
          abort(METHODS.threads);
          abort(METHODS.suggestions);
        },
        context.views?.replaceTarget,
      ),
    [signal, operations, abort, context.views, setNotice],
  );
  const view = useSyncExternalStore(navigation.subscribe, navigation.snapshot);
  const { selection, link } = view;
  const archiveOpen = showsArchive(view);
  const selectedDocument = selection?.id;
  const selectedRevision = selection?.revision;
  const requested = readFor(selectedDocument, values[METHODS.read]);
  const read =
    requested?.input.revision === selectedRevision ? requested : undefined;
  const [previous, present] = useState<DocumentRead>();
  const shown =
    previous &&
    previous.document.id === selectedDocument &&
    previous.revision.format !== "pdf" &&
    previous.revision.id !== read?.value?.revision.id &&
    read?.error === undefined
      ? previous
      : read?.value;
  if (previous !== shown) present(shown);
  const historyPager = useMemo(() => {
    const pager: CursorPager<RevisionPage> = new CursorPager<RevisionPage>(
      signal,
      selectedDocument
        ? async (before, readSignal) => {
            const page = await operations.query(
              METHODS.history,
              {
                id: selectedDocument,
                limit: LIMITS.pageSize,
                ...(before ? { before } : {}),
              },
              readSignal,
            );
            const known = new Map(pager.snapshot()?.value?.known);
            for (const { id, parent, createdAt, operation } of page.entries) {
              known.set(id, { id, parent, createdAt, operation });
            }
            distinguishVersions(known);
            return {
              entries: page.entries.map(({ id }) => known.get(id)!),
              known,
              next: page.next,
            };
          }
        : undefined,
    );
    return pager;
  }, [signal, operations, selectedDocument]);
  const history = useSyncExternalStore(
    historyPager.subscribe,
    historyPager.snapshot,
  );
  const tell = useCallback(
    (value: Notice) => {
      if (!signal.aborted) setNotice(value);
    },
    [setNotice, signal],
  );
  const fail = useCallback(
    (error: unknown, method?: CommandMethod, subject?: CommandSubject) =>
      tell({ kind: "error", error, method, subject }),
    [tell],
  );

  useEffect(() => () => owner.abort(), [owner]);
  useLayoutEffect(
    () =>
      context.views?.subscribeTarget(
        (value) => void navigation.openLink(value),
      ),
    [context.views, navigation],
  );
  const selectRevision = (
    revision: Revision,
    captured: Selection | undefined,
  ) => {
    navigation.replace(captured, {
      id: revision.documentId,
      revision: revision.id,
    });
  };

  // Navigation changes which projections are visible. Manual and Runtime
  // refreshes invalidate those same reads without capturing an older selection.
  const [invalidation, setInvalidation] = useState<{ source: AbortSignal }>();
  const refresh = useCallback(() => {
    if (!signal.aborted) setInvalidation({ source: signal });
  }, [signal]);
  const observationFailed = useEffectEvent((error: unknown) => {
    if (snapshotWithdrawn(error)) {
      setInvalidation(undefined);
      withdraw();
      present(undefined);
      archivePager.withdraw(error);
      historyPager.withdraw(error);
    }
    fail(error);
  });
  useEffect(
    () =>
      observeRuntimeSnapshot(
        context,
        { topics: [contributionTopic(context)] },
        refresh,
        observationFailed,
      ),
    [context, refresh],
  );
  const current = invalidation?.source === signal ? invalidation : undefined;
  useEffect(() => {
    if (current) void query(METHODS.catalog, {});
  }, [current, query]);
  // Kept current behind an opened document, so that going back does not move it.
  const listed = archiveOpen || list?.value !== undefined;
  useEffect(() => {
    // A target delivered during layout may replace the initial archive render.
    const wanted =
      showsArchive(navigation.snapshot()) ||
      archivePager.snapshot()?.value !== undefined;
    if (!current || !listed || !wanted) return;
    void archivePager.refresh();
    return archivePager.stop;
  }, [current, listed, archivePager, navigation]);
  useEffect(() => {
    if (!current || !archiveOpen || !showsArchive(navigation.snapshot())) {
      return;
    }
    void query(METHODS.uploads, {});
    return () => abort(METHODS.uploads);
  }, [current, abort, archiveOpen, navigation, query]);
  useEffect(() => {
    if (current && selection) {
      const { id, revision } = selection;
      void query(METHODS.read, { id, revision });
    }
  }, [current, query, selection?.id, selection?.revision]);
  useEffect(() => {
    if (!current || !selectedDocument) return;
    void historyPager.refresh();
    void query(METHODS.threads, {
      id: selectedDocument,
      limit: LIMITS.pageSize,
    });
    void query(METHODS.suggestions, {
      id: selectedDocument,
      limit: LIMITS.pageSize,
    });
    return historyPager.stop;
  }, [current, query, selectedDocument, historyPager]);

  const comments = useCommentDrafts(context);
  const choices = useSuggestionChoices(context);
  const confirmComment = comments.confirm;
  const reviews = useReviewDrafts(context);
  const confirmReview = reviews.confirm;
  const settle = (
    method: CommandMethod,
    id: string,
    result: unknown,
    followUp?: () => void,
  ) => {
    if (method === METHODS.comment || method === METHODS.reply) {
      confirmComment(id);
    }
    if (method === METHODS.review) confirmReview(id);
    const announced = commandNotice(method, result, shown);
    if (announced) {
      tell(announced);
    } else {
      setNotice((previous) =>
        previous?.kind === "error" && previous.method === method
          ? undefined
          : previous,
      );
    }
    if (followUp) {
      try {
        followUp();
      } catch (error) {
        fail(error);
      }
    }
    const { reload } = COMMAND_EFFECTS[method];
    if (reload === "uploads") {
      void query(METHODS.uploads, {});
    } else if (reload === "views") {
      refresh();
    }
  };
  const journal = useDeliverableCommands({
    operations,
    signal,
    scoped,
    findDocument: (id) => {
      const document = values[METHODS.read]?.value?.document;
      return document?.id === id
        ? document
        : list?.value?.entries.find((entry) => entry.id === id);
    },
    settle,
    canceled: (method) => tell({ kind: "canceled", method }),
    fail,
  });
  const assets = useAssetSave(context, operations, signal, tell);

  return {
    comments,
    choices,
    reviews,
    context,
    signal,
    operations,
    selection,
    archiveOpen,
    link,
    open: navigation.open,
    showArchive: navigation.showArchive,
    selectRevision,
    refresh,
    page: (kind: "list" | "history", direction: PageDirection) =>
      (kind === "list" ? archivePager : historyPager).move(direction),
    locale,
    catalog,
    catalogError: support?.error ?? catalogError,
    list,
    uploads: values[METHODS.uploads],
    read,
    shown,
    present,
    history,
    threads: readFor(selectedDocument, values[METHODS.threads]),
    suggestions: readFor(selectedDocument, values[METHODS.suggestions]),
    listPrevious: Boolean(list?.cursors.length),
    historyPrevious: Boolean(history?.cursors.length),
    ...journal,
    notice,
    dismissError: () =>
      setNotice((previous) =>
        previous === notice && previous?.kind === "error"
          ? undefined
          : previous,
      ),
    refreshUploads: () => query(METHODS.uploads, {}),
    ...assets,
    clearSelection: navigation.clear,
  };
}

export type DeliverablesState = ReturnType<typeof useDeliverables>;
