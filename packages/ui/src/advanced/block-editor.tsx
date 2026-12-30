import { Minus, Pencil, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import {
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type Ref,
} from "react";
import { ButtonPrimitive } from "../basic/button-primitive";
import { caretToEnd, useFocusExit } from "../focus";
import { Icon } from "../basic/font-scale";
import { isImeKey } from "../keyboard";
import { useSharedRef } from "../shared-ref";
import { TextArea } from "../basic/text-field";
import {
  color,
  layout,
  leading,
  radius,
  space,
  surface,
  weight,
} from "../tokens.stylex";

export interface BlockSelection {
  key: string | number;
  editing?: boolean;
}

export interface EditorParagraph {
  text: string;
  formatted?: ReactNode;
  heading?: "title" | 1 | 2 | 3;
  align?: "center" | "end" | "justify";
  onCommit?(value: string): void;
}

export type EditorBlock = {
  key: BlockSelection["key"];
  change?: { kind: "new" | "changed" | "deleted"; label: string };
  actions?: ReactNode;
} & (
  | { paragraph: EditorParagraph; content?: never }
  | { paragraph?: never; content: ReactNode }
);

export interface BlockEditorProps {
  ref?: Ref<HTMLDivElement>;
  label: string;
  description: string;
  emptyLabel: string;
  editLabel: string;
  editDescription: string;
  readOnly?: boolean;
  blocks: readonly EditorBlock[];
  selection?: BlockSelection;
  onSelectionChange(selection: BlockSelection): void;
}

const styles = stylex.create({
  list: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    gap: space.s1,
  },
  row: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    gap: layout.controlGap,
    minWidth: 0,
    paddingBlock: space.s1_5,
    // The fill reaches out, so that the text stands at the edge of the page.
    marginInline: `calc(-1 * ${space.s2})`,
    paddingInlineStart: space.s2,
    paddingInlineEnd: space.s6,
    borderRadius: radius.sm,
    backgroundColor: {
      default: "transparent",
      ":has(> [data-slot='block-trigger']:hover)": surface.hover,
    },
    // The keyboard's place. A ring would run through the text.
    backgroundImage: {
      default: null,
      ":has(> [data-slot='block-trigger']:focus-visible)":
        "linear-gradient(var(--focus) 0 0)",
    },
    backgroundRepeat: "no-repeat",
    backgroundSize: "2px 100%",
    backgroundPosition: { default: "left", ":dir(rtl)": "right" },
  },
  active: { backgroundColor: surface.selected },
  change: {
    display: "flex",
    alignItems: "center",
    position: "absolute",
    insetInlineEnd: space.s2,
    top: space.s1_5,
    height: "1lh",
    lineHeight: leading.relaxed,
    color: color.foregroundSoft,
  },
  trigger: {
    minWidth: 0,
    overflowWrap: "anywhere",
    cursor: "pointer",
    outline: {
      default: null,
      ":focus-visible": {
        default: "none",
        "@media (forced-colors: active)": "var(--focus-ring)",
      },
    },
  },
  editable: { cursor: "text" },
  deleted: { textDecoration: "line-through", color: color.foregroundSoft },
  empty: { color: color.foregroundSoft },
  paragraph: {
    display: "block",
    margin: 0,
    fontFamily: "inherit",
    fontSize: "inherit",
    fontWeight: "inherit",
    lineHeight: leading.relaxed,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    textAlign: "start",
  },
  heading: { fontWeight: weight.semibold },
  title: { fontSize: "1.75em" },
  first: { fontSize: "1.5em" },
  second: { fontSize: "1.25em" },
  third: { fontSize: "1.1em" },
  center: { textAlign: "center" },
  end: { textAlign: "end" },
  justify: { textAlign: "justify" },
  editor: {
    minHeight: "1lh",
    width: "100%",
    padding: 0,
    borderWidth: 0,
    resize: "none",
    boxShadow: "none",
    backgroundColor: "transparent",
    color: "inherit",
    borderRadius: radius.xs,
  },
});

const headingSize = {
  title: styles.title,
  1: styles.first,
  2: styles.second,
  3: styles.third,
};

function paragraphStyle({ heading, align }: EditorParagraph, editing = false) {
  return stylex.props(
    styles.paragraph,
    !!heading && styles.heading,
    !!heading && headingSize[heading],
    align && styles[align],
    editing && styles.editor,
  );
}

function Entry({
  paragraph,
  label,
  description,
  onFinish,
}: {
  paragraph: EditorParagraph;
  label: string;
  description: string;
  onFinish(keyboard: boolean): void;
}) {
  const [text, setText] = useState(paragraph.text);
  const settled = useRef(false);
  function finish(save: boolean, keyboard = false) {
    if (settled.current) return;
    settled.current = true;
    if (save && text !== paragraph.text) paragraph.onCommit?.(text);
    onFinish(keyboard);
  }
  return (
    <TextArea
      rows={1}
      ref={caretToEnd}
      autoFocus
      aria-label={label}
      aria-description={description}
      value={text}
      onChange={(event) =>
        setText(event.currentTarget.value.replace(/\n/gu, ""))
      }
      onBlur={() => finish(true)}
      onKeyDown={(event) => {
        if (event.defaultPrevented || isImeKey(event.nativeEvent)) return;
        if (event.key !== "Enter" && event.key !== "Escape") return;
        event.preventDefault();
        event.stopPropagation();
        finish(event.key === "Enter", true);
      }}
      {...paragraphStyle(paragraph, true)}
    />
  );
}

const changes = { new: Plus, changed: Pencil, deleted: Minus };

export function BlockEditor({
  ref,
  label,
  description,
  emptyLabel,
  editLabel,
  editDescription,
  readOnly,
  blocks,
  selection,
  onSelectionChange,
}: BlockEditorProps) {
  const list = useRef<HTMLDivElement>(null);
  const shared = useSharedRef(list, ref);
  const current = useRef<HTMLButtonElement>(null);
  const restore = useRef<boolean | number>(false);
  const shown = useRef(selection?.key);
  const selected = blocks.findIndex(({ key }) => key === selection?.key);
  const tabStop = Math.max(0, selected);
  const recover = useFocusExit(() => {
    restore.current = tabStop;
  });
  useLayoutEffect(() => {
    const root = list.current;
    if (!root) return;
    const focused = root.ownerDocument.activeElement;
    const locate = focused === root && selected !== -1;
    const isNew = selection?.key !== shown.current;
    shown.current = selection?.key;
    const returning = restore.current;
    restore.current = false;
    // Chosen by a link while the reader is at work elsewhere.
    if (isNew && selected !== -1 && !root.contains(focused)) {
      current.current?.scrollIntoView({ block: "center" });
      return;
    }
    if (!locate && returning === false) return;
    if (!root.contains(focused) && focused !== root.ownerDocument.body) return;
    if (typeof returning === "number" && selected === -1 && blocks.length) {
      restore.current = true;
      onSelectionChange({
        key: blocks[Math.min(returning, blocks.length - 1)]!.key,
      });
      return;
    }
    const next = current.current ?? root;
    next.focus({ preventScroll: true });
    next.scrollIntoView({ block: locate ? "center" : "nearest" });
  });
  function navigate(event: KeyboardEvent, index: number) {
    if (
      event.defaultPrevented ||
      event.metaKey ||
      event.altKey ||
      event.ctrlKey ||
      event.shiftKey ||
      isImeKey(event.nativeEvent)
    ) {
      return;
    }
    const to = {
      ArrowUp: index - 1,
      ArrowDown: index + 1,
      Home: 0,
      End: blocks.length - 1,
    }[event.key];
    if (to === undefined) return;
    event.preventDefault();
    const target = blocks[to];
    if (!target || index === to) return;
    restore.current = true;
    onSelectionChange({ key: target.key });
  }
  return (
    <div
      data-slot="block-editor"
      ref={shared}
      tabIndex={-1}
      role="list"
      aria-label={label}
      aria-description={description}
      {...stylex.props(styles.list)}
    >
      {blocks.map(({ key, change, paragraph, content, actions }, index) => {
        const active = selected === index;
        const deleted = change?.kind === "deleted";
        const editable = !!paragraph?.onCommit && !deleted && !readOnly;
        const editing = active && selection?.editing && editable;
        return (
          <div
            ref={recover}
            key={typeof key + key}
            data-block={key}
            role="listitem"
            {...stylex.props(styles.row, active && styles.active)}
          >
            {change && (
              <span
                aria-hidden
                title={change.label}
                {...stylex.props(
                  styles.change,
                  !!paragraph?.heading && headingSize[paragraph.heading],
                )}
              >
                <Icon size="xs" glyph={changes[change.kind]} />
              </span>
            )}
            {editing && paragraph ? (
              <Entry
                paragraph={paragraph}
                label={editLabel}
                description={editDescription}
                onFinish={(keyboard) => {
                  restore.current = keyboard;
                  onSelectionChange({ key });
                }}
              />
            ) : (
              <ButtonPrimitive
                nativeButton={false}
                render={<div />}
                data-slot="block-trigger"
                ref={index === tabStop ? current : undefined}
                tabIndex={index === tabStop ? 0 : -1}
                aria-pressed={active}
                aria-description={change?.label}
                onClick={() => onSelectionChange({ key, editing: editable })}
                onKeyDown={(event) => navigate(event, index)}
                {...stylex.props(
                  styles.trigger,
                  editable && styles.editable,
                  deleted && styles.deleted,
                )}
              >
                {paragraph ? (
                  <p {...paragraphStyle(paragraph)}>
                    {paragraph.text ? (
                      (paragraph.formatted ?? paragraph.text)
                    ) : (
                      <span {...stylex.props(styles.empty)}>{emptyLabel}</span>
                    )}
                  </p>
                ) : (
                  content
                )}
              </ButtonPrimitive>
            )}
            {active && actions}
          </div>
        );
      })}
    </div>
  );
}
