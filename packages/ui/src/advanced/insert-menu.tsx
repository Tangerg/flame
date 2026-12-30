import { Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { createContext, use, useId, useRef, type ReactNode } from "react";
import { useChoiceFocus, type ChoiceOrigin } from "./choice-focus";
import { Dropdown } from "../basic/dropdown";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { color, corner, leading, space } from "../tokens.stylex";
import { Tooltip } from "../basic/tooltip";
import { vocab } from "../vocabulary";

const styles = stylex.create({
  popup: {
    animationName: { default: null, ":is([data-ending-style])": "none" },
  },
  label: { minWidth: 0, overflowWrap: "anywhere" },
  note: {
    display: "block",
    maxWidth: "40ch",
    paddingInlineStart: `calc(${space.s2} + var(--icon-md) + ${space.s2})`,
    paddingInlineEnd: space.s2,
    marginBlockStart: `calc(-1 * ${space.s1})`,
    paddingBlockEnd: space.s2,
    fontSize: "0.925em",
    lineHeight: leading.snug,
    overflowWrap: "anywhere",
    color: color.muted,
  },
});

interface Action {
  label: string;
  icon: IconGlyph;
  unavailable?: string;
}

type Insertion = () => boolean;

const Prepare = createContext<((insert: Insertion | null) => void) | null>(
  null,
);

function Entry({
  label,
  icon,
  unavailable,
  shortcut,
  onClick,
}: Action & {
  shortcut?: string;
  onClick(): void;
}) {
  const note = useId();
  return (
    <>
      <Dropdown.Item
        textValue={label}
        disabled={!!unavailable}
        aria-describedby={unavailable ? note : undefined}
        shortcut={shortcut}
        onClick={onClick}
      >
        <Icon glyph={icon} />
        <span {...stylex.props(styles.label)}>{label}</span>
      </Dropdown.Item>
      {unavailable && (
        <span id={note} {...stylex.props(styles.note)}>
          {unavailable}
        </span>
      )}
    </>
  );
}

export interface InsertMenuItemProps extends Action {
  shortcut?: string;
  capture(): Insertion | null;
}

function Item({ capture, ...props }: InsertMenuItemProps) {
  const prepare = use(Prepare);
  if (!prepare) throw new Error("InsertMenu.Item needs an InsertMenu");
  return <Entry {...props} onClick={() => prepare(capture())} />;
}

export interface InsertMenuProps {
  label: string;
  origin?: ChoiceOrigin;
  files: Action & {
    accept: string;
    multiple?: boolean;
    onFiles(files: File[]): void;
  };
  children: ReactNode;
}

function Menu({ label, origin, files, children }: InsertMenuProps) {
  const popup = useChoiceFocus(origin);
  const pending = useRef<Insertion | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const receive = useRef<typeof files.onFiles | null>(null);
  return (
    <>
      <input
        ref={input}
        type="file"
        hidden
        aria-label={files.label}
        accept={files.accept}
        multiple={files.multiple}
        onChange={(event) => {
          const selected = Array.from(event.currentTarget.files ?? []);
          event.currentTarget.value = "";
          const deliver = receive.current;
          receive.current = null;
          if (selected.length) deliver?.(selected);
        }}
      />
      <Dropdown
        onOpenChange={(open) => {
          popup.onOpenChange(open);
          if (open) pending.current = null;
        }}
      >
        <Tooltip.Button
          {...popup.trigger}
          aria-label={label}
          variant="ghost"
          isIconOnly
          size="md"
          {...stylex.props(corner.pill, vocab.hold)}
        >
          <Icon glyph={Plus} size="lg" data-glyph="full" />
        </Tooltip.Button>
        <Dropdown.Popover
          ref={popup.popupRef}
          placement="top start"
          {...stylex.props(styles.popup)}
          finalFocus={() => {
            const insert = pending.current;
            pending.current = null;
            return insert ? !insert() : popup.finalFocus();
          }}
        >
          <Dropdown.Menu>
            <Entry
              {...files}
              onClick={() => {
                receive.current = files.onFiles;
                input.current?.click();
              }}
            />
            <Prepare
              value={(insert) => {
                pending.current = insert;
              }}
            >
              {children}
            </Prepare>
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
    </>
  );
}

export const InsertMenu = Object.assign(Menu, { Item });
