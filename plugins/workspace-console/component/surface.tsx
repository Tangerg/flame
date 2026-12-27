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
  Modal,
  Notice,
  ToggleButton,
  Icon,
  Tooltip,
  type IconGlyph,
  handoffFocus,
  useContentVisible,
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
    flex: 1,
    minWidth: 0,
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
  addressField: { flex: 1, minWidth: 0 },
  browserLaunch: {
    width: "min(100%, 27rem)",
    display: "flex",
    position: "relative",
    alignItems: "center",
    gap: space.s2,
    marginBlockEnd: space.s16,
  },
  launchError: {
    position: "absolute",
    top: "100%",
    paddingBlockStart: space.s2,
  },
  browserMark: {
    position: "absolute",
    insetInlineStart: space.s3,
    pointerEvents: "none",
    color: color.muted,
  },
  launchField: {
    flex: 1,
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
  browserError: {
    color: color.dangerSoftForeground,
    fontSize: fontSize.uiSm,
    margin: 0,
    overflowWrap: "anywhere",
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

function imageFile(source: string) {
  const bytes = Uint8Array.from(
    atob(source.slice(source.indexOf(",") + 1)),
    (ch) => ch.charCodeAt(0),
  );
  return new File([bytes], "viewport.jpg", { type: "image/jpeg" });
}

export type Capture = { label: string; text: string; image?: string };

export function Snapshot({
  value,
  trigger,
  dismiss,
  returnFocus,
  context,
  locale,
}: PluginComponentProps & {
  value?: Capture;
  trigger: RefObject<HTMLElement | null>;
  dismiss: () => void;
  returnFocus: () => HTMLElement | null | undefined;
}) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const content = useRef<HTMLDivElement>(null);
  const [refused, setRefused] = useState(false);
  useLayoutEffect(() => {
    setRefused(false);
    content.current?.scrollTo({ top: 0 });
  }, [value]);
  return (
    <DialogPresence>
      {visible && value && (
        <Modal
          open
          onOpenChange={(open) => {
            if (!open) dismiss();
          }}
        >
          <Modal.Backdrop>
            <Modal.Container
              size={value.image ? "xl" : "lg"}
              initialFocus={content}
              finalFocus={() =>
                trigger.current?.isConnected
                  ? trigger.current
                  : (returnFocus() ?? false)
              }
            >
              <Modal.Dialog>
                <Modal.Header>
                  <Modal.Heading>{value.label}</Modal.Heading>
                </Modal.Header>
                <Modal.Body ref={content} tabIndex={0}>
                  {refused && (
                    <Notice status="danger">{t("composerUnavailable")}</Notice>
                  )}
                  {value.image && (
                    <img
                      src={value.image}
                      alt={value.label}
                      style={{
                        display: "block",
                        maxWidth: "100%",
                        marginInline: "auto",
                      }}
                    />
                  )}
                  {value.text && (
                    <pre
                      style={{
                        margin: 0,
                        paddingBlock: space.s2,
                        fontSize: fontSize.uiSm,
                        whiteSpace: "pre-wrap",
                        overflowWrap: "anywhere",
                        userSelect: "text",
                      }}
                    >
                      {value.text}
                    </pre>
                  )}
                </Modal.Body>
                <Modal.Footer>
                  <Button variant="tertiary" onClick={dismiss}>
                    {t("common.close")}
                  </Button>
                  {context.composer && (
                    <Button
                      variant="primary"
                      onClick={() => {
                        const accepted = value.image
                          ? context.composer?.addImage?.(imageFile(value.image))
                          : context.composer?.addReference(value);
                        if (accepted) dismiss();
                        else {
                          setRefused(true);
                          content.current?.scrollTo({ top: 0 });
                        }
                      }}
                    >
                      {t("attach")}
                    </Button>
                  )}
                </Modal.Footer>
              </Modal.Dialog>
            </Modal.Container>
          </Modal.Backdrop>
        </Modal>
      )}
    </DialogPresence>
  );
}

export function ConsoleToggle({
  glyph,
  label,
  pressed,
  onPressedChange,
  disabled,
}: {
  glyph: IconGlyph;
  label: string;
  pressed: boolean;
  onPressedChange(pressed: boolean): void;
  disabled?: boolean;
}) {
  return (
    <Tooltip>
      <ToggleButton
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
