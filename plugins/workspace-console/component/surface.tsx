import {
  type CSSProperties,
  type RefObject,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  Button,
  ConfirmDialog,
  DialogPresence,
  ToggleButton,
  Icon,
  Tooltip,
  type IconGlyph,
  handoffFocus,
} from "@flame/ui";
import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  color,
  fontSize,
  layout,
  radius,
  space,
  surface,
  weight,
} from "@flame/ui/tokens.stylex";
import { catalogs } from "./catalogs";

export const styles = {
  pane: {
    height: "100%",
    minHeight: 0,
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    gap: space.s2,
    padding: layout.compactGutter,
  },
  toolbar: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
  },
  directory: {
    display: "flex",
    alignItems: "center",
    gap: space.s1_5,
    flex: "1 1 10ch",
    minWidth: 0,
    fontWeight: weight.medium,
  },
  directoryName: {
    minWidth: 0,
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  terminal: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    backgroundColor: surface.canvas,
    color: color.foreground,
  },
  address: {
    minWidth: 0,
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
  addressField: { flex: 1, minWidth: 0 },
  browserLaunch: {
    width: "min(100%, 30rem)",
    gap: space.s3,
    padding: space.s1,
    marginBlockEnd: space.s12,
  },
  launchRow: {
    display: "flex",
    alignItems: "flex-start",
    justifyContent: "flex-end",
    flexWrap: "wrap",
    gap: space.s2,
  },
  browserMark: {
    position: "absolute",
    insetInlineStart: space.s3,
    pointerEvents: "none",
    color: color.muted,
  },
  launchField: {
    minWidth: 0,
    display: "flex",
    position: "relative",
    alignItems: "center",
  },
  browserTools: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1,
    minHeight: space.s8,
  },
  browserChoice: {
    display: "grid",
    gap: space.s0_5,
    paddingBlock: space.s1,
  },
  secondary: { color: color.foregroundFaint, fontSize: fontSize.uiSm },
  start: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    gap: space.s4,
    minHeight: 0,
    overflow: "auto",
    paddingInline: space.s1,
    alignItems: "center",
  },
  screen: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    display: "grid",
    placeItems: "center",
    borderRadius: radius.sm,
    backgroundColor: surface.canvas,
  },
  image: {
    display: "block",
    width: "100%",
    height: "100%",
    minHeight: 0,
    objectFit: "contain",
    userSelect: "none",
  },
} satisfies Record<string, CSSProperties>;

// Finish the handoff only if the user hasn't moved to another control.
export function useLaunchFocus(
  ready: boolean,
  input: () => HTMLElement | null | undefined,
  launch?: RefObject<HTMLElement | null>,
) {
  const focusInput = useEffectEvent(() => {
    const target = input();
    if (!target) return;
    const doc = target.ownerDocument;
    if (doc.activeElement === doc.body) handoffFocus(doc.body, target);
    else if (launch?.current) handoffFocus(launch.current, target);
  });
  useLayoutEffect(() => {
    if (ready) focusInput();
  }, [ready]);
}

export function ConsoleToggle({
  ref,
  glyph,
  label,
  pressed,
  onPressedChange,
  disabled,
}: {
  ref?: RefObject<HTMLButtonElement | null>;
  glyph: IconGlyph;
  label: string;
  pressed: boolean;
  onPressedChange(pressed: boolean): void;
  disabled?: boolean;
}) {
  return (
    <Tooltip>
      <ToggleButton
        ref={ref}
        isIconOnly
        aria-label={label}
        size="sm"
        variant="ghost"
        pressed={pressed}
        disabled={disabled}
        onPressedChange={onPressedChange}
      >
        <Icon glyph={glyph} />
      </ToggleButton>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
  );
}

export function ShareButton({
  label,
  description,
  shared,
  disabled,
  onShare,
  t,
}: {
  label: string;
  description: string;
  shared: boolean;
  disabled?: boolean;
  onShare(enabled: boolean): void;
  t: ReturnType<typeof useTranslator>;
}) {
  const [confirming, setConfirming] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <>
      <ToggleButton
        ref={trigger}
        size="sm"
        variant="ghost"
        disabled={disabled}
        pressed={shared}
        onPressedChange={() => (shared ? onShare(false) : setConfirming(true))}
      >
        {shared ? t("unshare") : label}
      </ToggleButton>
      <DialogPresence>
        {confirming && (
          <ConfirmDialog
            open
            title={label}
            description={description}
            finalFocus={trigger}
            confirmLabel={t("share")}
            cancelLabel={t("common.cancel")}
            onCancel={() => setConfirming(false)}
            onConfirm={() => {
              setConfirming(false);
              onShare(true);
            }}
          />
        )}
      </DialogPresence>
    </>
  );
}

// Keep escaped UTF-8 input below the local socket packet limit.
export function sendText(data: string, send: (chunk: string) => boolean) {
  for (let i = 0; i < data.length;) {
    let end = Math.min(i + 8192, data.length);
    if (end < data.length && /[\uD800-\uDBFF]/u.test(data[end - 1]!)) end--;
    if (!send(data.slice(i, end))) return;
    i = end;
  }
}
