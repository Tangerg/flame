import { useRef, useState, type CSSProperties } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  Metadata,
  Toolbar,
  Chip,
  ToggleButtonGroup,
  ToggleButton,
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
    fontSize: size,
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

// A paragraph has no line breaks here, so Enter writes it into the draft.
function ParagraphEditor({
  text,
  style,
  alignment,
  label,
  onCommit,
  onCancel,
}: {
  text: string;
  style: string;
  alignment?: string;
  label: string;
  onCommit(text: string): void;
  onCancel(): void;
}) {
  const [value, setValue] = useState(text);
  // Enter, blur and Escape can each end the entry; only the first counts.
  const settled = useRef(false);
  const settle = (commit: boolean) => {
    if (settled.current) return;
    settled.current = true;
    if (commit) onCommit(value);
    else onCancel();
  };
  return (
    <textarea
      aria-label={label}
      autoFocus
      value={value}
      rows={Math.max(1, Math.ceil(value.length / 80))}
      onChange={(event) => setValue(event.target.value.replace(/\n/gu, ""))}
      onBlur={() => settle(true)}
      onKeyDown={(event) => {
        if (event.key === "Enter") {
          event.preventDefault();
          settle(true);
        } else if (event.key === "Escape") {
          event.preventDefault();
          settle(false);
        }
      }}
      style={{
        ...paragraphStyle(style, alignment),
        display: "block",
        width: "100%",
        boxSizing: "border-box",
        resize: "none",
        border: 0,
        outline: "none",
        padding: 0,
        background: "transparent",
        color: "inherit",
        font: "inherit",
      }}
    />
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
  return (
    <ToggleButtonGroup
      disabled={disabled}
      aria-label={t("docs.style")}
      disallowEmptySelection
      value={[styleOf(value) as ParagraphStyle]}
      onValueChange={([next]) => next !== undefined && onChange(next)}
    >
      {PARAGRAPH_STYLES.map((style) => (
        <ToggleButton key={style} value={style}>
          {t(`docs.style.${style}`)}
        </ToggleButton>
      ))}
    </ToggleButtonGroup>
  );
}

const frame = (selected: boolean, deleted: boolean): CSSProperties => ({
  padding: "6px 8px",
  borderRadius: token.radius.sm,
  outline: selected ? `2px solid ${token.color.accent}` : undefined,
  background: deleted ? token.surface.surfaceTertiary : undefined,
});

export function SavedBlock({
  item,
  selected,
  editing,
  editable,
  dirty,
  apply,
  onSelect,
  onInsert,
  onHand,
  handLabel,
  t,
}: {
  item: Extract<DocItem, { source: "saved" }>;
  selected: boolean;
  editing: boolean;
  editable: boolean;
  dirty: boolean;
  apply(change: (draft: Draft<DocOperation>) => Draft<DocOperation>): void;
  onSelect(selection: Selection | undefined, editing?: boolean): void;
  onInsert(after: BlockView): void;
  onHand(block: BlockView): void;
  handLabel: string;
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
    <div role="listitem" data-block={block.id} style={frame(selected, deleted)}>
      <div
        role="button"
        tabIndex={0}
        aria-pressed={selected}
        onClick={open}
        style={
          deleted ? { opacity: 0.6, textDecoration: "line-through" } : undefined
        }
        onKeyDown={(event) => {
          if (event.target !== event.currentTarget || event.key !== "Enter")
            return;
          event.preventDefault();
          open();
        }}
      >
        {editing && block.kind === "paragraph" ? (
          <ParagraphEditor
            text={textOf(block.runs)}
            style={block.style}
            alignment={block.alignment}
            label={t("docs.text")}
            onCommit={(text) => {
              onSelect(target);
              saved.kind === "paragraph" &&
                apply((draft) => editText(draft, saved, text));
            }}
            onCancel={() => onSelect(target)}
          />
        ) : (
          <BlockContent block={block} t={t} />
        )}
      </div>
      {item.changed && !deleted && <Chip>{t("docs.changed")}</Chip>}
      {deleted && <Chip>{t("docs.deleted")}</Chip>}
      {selected && (
        <SavedActions
          block={saved}
          style={block.kind === "paragraph" ? block.style : ""}
          deleted={deleted}
          editable={editable}
          dirty={dirty}
          apply={apply}
          onInsert={onInsert}
          onHand={onHand}
          handLabel={handLabel}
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
  dirty,
  apply,
  onInsert,
  onHand,
  handLabel,
  t,
}: {
  block: BlockView;
  // The paragraph style the draft shows.
  style: string;
  deleted: boolean;
  editable: boolean;
  dirty: boolean;
  apply(change: (draft: Draft<DocOperation>) => Draft<DocOperation>): void;
  onInsert(after: BlockView): void;
  onHand(block: BlockView): void;
  handLabel: string;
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
        <Button disabled={dirty} onClick={() => onHand(block)} variant="ghost">
          {handLabel}
        </Button>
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
    <div
      role="listitem"
      style={{
        ...frame(selected, false),
        background: token.surface.accentSoft,
      }}
    >
      <div
        role="button"
        tabIndex={0}
        aria-pressed={selected}
        onClick={() => onSelect(target, editable)}
      >
        {editing ? (
          <ParagraphEditor
            text={paragraph.text}
            style={style}
            label={t("docs.text")}
            onCommit={(text) => {
              onSelect(target);
              apply((draft) => changeInserted(draft, index, { text }));
            }}
            onCancel={() => onSelect(target)}
          />
        ) : (
          <p style={paragraphStyle(style)}>
            {paragraph.text || (
              <span style={{ color: token.color.foregroundSoft }}>
                {t("docs.empty")}
              </span>
            )}
          </p>
        )}
      </div>
      <Chip>{t("docs.new")}</Chip>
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
