import { type ComponentProps, type ReactNode, type Ref, useRef } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  AlertDialog,
  Button,
  FormField,
  Input,
  Modal,
  TextArea,
  vocab,
} from "@flame/ui";
import * as stylex from "@stylexjs/stylex";

type FinalFocus = ComponentProps<typeof Modal.Container>["finalFocus"];

export interface WorktreeDraft {
  source: string;
  base: string;
  setup: string;
}

export function CreateWorktree({
  ref,
  t,
  draft,
  onChange,
  creating,
  locked,
  feedback,
  finalFocus,
  onSubmit,
  onClose,
}: {
  ref: Ref<HTMLFormElement>;
  t: Translate;
  draft: WorktreeDraft;
  onChange(change: Partial<WorktreeDraft>): void;
  creating: boolean;
  locked: boolean;
  feedback: ReactNode;
  finalFocus: FinalFocus;
  onSubmit(): void;
  onClose(): void;
}) {
  const incomplete = !draft.source.trim() || !draft.base.trim();
  const folder = useRef<HTMLInputElement>(null);
  return (
    <Modal open onOpenChange={(open) => !open && onClose()}>
      <Modal.Backdrop>
        <Modal.Container
          size="md"
          initialFocus={folder}
          finalFocus={finalFocus}
        >
          <Modal.Dialog>
            <form
              ref={ref}
              style={{ display: "contents" }}
              onSubmit={(event) => {
                event.preventDefault();
                if (!locked && !incomplete) onSubmit();
              }}
            >
              <Modal.CloseTrigger aria-label={t("common.close")} />
              <Modal.Header>
                <Modal.Heading>{t("create")}</Modal.Heading>
              </Modal.Header>
              <Modal.Body>
                {feedback}
                <FormField label={t("sourceField")}>
                  <Input
                    ref={folder}
                    value={draft.source}
                    disabled={locked}
                    onChange={(event) =>
                      onChange({ source: event.target.value })
                    }
                    spellCheck={false}
                    autoCorrect="off"
                    autoCapitalize="none"
                    {...stylex.props(vocab.mono)}
                  />
                </FormField>
                <FormField label={t("baseField")}>
                  <Input
                    value={draft.base}
                    disabled={locked}
                    onChange={(event) => onChange({ base: event.target.value })}
                    spellCheck={false}
                    autoCorrect="off"
                    autoCapitalize="none"
                    {...stylex.props(vocab.mono)}
                  />
                </FormField>
                <FormField label={t("setupField")}>
                  <TextArea
                    value={draft.setup}
                    disabled={locked}
                    rows={2}
                    placeholder="npm ci"
                    onChange={(event) =>
                      onChange({ setup: event.target.value })
                    }
                    spellCheck={false}
                    autoCorrect="off"
                    autoCapitalize="none"
                    {...stylex.props(vocab.mono)}
                  />
                </FormField>
              </Modal.Body>
              <Modal.Footer>
                <Button variant="tertiary" onClick={onClose}>
                  {t("common.cancel")}
                </Button>
                <Button
                  type="submit"
                  variant="primary"
                  disabled={locked || incomplete}
                  isPending={creating}
                >
                  {t("createConfirm")}
                </Button>
              </Modal.Footer>
            </form>
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  );
}

export function ReleaseWorktree({
  t,
  name,
  releasing,
  locked,
  feedback,
  finalFocus,
  onConfirm,
  onClose,
}: {
  t: Translate;
  name: string;
  releasing: boolean;
  locked: boolean;
  feedback: ReactNode;
  finalFocus: FinalFocus;
  onConfirm(): void;
  onClose(): void;
}) {
  const cancel = useRef<HTMLButtonElement>(null);
  return (
    <AlertDialog open onOpenChange={(open) => !open && onClose()}>
      <AlertDialog.Backdrop
        isDismissable={!releasing}
        isKeyboardDismissDisabled={releasing}
      >
        <AlertDialog.Container
          size="sm"
          initialFocus={cancel}
          finalFocus={finalFocus}
        >
          <AlertDialog.Dialog>
            <AlertDialog.CloseTrigger
              aria-label={t("common.close")}
              disabled={releasing}
            />
            <AlertDialog.Header>
              <AlertDialog.Icon status="danger" />
              <AlertDialog.Heading>
                {t("releaseTitle", { name })}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>
                {t("releaseDescription")}
              </AlertDialog.Description>
              {feedback}
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={cancel}
                variant="tertiary"
                disabled={releasing}
                onClick={onClose}
              >
                {t("common.cancel")}
              </Button>
              <Button
                variant="danger"
                disabled={locked}
                isPending={releasing}
                onClick={onConfirm}
              >
                {t("release")}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}
