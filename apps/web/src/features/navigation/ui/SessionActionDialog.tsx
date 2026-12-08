import { createElement, Suspense, type RefObject } from "react";
import { type CapturedSession } from "@flame/component-sdk";
import { type SessionActionSpec } from "@/features/navigation/public/sessionActions";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { Modal } from "@flame/ui";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import { useLocale, useT } from "@/lib/i18n/index";
import { sessionDisplayTitle } from "@/features/agent/public/session";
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
  return (
    <Modal
      open
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <Modal.Backdrop>
        <Modal.Container size="lg" finalFocus={finalFocus}>
          <Modal.Dialog>
            <Modal.CloseTrigger aria-label={t("common.close")} />
            <Modal.Header>
              <Modal.Heading>{title}</Modal.Heading>
            </Modal.Header>
            <Modal.Body>
              <Modal.Description>{sessionDisplayTitle(t, session.title)}</Modal.Description>
              <PluginBoundary plugin={action.id} label={title}>
                <Suspense fallback={<p role="status">{t("packages.module.loading")}</p>}>
                  {createElement(action.component, { session })}
                </Suspense>
              </PluginBoundary>
            </Modal.Body>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}
