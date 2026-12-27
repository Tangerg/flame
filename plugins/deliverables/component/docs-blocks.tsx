import { useRef, useState, type CSSProperties, type ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import { Minus, Pencil, Plus } from "@flame/icons/react";
import {
  Button,
  ButtonPrimitive,
  TextArea,
  isImeKey,
  Metadata,
  Toolbar,
  Icon,
  Select,
  caretToEnd,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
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
  type InsertedParagraph,
  type ParagraphStyle,
} from "./docs-draft";

export type Selection =
  { source: "saved"; id: string } | { source: "inserted"; index: number };

const HEADING_SIZES: Record<string, string> = {
  Title: "1.75em",
  Heading1: "1.5em",
  Heading2: "1.25em",
  Heading3: "1.1em",
};

function paragraphStyle(style: string, alignment?: string): CSSProperties {
  const size = HEADING_SIZES[style];
  return {
    margin: 0,
    fontSize: size ?? "inherit",
    fontWeight: size ? 600 : undefined,
    lineHeight: 1.5,
    textAlign:
      alignment === "center"
        ? "center"
        : alignment === "right" || alignment === "end"
          ? "end"
          : alignment === "both"
            ? "justify"
            : undefined,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  };
}

interface ParagraphEdit {
  text: string;
  style: string;
  alignment?: string;
  label: string;
  onClose(change?: string): void;
}

function ParagraphEditor({
  text,
  style,
  alignment,
  label,
  onClose,
  onReturn,
}: ParagraphEdit & { onReturn(): void }) {
  const [value, setValue] = useState(text);
  const settled = useRef(false);
  const close = (save: boolean) => {
    if (settled.current) return;
    settled.current = true;
    onClose(save && value !== text ? value : undefined);
  };
  return (
    <TextArea
      ref={caretToEnd}
      aria-label={label}
      autoFocus
      fullWidth
      rows={1}
      value={value}
      onChange={(event) => setValue(event.target.value.replace(/\n/gu, ""))}
      onBlur={() => close(true)}
      onKeyDown={(event) => {
        if (isImeKey(event.nativeEvent) || event.defaultPrevented) return;
        if (event.key !== "Enter" && event.key !== "Escape") return;
        event.preventDefault();
        onReturn();
        close(event.key === "Enter");
      }}
      style={{
        ...paragraphStyle(style, alignment),
        display: "block",
        minHeight: "1lh",
        resize: "none",
        border: 0,
        boxShadow: "none",
        padding: 0,
        background: "transparent",
        color: "inherit",
        fontFamily: "inherit",
      }}
    />
  );
}

function BlockControl({
  selected,
  change,
  t,
  edit,
  onOpen,
  children,
}: {
  selected: boolean;
  change?: "changed" | "deleted" | "new";
  t: Translate;
  edit?: ParagraphEdit;
  onOpen(): void;
  children: ReactNode;
}) {
  const restore = useRef(false);
  const description = change && t(`docs.${change}`);
  if (edit)
    return (
      <ParagraphEditor
        {...edit}
        onReturn={() => {
          restore.current = true;
        }}
      />
    );
  return (
    <>
      {change && (
        <span
          aria-hidden
          title={description}
          style={{
            display: "flex",
            position: "absolute",
            insetInlineStart: "-1em",
            top: "calc(6px + .3em)",
            color: token.color.foregroundSoft,
          }}
        >
          <Icon
            size="xs"
            glyph={
              change === "new" ? Plus : change === "deleted" ? Minus : Pencil
            }
          />
        </span>
      )}
      <ButtonPrimitive
        nativeButton={false}
        render={<div />}
        ref={(trigger) => {
          if (!trigger || !restore.current) return;
          restore.current = false;
          trigger.focus({ preventScroll: true });
        }}
        aria-pressed={selected}
        aria-description={description}
        onClick={onOpen}
        style={
          change === "deleted"
            ? {
                color: token.color.foregroundSoft,
                textDecoration: "line-through",
              }
            : undefined
        }
      >
        {children}
      </ButtonPrimitive>
    </>
  );
}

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

function BlockContent({ block, t }: { block: BlockView; t: Translate }) {
  if (block.kind === "table")
    return (
      <table
        aria-label={t("docs.table")}
        style={{ borderCollapse: "collapse", width: "100%" }}
      >
        <tbody>
          {block.rows.map((row, index) => (
            <tr key={index}>
              {row.map((cell, column) => (
                <td
                  key={column}
                  style={{
                    border: `1px solid ${token.surface.border}`,
                    padding: "4px 8px",
                    verticalAlign: "top",
                    whiteSpace: "pre-wrap",
                  }}
                >
                  {cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    );
  if (block.kind === "other")
    return (
      <Metadata>
        {t("docs.other", { element: block.element })}
        {block.text ? ` · ${block.text}` : ""}
      </Metadata>
    );
  const empty = !textOf(block.runs);
  return (
    <p style={paragraphStyle(block.style, block.alignment)}>
      {block.list && "• "}
      {empty ? (
        <span style={{ color: token.color.foregroundSoft }}>
          {t("docs.empty")}
        </span>
      ) : (
        <ParagraphText paragraph={block} />
      )}
    </p>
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

const frame = (selected: boolean): CSSProperties => ({
  position: "relative",
  display: "flex",
  flexDirection: "column",
  gap: token.layout.controlGap,
  minWidth: 0,
  padding: "6px 8px",
  borderRadius: token.radius.sm,
  background: selected ? token.surface.selected : undefined,
});

export function SavedBlock({
  item,
  selected,
  editing,
  editable,
  apply,
  onSelect,
  onInsert,
  reference,
  t,
}: {
  item: Extract<DocItem, { source: "saved" }>;
  selected: boolean;
  editing: boolean;
  editable: boolean;
  apply(change: (draft: Draft<DocOperation>) => Draft<DocOperation>): void;
  onSelect(selection: Selection | undefined, editing?: boolean): void;
  onInsert(after: BlockView): void;
  reference: ReactNode;
  t: Translate;
}) {
  const { block, saved, deleted } = item;
  const target = { source: "saved", id: block.id } as const;
  const open = () =>
    onSelect(
      target,
      editable &&
        !deleted &&
        block.kind === "paragraph" &&
        block.runs.length > 0,
    );
  return (
    <div role="listitem" data-block={block.id} style={frame(selected)}>
      <BlockControl
        selected={selected}
        t={t}
        change={deleted ? "deleted" : item.changed ? "changed" : undefined}
        onOpen={open}
        edit={
          editing && block.kind === "paragraph"
            ? {
                text: textOf(block.runs),
                style: block.style,
                alignment: block.alignment,
                label: t("docs.text"),
                onClose(text) {
                  onSelect(target);
                  if (text !== undefined && saved.kind === "paragraph")
                    apply((draft) => editText(draft, saved, text));
                },
              }
            : undefined
        }
      >
        <BlockContent block={block} t={t} />
      </BlockControl>
      {selected && (
        <SavedActions
          block={saved}
          style={block.kind === "paragraph" ? block.style : ""}
          deleted={deleted}
          editable={editable}
          apply={apply}
          onInsert={onInsert}
          reference={reference}
          t={t}
        />
      )}
    </div>
  );
}

function SavedActions({
  block,
  style,
  deleted,
  editable,
  apply,
  onInsert,
  reference,
  t,
}: {
  block: BlockView;
  // The paragraph style the draft shows.
  style: string;
  deleted: boolean;
  editable: boolean;
  apply(change: (draft: Draft<DocOperation>) => Draft<DocOperation>): void;
  onInsert(after: BlockView): void;
  reference: ReactNode;
  t: Translate;
}) {
  return (
    <>
      <Toolbar label={t("docs.actions")}>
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
        <Button
          disabled={!editable || deleted}
          onClick={() => onInsert(block)}
          variant="ghost"
        >
          {t("docs.insert")}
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
        {reference}
      </Toolbar>
      {block.kind === "paragraph" && !block.runs.length && (
        <Metadata>{t("docs.emptyHelp")}</Metadata>
      )}
    </>
  );
}

export function InsertedBlock({
  index,
  paragraph,
  selected,
  editing,
  editable,
  apply,
  onSelect,
  t,
}: {
  index: number;
  paragraph: InsertedParagraph;
  selected: boolean;
  editing: boolean;
  editable: boolean;
  apply(change: (draft: Draft<DocOperation>) => Draft<DocOperation>): void;
  onSelect(selection: Selection | undefined, editing?: boolean): void;
  t: Translate;
}) {
  const style = paragraph.style ?? DEFAULT_PARAGRAPH_STYLE;
  const target = { source: "inserted", index } as const;
  return (
    <div role="listitem" style={frame(selected)}>
      <BlockControl
        selected={selected}
        change="new"
        t={t}
        onOpen={() => onSelect(target, editable)}
        edit={
          editing
            ? {
                text: paragraph.text,
                style,
                label: t("docs.text"),
                onClose(text) {
                  onSelect(target);
                  if (text !== undefined)
                    apply((draft) => changeInserted(draft, index, { text }));
                },
              }
            : undefined
        }
      >
        <p style={paragraphStyle(style)}>
          {paragraph.text || (
            <span style={{ color: token.color.foregroundSoft }}>
              {t("docs.empty")}
            </span>
          )}
        </p>
      </BlockControl>
      {selected && (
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
              onSelect(undefined);
            }}
            variant="ghost"
          >
            {t("docs.delete")}
          </Button>
        </Toolbar>
      )}
    </div>
  );
}
