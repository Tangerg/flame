import { Plus } from "@flame/icons/react";
import { createContext, use, useRef, type ReactNode } from "react";
import { useChoiceFocus, type ChoiceOrigin } from "./choice-focus";
import { Dropdown } from "../basic/dropdown";
import { Icon, type IconGlyph } from "../basic/font-scale";
import { Tooltip } from "../basic/tooltip";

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
  return (
    <Dropdown.Item
      textValue={label}
      icon={icon}
      description={unavailable}
      disabled={!!unavailable}
      shortcut={shortcut}
      onClick={onClick}
    >
      {label}
    </Dropdown.Item>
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
  const { trigger, popupRef, onOpenChange, finalFocus } =
    useChoiceFocus(origin);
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
          onOpenChange(open);
          if (open) pending.current = null;
        }}
      >
        <Dropdown.Trigger>
          <Tooltip.Button
            {...trigger}
            aria-label={label}
            variant="ghost"
            isIconOnly
            shape="pill"
          >
            <Icon glyph={Plus} size="lg" ink="full" />
          </Tooltip.Button>
        </Dropdown.Trigger>
        <Dropdown.Popover
          ref={popupRef}
          placement="top start"
          instantExit
          finalFocus={() => {
            const insert = pending.current;
            pending.current = null;
            return insert ? !insert() : finalFocus();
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
