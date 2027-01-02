import type { ReactElement, Ref, RefObject } from "react";

/** What a person opened or closed an overlay with. Empty when no press did. */
export type OverlayPress = "keyboard" | "mouse" | "pen" | "touch" | "";

/**
 * Where the focus goes when an overlay opens or closes. `true` stands for its
 * usual place, and `false` leaves the focus where it is.
 */
export type OverlayFocus =
  | boolean
  | RefObject<HTMLElement | null>
  | ((by: OverlayPress) => HTMLElement | boolean | null | undefined);

export interface OverlayProps {
  open?: boolean;
  onOpenChange?(open: boolean): void;
  /**
   * Once it has come in, or has gone out and let go of the page. What runs then
   * can take the focus, which otherwise goes to `finalFocus`.
   */
  onOpenChangeComplete?(open: boolean): void;
}

export interface OverlayTriggerProps {
  /** Reaches the control, which keeps a ref of its own. */
  ref?: Ref<HTMLButtonElement>;
  id?: string;
  /** Names a control that its owner could not name. */
  "aria-label"?: string;
  /** The control that opens the overlay. */
  children: ReactElement;
}

export function overlayFocus(
  focus: OverlayFocus | undefined,
  by: OverlayPress,
): HTMLElement | boolean | null | undefined {
  if (typeof focus === "function") return focus(by);
  return typeof focus === "object" ? focus.current : (focus ?? true);
}
