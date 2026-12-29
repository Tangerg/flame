import { useEffect, useState } from "react";
import type { TextSelectionInvocation } from "@flame/component-sdk";
import { Dropdown } from "@flame/ui";
import { useComposer } from "@/features/composer/public/composer";
import { SelectionItems } from "@/features/composer/public/SelectionItems";
import { captureTextSelection } from "@/features/composer/public/textSelection";
import { SelectionActions } from "./SelectionActions";

interface SelectionMenu {
  readonly x: number;
  readonly y: number;
  readonly selection: TextSelectionInvocation;
}

export function SelectionActionMenu() {
  return (
    <>
      <SelectionActions />
      <SelectionContextMenu />
    </>
  );
}

function SelectionContextMenu() {
  const { captureAddReference } = useComposer();
  const [menu, setMenu] = useState<SelectionMenu | null>(null);
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const show = (event: MouseEvent) => {
      if (
        event.defaultPrevented ||
        (event.target instanceof Element &&
          event.target.closest("input,textarea,[contenteditable]"))
      )
        return;
      const target = event.composedPath()[0];
      if (!(target instanceof Node)) return;
      const selection = captureTextSelection(captureAddReference, target);
      if (!selection) return;
      event.preventDefault();
      setMenu({ x: event.clientX, y: event.clientY, selection: selection.invocation });
      setOpen(true);
    };
    document.addEventListener("contextmenu", show);
    return () => document.removeEventListener("contextmenu", show);
  }, [captureAddReference]);
  if (!menu) return null;
  return (
    <Dropdown
      open={open}
      onOpenChange={setOpen}
      onOpenChangeComplete={(opened) => {
        if (!opened) setMenu(null);
      }}
    >
      <Dropdown.Popover anchor={{ getBoundingClientRect: () => new DOMRect(menu.x, menu.y, 0, 0) }}>
        <Dropdown.Menu>
          <SelectionItems selection={menu.selection} />
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
