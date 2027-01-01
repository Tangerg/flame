import {
  CommandStatus,
  type Remedy,
  type Translate,
} from "@flame/component-sdk";
import type { FormDialogProps } from "@flame/ui";
import { refusalText } from "./refusals";
import type { CommandState } from "./useCommand";

export interface DialogProps {
  command: CommandState;
  remedy: Remedy;
  finalFocus: FormDialogProps["finalFocus"];
  onClose(): void;
  t: Translate;
}

/** What every form says and does while its command is on its way. */
export const running = ({
  command,
  remedy,
  finalFocus,
  onClose,
  t,
}: DialogProps) => ({
  open: true,
  feedback: (
    <CommandStatus
      command={command}
      explain={refusalText}
      remedy={remedy}
      t={t}
    />
  ),
  cancelLabel: t("common.cancel"),
  isPending: command.running,
  disabled: command.busy,
  finalFocus,
  onClose,
});
