import { createElement, Suspense, useMemo, useState, type RefObject } from "react";
import * as stylex from "@stylexjs/stylex";
import { type CapturedSession } from "@flame/component-sdk";
import { type SessionActionSpec } from "@/features/navigation/public/sessionActions";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Modal } from "@flame/ui";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { useLocale, useT } from "@/lib/i18n/index";

const styles = stylex.create({
  // Reserve the field and action row while the installed component mounts.
  body: {
    boxSizing: "content-box",
    minHeight: "calc(2.25rem + var(--layout-section-gap) + var(--control-height-md))",
    alignContent: "center",
  },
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
        <Modal.Container size="sm" finalFocus={finalFocus}>
          <Modal.Dialog>
            <Modal.CloseTrigger aria-label={input.closeLabel} />
            <Modal.Header>
              <Modal.Heading>{title}</Modal.Heading>
            </Modal.Header>
            <Modal.Body {...stylex.props(styles.body)}>
              <PluginBoundary plugin={action.id} label={title}>
                <Suspense fallback={<p role="status">{t("packages.module.loading")}</p>}>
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
