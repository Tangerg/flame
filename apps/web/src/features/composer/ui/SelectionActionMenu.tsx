import { useEffect, useState } from "react";
import type { TextSelectionInvocation } from "@flame/component-sdk";
import { useComposer } from "@/features/composer/public/composer";
import { Dropdown } from "@flame/ui";
import {
  captureTextSelection,
  useTextSelectionActions,
} from "@/features/composer/public/textSelection";

interface SelectionMenu {
  readonly x: number;
  readonly y: number;
  readonly selection: TextSelectionInvocation;
}

export function SelectionActionMenu() {
  const { captureAddReference } = useComposer();
  const actions = useTextSelectionActions();
  const hasActions = actions.length > 0;
  const [menu, setMenu] = useState<SelectionMenu | null>(null);
  useEffect(() => {
    if (!hasActions) {
      setMenu(null);
      return;
    }
    const open = (event: MouseEvent) => {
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
      setMenu({ x: event.clientX, y: event.clientY, selection });
    };
    document.addEventListener("contextmenu", open);
    return () => document.removeEventListener("contextmenu", open);
  }, [captureAddReference, hasActions]);
  if (!hasActions || !menu) return null;
  return (
    <Dropdown
      open
      onOpenChange={(open) => {
        if (!open) setMenu(null);
      }}
    >
      <Dropdown.Popover
        anchor={{ getBoundingClientRect: () => new DOMRect(menu.x, menu.y, 0, 0) }}
        finalFocus={false}
      >
        <Dropdown.Menu>
          {actions.map((action) => (
            <Dropdown.Item
              key={action.id}
              onClick={() => {
                action.run(menu.selection);
                setMenu(null);
              }}
            >
              {action.label}
            </Dropdown.Item>
          ))}
        </Dropdown.Menu>
      </Dropdown.Popover>
    </Dropdown>
  );
}
