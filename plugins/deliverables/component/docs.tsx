import { useMemo, useRef, useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  BlockEditor,
  bringFocus,
  Button,
  EditorSurface,
  PanelSection,
  type BlockSelection,
} from "@flame/ui";
import {
  documentLayoutSchema,
  type BlockView,
  type DocumentLayout,
} from "../contracts/layouts";
import { METHODS } from "../contracts/methods";
import type { DocumentRead } from "./types";
import type { Draft, DraftUpdate } from "./live-draft";
import {
  CopyLink,
  type ReferenceSource,
  useFocus,
  useHandoff,
  useLiveEditor,
  type LiveState,
} from "./live";
import type { Focus } from "./targets";
import {
  blockText,
  insert,
  mergeSuggestion,
  numberedParagraphs,
  preview,
  reconcile,
  styleOf,
  type DocOperation,
} from "./docs-draft";
import { documentBlock } from "./docs-blocks";
import { BlockChanges, RevisionChanges, blockTitle } from "./changes";
import { Comments } from "./comments";
import { DraftReview } from "./draft-review";
import { Suggestions } from "./suggestions";

function blockReference(block: BlockView, t: Translate): ReferenceSource {
  const runs = block.kind === "paragraph" ? block.runs : undefined;
  return {
    object: block.id,
    label: blockLabel(block, t),
    excerpt: runs
      ? runs.map((run) => JSON.stringify(run.text)).join("\n") ||
        t("docs.empty")
      : JSON.stringify(blockText(block)),
    details: [
      `Block ${block.id} (${block.kind}${block.kind === "paragraph" ? `, style ${JSON.stringify(styleOf(block.style))}` : ""}), expect ${block.expect}`,
      ...(runs?.length
        ? [`${t("docs.runIds")} ${JSON.stringify(runs.map((run) => run.id))}`]
        : []),
      "Read this exact revision with deliverables_read_blocks. Each run's text is its replaceText expect value.",
    ],
  };
}

// A block is named by its text, or by its kind when it has none.
function blockLabel(block: BlockView, t: Translate): string {
  const text = blockText(block);
  if (!text) return blockTitle(block, t);
  return text.length > 40 ? `“${text.slice(0, 40)}…”` : `“${text}”`;
}

function docSuggestion(
  operation: DocOperation,
  { blocks }: DocumentLayout,
  t: Translate,
) {
  if (operation.type === "insertParagraph") {
    const previous = blocks.find((block) => block.id === operation.after);
    const title = previous
      ? t("suggestions.insertAfter", { block: blockLabel(previous, t) })
      : t("docs.insertStart");
    const style = operation.style && t(`docs.style.${operation.style}`);
    return {
      title: style ? title + " · " + style : title,
      original: "",
      revised: [operation.text, operation.url].filter(Boolean).join("\n"),
    };
  }
  if (operation.type === "replaceText") {
    let title = t("docs.text");
    for (const [block, number] of numberedParagraphs(blocks)) {
      if (block.runs.some((run) => run.id === operation.id)) {
        title = t("docs.paragraph", { number });
        break;
      }
    }
    return { title, original: operation.expect, revised: operation.text };
  }
  const block = blocks.find((entry) => entry.id === operation.id);
  const text = block ? blockText(block) : "";
  if (operation.type === "deleteBlock") {
    return { title: t("docs.op.deleteBlock"), original: text, revised: "" };
  }
  return {
    title: text || t("docs.style"),
    original: block ? blockTitle(block, t) : "",
    revised: t(`docs.style.${operation.style}`),
  };
}

function blockComment(
  layout: DocumentLayout | undefined,
  id: string | undefined,
  t: Translate,
) {
  const block = layout?.blocks.find((entry) => entry.id === id);
  return (
    block && {
      object: block.id,
      quote: blockText(block),
      label: blockLabel(block, t),
    }
  );
}

function describeBlock(
  layout: DocumentLayout,
  object: string,
  t: Translate,
): string | undefined {
  const block = layout.blocks.find((entry) => entry.id === object);
  return block && blockLabel(block, t);
}

export function DocumentStudio({
  state,
  document,
  draft,
  onDraft,
  link,
  dateTime,
  t,
}: {
  state: LiveState;
  document: DocumentRead;
  draft: Draft<DocOperation> | undefined;
  onDraft(update: DraftUpdate<DocOperation>): void;
  link?: Focus;
  dateTime: Intl.DateTimeFormat;
  t: Translate;
}) {
  // Block identities are positions in one revision, so a selection ends when
  // the editor shows another revision.
  const [focus, setFocus] = useState<{
    revision: string;
    selection: BlockSelection;
  }>();
  const live = useLiveEditor(state, {
    document,
    draft,
    onDraft,
    method: METHODS.blocks,
    schema: documentLayoutSchema,
    holding: !!focus?.selection.editing,
  });
  const handoff = useHandoff(state, live.document, t);
  const body = useRef<HTMLDivElement>(null);
  const layout = live.read?.value;
  if (focus && focus.revision !== live.viewed) setFocus(undefined);
  const current = focus?.selection;
  const object = typeof current?.key === "string" ? current.key : undefined;
  const items = useMemo(
    () => (layout ? preview(layout, live.editedDraft?.operations ?? []) : []),
    [layout, live.editedDraft],
  );
  const select = (selection?: BlockSelection) => {
    setFocus(selection && { revision: live.viewed, selection });
    handoff.clear();
  };
  const insertAfter = (after?: BlockView) => {
    if (!live.editable) return;
    const index = live.editedDraft?.operations.length ?? 0;
    live.apply((draft) => insert(draft, after));
    select({ key: index, editing: true });
  };
  const locate = (id: string) => {
    bringFocus(body.current);
    select({ key: id });
  };
  useFocus(link, layout && live.viewed, locate);

  return (
    <>
      <PanelSection aria-label={t("docs.title")}>
        <DraftReview
          t={t}
          live={live}
          editor={body}
          reconcile={reconcile}
          describe={(operation, base) => {
            const change = docSuggestion(operation, base, t);
            if (operation.type === "replaceText") return change;
            const id =
              operation.type === "insertParagraph"
                ? operation.after
                : operation.id;
            const block = base.blocks.find((entry) => entry.id === id);
            if (!block) return change;
            const text = blockText(block);
            if (operation.type === "deleteBlock") {
              return {
                ...change,
                title: change.title + " · " + blockLabel(block, t),
                revised: t("docs.deleted"),
              };
            }
            return {
              ...change,
              original:
                operation.type === "insertParagraph"
                  ? text
                  : [change.original, text].join("\n"),
            };
          }}
        />
        <Suggestions
          state={state}
          live={live}
          merge={mergeSuggestion}
          describe={(operation, base) => docSuggestion(operation, base, t)}
          dateTime={dateTime}
          t={t}
        />
        {layout && (
          <EditorSurface label={t("docs.title")} onUndo={live.undo}>
            {!items.length && live.viewed === live.head && (
              <Button
                disabled={!live.editable}
                onClick={() => insertAfter()}
                variant="ghost"
              >
                {t("docs.insertStart")}
              </Button>
            )}
            <BlockEditor
              ref={body}
              label={t("docs.body")}
              description={t("docs.navigate")}
              emptyLabel={t("docs.empty")}
              editLabel={t("docs.text")}
              editDescription={t("docs.keyboard")}
              selection={current}
              onSelectionChange={select}
              readOnly={!live.editable && !current?.editing}
              blocks={items.map((item, index) =>
                documentBlock(item, {
                  isCurrent: live.viewed === live.head,
                  editable: live.editable,
                  isFirst: index === 0,
                  apply: live.apply,
                  onInsert: insertAfter,
                  clearSelection: () => select(),
                  reference: (block) => (
                    <>
                      {handoff.menu(() => blockReference(block, t), live.dirty)}
                      <CopyLink
                        state={state}
                        live={live}
                        object={block.id}
                        pinned
                        t={t}
                      />
                    </>
                  ),
                  t,
                }),
              )}
            />
            {handoff.status}
          </EditorSurface>
        )}
      </PanelSection>
      {layout && (
        <Comments
          state={state}
          editor={body}
          document={live.document}
          selection={blockComment(layout, object, t)}
          describe={(object) => describeBlock(layout, object, t)}
          dateTime={dateTime}
          t={t}
        />
      )}
      <RevisionChanges live={live} dateTime={dateTime} t={t}>
        {(before, after) => (
          <BlockChanges before={before} after={after} onOpen={locate} t={t} />
        )}
      </RevisionChanges>
    </>
  );
}
