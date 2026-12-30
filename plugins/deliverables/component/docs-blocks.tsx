import type { ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Metadata,
  Select,
  Toolbar,
  type EditorBlock,
  type EditorParagraph,
} from "@flame/ui";
import {
  DEFAULT_PARAGRAPH_STYLE,
  PARAGRAPH_STYLES,
} from "../contracts/content";
import type { BlockView, ParagraphView } from "../contracts/layouts";
import type { Draft } from "./live-draft";
import {
  changeInserted,
  editText,
  remove,
  restore,
  setStyle,
  styleOf,
  textOf,
  type DocItem,
  type DocOperation,
  type ParagraphStyle,
} from "./docs-draft";

const headings: Record<string, EditorParagraph["heading"]> = {
  Title: "title",
  Heading1: 1,
  Heading2: 2,
  Heading3: 3,
};

const alignments: Record<string, EditorParagraph["align"]> = {
  center: "center",
  right: "end",
  end: "end",
  both: "justify",
};

function ParagraphText({ paragraph }: { paragraph: ParagraphView }) {
  if (!paragraph.runs.some((run) => run.text)) return null;
  return (
    <>
      {paragraph.runs.map((run) => (
        <span
          key={run.id}
          style={{
            fontWeight: run.bold ? 700 : undefined,
            fontStyle: run.italic ? "italic" : undefined,
            textDecoration: run.underline ? "underline" : undefined,
          }}
        >
          {run.text}
        </span>
      ))}
    </>
  );
}

function blockContent(block: Exclude<BlockView, ParagraphView>, t: Translate) {
  if (block.kind === "other") {
    return (
      <Metadata>
        {t("docs.other", { element: block.element })}
        {block.text ? " · " + block.text : ""}
      </Metadata>
    );
  }
  return (
    <table
      data-slot="prose-table"
      aria-label={t("docs.table")}
      style={{ width: "100%" }}
    >
      <tbody>
        {block.rows.map((row, index) => (
          <tr key={index}>
            {row.map((cell, column) => (
              <td
                key={column}
                style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere" }}
              >
                {cell}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function StyleChoice({
  value,
  disabled,
  onChange,
  t,
}: {
  value: string;
  disabled: boolean;
  onChange(style: ParagraphStyle): void;
  t: Translate;
}) {
  const current = styleOf(value);
  return (
    <Select
      disabled={disabled}
      aria-label={t("docs.style")}
      value={PARAGRAPH_STYLES.find((style) => style === current) ?? null}
      placeholder={current}
      onValueChange={onChange}
      options={PARAGRAPH_STYLES.map((style) => ({
        value: style,
        label: t(`docs.style.${style}`),
      }))}
    />
  );
}

export function documentBlock(
  item: DocItem,
  {
    isCurrent,
    editable,
    isFirst,
    apply,
    onInsert,
    clearSelection,
    reference,
    t,
  }: {
    isCurrent: boolean;
    editable: boolean;
    isFirst: boolean;
    apply(change: (draft: Draft<DocOperation>) => Draft<DocOperation>): void;
    onInsert(after?: BlockView): void;
    clearSelection(): void;
    reference(block: BlockView): ReactNode;
    t: Translate;
  },
): EditorBlock {
  if (item.source === "inserted") {
    const { index, paragraph } = item;
    const style = paragraph.style ?? DEFAULT_PARAGRAPH_STYLE;
    return {
      key: index,
      change: { kind: "new", label: t("docs.new") },
      paragraph: {
        text: paragraph.text,
        heading: headings[style],
        onCommit: (text) =>
          apply((draft) => changeInserted(draft, index, { text })),
      },
      actions: (
        <Toolbar label={t("docs.actions")}>
          <StyleChoice
            value={style}
            disabled={!editable}
            onChange={(next) =>
              apply((draft) => changeInserted(draft, index, { style: next }))
            }
            t={t}
          />
          <Button
            disabled={!editable}
            onClick={() => {
              apply((draft) => changeInserted(draft, index, undefined));
              clearSelection();
            }}
            variant="ghost"
          >
            {t("docs.delete")}
          </Button>
        </Toolbar>
      ),
    };
  }
  const { block, saved, deleted } = item;
  const change = deleted ? "deleted" : item.changed ? "changed" : undefined;
  const base = {
    key: block.id,
    change: change ? { kind: change, label: t(`docs.${change}`) } : undefined,
    actions: (
      <SavedActions
        block={saved}
        style={block.kind === "paragraph" ? block.style : ""}
        deleted={deleted}
        isCurrent={isCurrent}
        editable={editable}
        isFirst={isFirst}
        apply={apply}
        onInsert={onInsert}
        reference={reference(saved)}
        t={t}
      />
    ),
  } satisfies Pick<EditorBlock, "key" | "change" | "actions">;
  if (block.kind !== "paragraph") {
    return { ...base, content: blockContent(block, t) };
  }
  return {
    ...base,
    paragraph: {
      text: textOf(block.runs),
      heading: headings[block.style],
      align: block.alignment ? alignments[block.alignment] : undefined,
      formatted: (
        <>
          {block.list && "• "}
          <ParagraphText paragraph={block} />
        </>
      ),
      onCommit:
        block.runs.length && saved.kind === "paragraph"
          ? (text) => apply((draft) => editText(draft, saved, text))
          : undefined,
    },
  };
}

function SavedActions({
  block,
  style,
  deleted,
  isCurrent,
  editable,
  isFirst,
  apply,
  onInsert,
  reference,
  t,
}: {
  block: BlockView;
  // The paragraph style the draft shows.
  style: string;
  deleted: boolean;
  isCurrent: boolean;
  editable: boolean;
  isFirst: boolean;
  apply(change: (draft: Draft<DocOperation>) => Draft<DocOperation>): void;
  onInsert(after?: BlockView): void;
  reference: ReactNode;
  t: Translate;
}) {
  return (
    <>
      <Toolbar label={t("docs.actions")}>
        {isCurrent && (
          <>
            {block.kind === "paragraph" && !deleted && (
              <StyleChoice
                value={style}
                disabled={!editable}
                onChange={(style) =>
                  apply((draft) => setStyle(draft, block, style))
                }
                t={t}
              />
            )}
            {isFirst && (
              <Button
                disabled={!editable}
                onClick={() => onInsert()}
                variant="ghost"
              >
                {t("docs.insertAbove")}
              </Button>
            )}
            <Button
              disabled={!editable || deleted}
              onClick={() => onInsert(block)}
              variant="ghost"
            >
              {t("docs.insertBelow")}
            </Button>
            <Button
              disabled={!editable}
              onClick={() =>
                apply((draft) =>
                  deleted ? restore(draft, block) : remove(draft, block),
                )
              }
              variant="ghost"
            >
              {t(deleted ? "docs.restore" : "docs.delete")}
            </Button>
          </>
        )}
        {reference}
      </Toolbar>
      {isCurrent && block.kind === "paragraph" && !block.runs.length && (
        <Metadata>{t("docs.emptyHelp")}</Metadata>
      )}
    </>
  );
}
