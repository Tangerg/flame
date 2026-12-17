import { createElement, Suspense, useMemo, useRef, useState, type RefObject } from "react";
import * as stylex from "@stylexjs/stylex";
import { type CapturedSession } from "@flame/component-sdk";
import { type SessionActionSpec } from "@/features/navigation/public/sessionActions";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Modal, Skeleton } from "@flame/ui";
import { layout, radius, space } from "@flame/ui/tokens.stylex";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { useLocale, useT } from "@/lib/i18n/index";

const styles = stylex.create({
  pending: {
    // The module can resolve before its separate React root paints the form.
    display: {
      default: "none",
      ":only-child": "grid",
      ':has(+ [data-slot="installed-component-mount"]:empty)': "grid",
    },
    gap: layout.sectionGap,
  },
  field: { height: space.s9, borderRadius: radius.field },
  actions: { display: "flex", justifyContent: "flex-end", gap: layout.contentGap },
  button: { height: "var(--control-height-md)", width: "3.75rem", borderRadius: radius.button },
});

export function SessionActionDialog({
  action,
  session,
  close,
  finalFocus,
}: {
  action: SessionActionSpec;
  session: CapturedSession;
  close(): void;
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const t = useT();
  const title = presentationTitle(action.title, action.localizedTitles, useLocale());
  const [open, setOpen] = useState(true);
  const popup = useRef<HTMLDivElement>(null);
  const input = useMemo(
    () => ({
      cancelLabel: t("common.cancel"),
      closeLabel: t("common.close"),
      close: () => setOpen(false),
    }),
    [t],
  );
  return (
    <Modal
      open={open}
      onOpenChange={setOpen}
      onOpenChangeComplete={(visible) => {
        if (!visible) close();
      }}
    >
      <Modal.Backdrop>
        <Modal.Container
          ref={popup}
          size="sm"
          initialFocus={() => popup.current?.querySelector("input") ?? popup.current}
          finalFocus={finalFocus}
        >
          <Modal.Dialog>
            <Modal.CloseTrigger aria-label={input.closeLabel} />
            <Modal.Header>
              <Modal.Heading>{title}</Modal.Heading>
            </Modal.Header>
            <Modal.Body>
              <div role="status" aria-label={t("common.loading")} {...stylex.props(styles.pending)}>
                <Skeleton {...stylex.props(styles.field)} />
                <div {...stylex.props(styles.actions)}>
                  <Skeleton {...stylex.props(styles.button)} />
                  <Skeleton {...stylex.props(styles.button)} />
                </div>
              </div>
              <PluginBoundary plugin={action.id} label={title}>
                <Suspense fallback={null}>
                  {createElement(action.component, { session, input })}
                </Suspense>
              </PluginBoundary>
            </Modal.Body>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
