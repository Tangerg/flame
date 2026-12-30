import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
} from "react";
import type { z } from "zod/v4";
import { ChevronDown, Link } from "@flame/icons/react";
import type { Translate } from "@flame/component-sdk";
import { withReferenceSource } from "@flame/component-sdk/view-reference";
import {
  bringFocus,
  CopyMenu,
  Button,
  Icon,
  Metadata,
  copyText,
  Dropdown,
  MenuActions,
  Tooltip,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import type { DocumentRead, Revision, RevisionSummary } from "./types";
import {
  DELIVERABLES_VIEW,
  encodeTarget,
  type Focus,
  type ViewTarget,
} from "./targets";
import type { DeliverablesState } from "./useDeliverables";
import {
  operationsJSON,
  undone,
  type Draft,
  type DraftUpdate,
} from "./live-draft";

// The part of the deliverables state a live editor reads.
export type LiveState = Pick<
  DeliverablesState,
  | "blocked"
  | "comments"
  | "context"
  | "history"
  | "open"
  | "operations"
  | "present"
  | "read"
  | "refresh"
  | "run"
  | "selection"
  | "selectRevision"
  | "signal"
  | "suggestions"
  | "choices"
  | "threads"
>;

export type ProjectionRead<T> = { value?: T; error?: unknown };

type ProjectionMethod = (typeof METHODS)["slides" | "sheets" | "blocks"];

// Revisions are read one at a time in the order wanted, so the shown revision
// comes before draft and comparison bases and the format queue stays short.
function useProjection<T>(
  state: LiveState,
  documentId: string,
  wanted: string[],
  method: ProjectionMethod,
  schema: z.ZodType<T>,
) {
  const [entries, setEntries] = useState<Record<string, ProjectionRead<T>>>({});
  const next = wanted.find((revision) => !entries[revision]);
  useEffect(() => {
    if (!next) return;
    const request = new AbortController();
    const lifetime = AbortSignal.any([state.signal, request.signal]);
    void state.operations
      .query(method, { id: documentId, revision: next }, lifetime)
      .then((result): ProjectionRead<T> => {
        if (result.revision !== next) {
          throw new Error("deliverables: projection differs from its revision");
        }
        return { value: schema.parse(JSON.parse(result.layoutJSON)) };
      })
      .catch((error: unknown): ProjectionRead<T> => ({ error }))
      .then((read) => {
        if (!lifetime.aborted) {
          setEntries((current) => ({ ...current, [next]: read }));
        }
      });
    return () => request.abort();
  }, [next, documentId, method, schema, state.operations, state.signal]);
  return {
    get: (revision: string) => entries[revision],
    retry: (revision: string) =>
      setEntries((current) => {
        const { [revision]: _retired, ...rest } = current;
        return rest;
      }),
  };
}

// Move the reader and its actions together once the next layout is ready.
function useRevisionLayouts<T>(
  state: LiveState,
  shown: DocumentRead,
  draft: { base: string; operations: unknown[] } | undefined,
  method: ProjectionMethod,
  schema: z.ZodType<T>,
  holding: boolean,
  comparedWith: (revision: Revision) => string | undefined,
) {
  const incoming = state.read?.value ?? shown;
  const viewed = shown.revision.id;
  const pending =
    draft && draft.base !== viewed && draft.operations.length
      ? draft.base
      : undefined;
  const compared = comparedWith(shown.revision);
  const projections = useProjection(
    state,
    shown.document.id,
    [
      incoming.revision.id,
      viewed,
      pending,
      compared,
      comparedWith(incoming.revision),
    ].filter((revision) => revision !== undefined),
    method,
    schema,
  );
  const next = projections.get(incoming.revision.id);
  useLayoutEffect(() => {
    if (incoming !== shown && !holding && next) state.present(incoming);
  }, [incoming, shown, holding, next, state.present]);
  const read = projections.get(viewed);
  const baseRead = pending ? projections.get(pending) : undefined;
  const comparedRead = compared ? projections.get(compared) : undefined;
  return {
    pending,
    read,
    baseRead,
    compared,
    comparedRead,
    retry: () => {
      for (const [revision, entry] of [
        [viewed, read],
        [pending, baseRead],
        [compared, comparedRead],
      ] as const) {
        if (revision && entry?.error) projections.retry(revision);
      }
    },
  };
}

function lineage(
  revision: Revision,
  known?: ReadonlyMap<string, RevisionSummary>,
) {
  const chain: RevisionSummary[] = [];
  let id = revision.parent;
  while (id) {
    const entry = known?.get(id);
    if (!entry) break;
    chain.push(entry);
    id = entry.parent;
  }
  return chain;
}

// Follow the head only while no field or draft needs the previous version.
// A historical version opened explicitly stays put.
function useFollowHead(
  state: LiveState,
  documentId: string,
  viewed: string,
  head: string,
  hold: boolean,
) {
  const tracking = useRef<{
    viewed: string;
    target?: string;
    following: boolean;
  }>({ viewed, following: viewed === head });
  useLayoutEffect(() => {
    const before = tracking.current;
    const following =
      viewed === before.viewed || viewed === before.target
        ? before.following
        : viewed === head;
    const target = following && !hold && head !== viewed ? head : undefined;
    tracking.current = { viewed, target, following };
    if (target) state.open({ id: documentId, revision: target });
  }, [viewed, head, hold]);
}

export function useLiveEditor<T, Operation>(
  state: LiveState,
  {
    document,
    draft,
    onDraft,
    method,
    schema,
    holding,
  }: {
    document: DocumentRead;
    draft: Draft<Operation> | undefined;
    onDraft(update: DraftUpdate<Operation>): void;
    method: ProjectionMethod;
    schema: z.ZodType<T>;
    holding: boolean;
  },
) {
  // A chosen comparison base holds while it is older than the shown revision,
  // so following the head keeps showing everything since that revision.
  const [comparing, setComparing] = useState<{ open: boolean; base?: string }>({
    open: false,
  });
  const selection = state.selection;
  const comparisonTrigger = useRef<HTMLButtonElement>(null);
  useLayoutEffect(() => {
    if (!selection?.changes || document.revision.id !== selection.revision) {
      return;
    }
    setComparing({ open: true });
    const trigger = comparisonTrigger.current;
    bringFocus(trigger);
    trigger?.scrollIntoView({ block: "start" });
  }, [selection, document.revision.id]);
  const history = state.history?.value?.known;
  const comparedWith = (revision: Revision) =>
    comparing.open
      ? (lineage(revision, history).find(({ id }) => id === comparing.base)
          ?.id ?? revision.parent)
      : undefined;
  const { pending, read, baseRead, compared, comparedRead, retry } =
    useRevisionLayouts(
      state,
      document,
      draft,
      method,
      schema,
      holding,
      comparedWith,
    );
  const documentId = document.document.id;
  const head = document.document.head;
  const viewed = document.revision.id;
  const switching = state.selection?.revision !== viewed;
  const setDraft = (
    next: Draft<Operation> | undefined | DraftUpdate<Operation>,
  ) =>
    onDraft(
      typeof next === "function"
        ? next
        : (current) => (current === draft ? next : current),
    );
  const [saving, setSaving] = useState(false);
  // A saved draft stays on screen until the editor shows the revision it
  // produced, so its edits do not vanish while that revision is read.
  const [settled, setSettled] = useState<Draft<Operation>>();
  if (settled && settled.base !== viewed) setSettled(undefined);
  const settling = settled?.base === viewed ? settled : undefined;
  const editedDraft = draft?.base === viewed ? draft : settling;
  const committing = saving || settling !== undefined;
  const locked = committing || switching || state.blocked;
  const editable = viewed === head && !locked && pending === undefined;
  const dirty = !!draft?.operations.length;
  useFollowHead(state, documentId, viewed, head, dirty || holding);

  const save = async () => {
    if (!draft || !dirty || !editable) return;
    const captured = draft;
    const adopted = captured.origins
      ?.filter((origin) => origin.step === captured.undo.length)
      .map(({ suggestion, choice, position }) => ({
        suggestion,
        choice,
        position,
      }));
    setSaving(true);
    try {
      const revision = await state.run(
        METHODS.edit,
        {
          id: documentId,
          expectedRevision: captured.base,
          ...(adopted?.length ? { adopted } : {}),
          operationsJSON: operationsJSON(captured.operations),
        },
        (value) => {
          setSettled(captured);
          setDraft((current) => (current === captured ? undefined : current));
          state.selectRevision(value, {
            id: documentId,
            revision: captured.base,
          });
        },
      );
      if (!revision) void state.refresh();
    } finally {
      setSaving(false);
    }
  };

  return {
    document,
    locked,
    documentId,
    head,
    viewed,
    draft,
    setDraft,
    saving: committing,
    pending,
    switching,
    editedDraft,
    editable,
    dirty,
    read,
    baseRead,
    comparison: {
      trigger: comparisonTrigger,
      open: comparing.open,
      setOpen: (open: boolean) =>
        setComparing((current) => ({ ...current, open })),
      base: compared,
      choices: lineage(document.revision, history),
      choose: (base: string) => setComparing({ open: true, base }),
      read: comparedRead,
    },
    open: (revision: string) => state.open({ id: documentId, revision }),
    retry,
    apply: (change: (draft: Draft<Operation>) => Draft<Operation>) => {
      if (!editable && !holding) return;
      setDraft((current) => {
        if (current?.base === viewed) return change(current);
        if (current?.operations.length) return current;
        return change({ base: viewed, operations: [], undo: [] });
      });
    },
    undo:
      !locked && editedDraft?.undo.length
        ? () =>
            setDraft((current) =>
              current?.base === viewed ? undone(current) : current,
            )
        : undefined,
    save,
    // Structural edits form their own revision, so they need an empty draft.
    restructure: (operations: unknown[]) => {
      if (!editable || dirty) return;
      const captured = { id: documentId, revision: viewed };
      return state.run(
        METHODS.edit,
        {
          id: documentId,
          expectedRevision: viewed,
          operationsJSON: JSON.stringify({ operations }),
        },
        (value) => state.selectRevision(value, captured),
      );
    },
  };
}

export type LiveEditor<T, Operation> = ReturnType<
  typeof useLiveEditor<T, Operation>
>;

/** A command on the saved version. It waits while the draft is not in it. */
export function SavedButton({
  isUnsaved,
  t,
  ...button
}: ComponentProps<typeof Button> & { isUnsaved: boolean; t: Translate }) {
  if (!isUnsaved || button.disabled) return <Button {...button} />;
  return (
    <Tooltip>
      <Button {...button} disabled focusableWhenDisabled />
      <Tooltip.Content>{t("draft.saveFirst")}</Tooltip.Content>
    </Tooltip>
  );
}

export type ReferenceSource = {
  label: string;
  excerpt: string;
  details: string[];
  object?: string;
  threadRevision?: string;
};

type Handoff = "handed" | "stale" | "copied" | "failed";

// Hosts without a Composer collaborator still let the user carry the
// reference by hand.
export function useHandoff(
  state: LiveState,
  document: DocumentRead,
  t: Translate,
) {
  const [handoff, setHandoff] = useState<Handoff>();
  const composer = state.context.composer;
  const attach = (
    { label, excerpt, details, object, threadRevision }: ReferenceSource,
    intent: "ask" | "suggest" | "change",
  ) => {
    const instructions = {
      ask: "Answer in chat only. Do not edit the document, add a suggestion or post a reply.",
      suggest:
        "Propose changes with deliverables_suggest for review. Do not edit the document directly.",
      change:
        "Edit only if the requested target still matches the captured revision and expected values." +
        (threadRevision
          ? " Reply to the thread naming the revision that addresses it."
          : ""),
    };
    const target = {
      document: document.document.id,
      revision: threadRevision ?? document.revision.id,
      object,
    };
    const href = state.context.views?.reference(
      DELIVERABLES_VIEW,
      encodeTarget(target),
    );
    const text = [
      ...excerpt.split(/\r\n?|\n/u).map((line) => "> " + line),
      "",
      instructions[intent],
      "Flame deliverable selection",
      `Document: ${JSON.stringify(document.document.title)} (${target.document})`,
      `Revision: ${target.revision}`,
      ...details,
    ].join("\n");
    const captured = {
      label: [t("comments." + intent), label, document.document.title]
        .join(" · ")
        .replace(/\s+/gu, " ")
        .trim(),
      text: href ? withReferenceSource(text, href) : text,
    };
    if (composer) {
      setHandoff(composer.addReference(captured) ? "handed" : "stale");
      return;
    }
    void copyText(captured.text).then((done) =>
      setHandoff(done ? "copied" : "failed"),
    );
  };
  const trigger = (
    <>
      {t(composer ? "handoff.add" : "handoff.copy")}
      <Icon glyph={ChevronDown} size="xs" />
    </>
  );
  return {
    clear: () => setHandoff(undefined),
    menu: (source: () => ReferenceSource, isUnsaved = false) =>
      isUnsaved ? (
        <SavedButton variant="ghost" isUnsaved t={t}>
          {trigger}
        </SavedButton>
      ) : (
        <Dropdown>
          <Button variant="ghost">{trigger}</Button>
          <Dropdown.Popover placement="bottom start">
            <Dropdown.Menu>
              <MenuActions
                items={(["ask", "suggest", "change"] as const).map(
                  (intent) => ({
                    id: intent,
                    label: t("comments." + intent),
                    onClick: () => attach(source(), intent),
                  }),
                )}
              />
            </Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown>
      ),
    status: handoff && (
      <Metadata role="status">{t(`handoff.${handoff}`)}</Metadata>
    ),
  };
}

// A link addresses the shown object. It pins the revision when the editor
// shows an earlier one or the object's identity is a position, so a link to
// the head otherwise keeps following it.
interface LinkedView {
  live: { documentId: string; viewed: string; head: string };
  object?: string;
  pinned?: boolean;
}

/** The links to a view of a document, each under the name of its copy action. */
export function linksTo(
  { context, selection }: Pick<LiveState, "context" | "selection">,
  { live, object, pinned = false }: LinkedView,
  t: Translate,
) {
  const { views } = context;
  const target: ViewTarget = {
    document: live.documentId,
    ...(live.viewed === live.head && !pinned ? {} : { revision: live.viewed }),
    ...(object ? { object } : {}),
  };
  const resource = views?.reference(DELIVERABLES_VIEW, encodeTarget(target));
  if (!views || !resource) return [];
  const task =
    selection?.id === live.documentId && selection.revision === live.viewed
      ? views.taskReference?.(
          DELIVERABLES_VIEW,
          encodeTarget({ ...target, revision: live.viewed }),
          encodeTarget({
            document: selection.id,
            revision: selection.revision,
            object: selection.object,
          }),
        )
      : undefined;
  const links = [{ label: t("link.copy"), material: resource }];
  if (task) links.push({ label: t("link.copyTask"), material: task });
  return links;
}

export function CopyLink({
  state,
  t,
  ...view
}: LinkedView & { state: LiveState; t: Translate }) {
  return (
    <CopyMenu
      icon={Link}
      label={t("link.copy")}
      copiedLabel={t("link.copied")}
      items={linksTo(state, view, t)}
    />
  );
}

// A link's object is located once the editor shows the revision it opened.
export function useFocus(
  focus: Focus | undefined,
  shown: string | undefined,
  locate: (object: string) => void,
) {
  const located = useRef<Focus>(undefined);
  useEffect(() => {
    if (!focus?.object || shown !== focus.revision) return;
    if (located.current === focus) return;
    located.current = focus;
    locate(focus.object);
  }, [focus, shown]);
}
