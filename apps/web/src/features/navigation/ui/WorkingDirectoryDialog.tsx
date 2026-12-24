import { useRef } from "react";
import * as stylex from "@stylexjs/stylex";
import { isLoopbackEndpoint } from "@flame/runtime-client";
import { FolderOpen } from "@flame/icons/react";
import {
  Button,
  DialogPresence,
  FormDialog,
  FormField,
  Icon,
  Input,
  Notice,
  vocab,
} from "@flame/ui";
import { RuntimeLocation } from "@/features/connection/public/runtimeLocation";
import { type DirectorySelection } from "@/features/navigation/application/workingDirectoryPicker";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useT } from "@/lib/i18n/index";
import { describeRpcError } from "@/lib/rpcErrors";

export function WorkingDirectoryDialog() {
  const selection = useWorkingDirectory().useSelection();
  return <DialogPresence>{selection && <FolderDialog selection={selection} />}</DialogPresence>;
}

function FolderDialog({
  selection: { request, endpoint, canBrowse, path, busy, error },
}: {
  selection: DirectorySelection;
}) {
  const t = useT();
  const directory = useWorkingDirectory();
  const browse = useRef<HTMLButtonElement>(null);
  // A path only needs a computer's name when it is on another one.
  const elsewhere = !canBrowse && !isLoopbackEndpoint(endpoint);
  return (
    <FormDialog
      open
      title={t("session.directory.title")}
      description={elsewhere && <RuntimeLocation endpoint={endpoint} onThisComputer={false} />}
      feedback={
        error &&
        error.kind !== "folder" && (
          <Notice status="danger">
            {error.kind === "request"
              ? (describeRpcError(error.cause) ?? t("runtime.connection.unavailable"))
              : t("session.error.chooseWorkingDirectory")}
          </Notice>
        )
      }
      submitLabel={request.confirmLabel}
      cancelLabel={t("common.cancel")}
      isPending={busy}
      disabled={!path.trim()}
      initialFocus={canBrowse && !path ? browse : undefined}
      onSubmit={directory.confirm}
      onClose={directory.cancel}
    >
      <FormField
        label={t("session.directory.path")}
        error={error?.kind === "folder" && t("rpcError.workspace_unavailable")}
        action={
          canBrowse && (
            <Button ref={browse} variant="tertiary" disabled={busy} onClick={directory.browse}>
              <Icon glyph={FolderOpen} size="sm" />
              {t("session.directory.browse")}
            </Button>
          )
        }
      >
        <Input
          value={path}
          disabled={busy}
          onChange={(event) => directory.edit(event.target.value)}
          autoComplete="off"
          spellCheck={false}
          autoCorrect="off"
          autoCapitalize="none"
          {...stylex.props(vocab.mono)}
        />
      </FormField>
    </FormDialog>
  );
}
