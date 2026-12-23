import { useState } from "react";
import { isLoopbackEndpoint } from "@flame/runtime-client";
import { RuntimeLocation } from "@/features/connection/public/runtimeLocation";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useT } from "@/lib/i18n/index";
import { describeRpcError } from "@/lib/rpcErrors";
import { InputDialog } from "@/ui/index";

export function WorkingDirectoryDialog() {
  const t = useT();
  const directory = useWorkingDirectory();
  const selection = directory.useSelection();
  // The last answer stays on the dialog while it leaves.
  const [shown, setShown] = useState(selection);
  if (selection && selection !== shown) setShown(selection);
  if (!shown) return null;
  const { request, endpoint, canBrowse, path, busy, error } = shown;
  // A path only needs a computer's name when it is on another one.
  const elsewhere = !canBrowse && !isLoopbackEndpoint(endpoint);
  return (
    <InputDialog
      open={selection !== null}
      title={t("session.directory.title")}
      description={elsewhere && <RuntimeLocation endpoint={endpoint} onThisComputer={false} />}
      label={t("session.directory.path")}
      kind="path"
      value={path}
      busy={busy}
      dismissible={!busy}
      error={
        error?.kind === "browser"
          ? t("session.error.chooseWorkingDirectory")
          : error?.kind === "request"
            ? (describeRpcError(error.cause) ?? t("runtime.connection.unavailable"))
            : undefined
      }
      fieldError={error?.kind === "folder" ? t("rpcError.workspace_unavailable") : undefined}
      onChange={directory.edit}
      onConfirm={directory.confirm}
      onClose={directory.cancel}
      onOpenChangeComplete={(open) => {
        if (!open) setShown(null);
      }}
      confirmLabel={request.confirmLabel}
      cancelLabel={t("common.cancel")}
      browse={
        canBrowse ? { label: t("session.directory.browse"), run: directory.browse } : undefined
      }
    />
  );
}
