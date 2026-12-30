import { Switch as BaseSwitch } from "@base-ui/react/switch";
import { useState, type ComponentPropsWithRef, type ReactNode } from "react";
import { composeClassName } from "../class-name";
import { usePressFeedback } from "./press-feedback";
import { Spinner } from "./spinner";
import {
  switchClasses,
  switchProgress,
  switchProgressMark,
} from "./switch.stylex";

export interface SwitchProps extends Omit<
  ComponentPropsWithRef<typeof BaseSwitch.Root>,
  "children" | "nativeButton" | "onCheckedChange" | "readOnly" | "render"
> {
  /** Names the switch beside it. Otherwise its field or `aria-label` does. */
  children?: ReactNode;
  /**
   * A change that waits for its owner returns a promise. Until it settles the
   * switch keeps its place and the user's focus, and takes no other change.
   */
  onCheckedChange?(checked: boolean): void | Promise<unknown>;
}

export function Switch({
  children,
  className,
  disabled = false,
  onCheckedChange,
  ...props
}: SwitchProps) {
  const press = usePressFeedback(props);
  const [pending, setPending] = useState(false);
  const labeled = Boolean(children);
  async function change(checked: boolean) {
    const settlement = onCheckedChange?.(checked);
    if (!(settlement instanceof Promise)) return;
    setPending(true);
    try {
      await settlement;
    } finally {
      setPending(false);
    }
  }
  return (
    <BaseSwitch.Root
      data-slot="switch"
      aria-busy={pending || undefined}
      {...props}
      {...press.events}
      disabled={disabled && !pending}
      readOnly={pending}
      onCheckedChange={(checked) => void change(checked)}
      className={composeClassName(
        (state) =>
          switchClasses.root(state, { labeled, pressed: press.pressed }),
        className,
      )}
      render={(root, state) => (
        <span {...root}>
          <span className={switchClasses.track(state)}>
            <span className={switchClasses.thumb(state)}>
              {pending && (
                <span {...switchProgressMark}>
                  <Spinner color="current" size="sm" {...switchProgress} />
                </span>
              )}
            </span>
          </span>
          {children}
        </span>
      )}
    />
  );
}
