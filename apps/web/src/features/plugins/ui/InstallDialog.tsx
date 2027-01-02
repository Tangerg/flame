import { useState } from "react";
import { Checkbox, FormDialog, Notice, type FormDialogProps } from "@flame/ui";
import type { InstalledPackage } from "@/features/plugins/application/packages";
import type { PackageChoice } from "@/features/plugins/application/packageSource";
import type { CommandState } from "@/features/plugins/application/trackedCommands";
import { REQUIRE_ISOLATION_FIELD, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useT } from "@/lib/i18n/index";
import { CommandNotice } from "./CommandNotice";
import { PackageSourceField } from "./PackageSourceField";

export function InstallDialog({
  installed,
  command,
  initialFocus,
  finalFocus,
  onEdit,
  onInstall,
  onClose,
}: {
  installed: readonly InstalledPackage[];
  command: CommandState | undefined;
  initialFocus?: FormDialogProps["initialFocus"];
  finalFocus: FormDialogProps["finalFocus"];
  /** Something else is about to be installed. */
  onEdit(): void;
  onInstall(choice: PackageChoice, isolated: boolean): void;
  onClose(): void;
}) {
  const t = useT();
  const [choice, setChoice] = useState<PackageChoice>();
  const [isolated, setIsolated] = useState(false);
  const { ref: isolationRef, label: isolationLabel } = useSettingsField(REQUIRE_ISOLATION_FIELD);
  const isRunning = command?.phase === "running";
  const isHeld = isRunning || command?.phase === "unanswered";
  return (
    <FormDialog
      open
      title={t("plugins.install")}
      description={t("plugins.install.trust")}
      feedback={
        // It goes on without the dialog, and then says so among the notifications.
        isRunning ? <Notice>{t("plugins.installing")}</Notice> : <CommandNotice command={command} />
      }
      submitLabel={t("plugins.install.submit")}
      cancelLabel={t(isHeld ? "common.close" : "common.cancel")}
      disabled={isHeld || !choice}
      initialFocus={initialFocus}
      finalFocus={finalFocus}
      onSubmit={() => choice && onInstall(choice, isolated)}
      onClose={onClose}
    >
      <PackageSourceField
        value={choice}
        disabled={isHeld}
        offers={({ name }) => !installed.some(({ selected }) => selected.name === name)}
        onValueChange={(next) => {
          setChoice(next);
          onEdit();
        }}
      />
      <Checkbox
        ref={isolationRef}
        checked={isolated}
        disabled={isHeld}
        onCheckedChange={(next) => {
          setIsolated(next);
          onEdit();
        }}
      >
        {isolationLabel}
      </Checkbox>
    </FormDialog>
  );
}
