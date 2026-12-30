import type { Popover as BasePopover } from "@base-ui/react/popover";
import { useMemo, useRef } from "react";
import { handoffFocus } from "../focus";

export function usePopoverExit() {
  const opener = useRef<HTMLButtonElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const actionsRef = useRef<BasePopover.Root.Actions>(null);
  const left = useRef(false);
  return useMemo(
    () => ({
      opener,
      content,
      actionsRef,
      initialFocus() {
        left.current = false;
        return content.current;
      },
      finalFocus() {
        return !left.current;
      },
      leave() {
        left.current = true;
        if (content.current) handoffFocus(content.current, opener.current);
        actionsRef.current?.close();
      },
    }),
    [],
  );
}
