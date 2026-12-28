import { type ReactElement } from "react";
import { Folder, Plus } from "@flame/icons/react";
import { ChoiceMenu, type OverlayPlacement } from "@flame/ui";
import { useAgent } from "@/features/agent/public/agent";
import { type SessionFolder, type SessionPlace } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";
import { useT } from "@/lib/i18n/index";
import { PathLabel } from "@/ui/atoms/path-label";

/** Chooses the folder a draft will work in. With no known folder the trigger asks for one. */
export function FolderPicker({
  place,
  placement,
  children,
}: {
  place: SessionPlace;
  placement: OverlayPlacement;
  children: (props: {
    title?: string;
    "aria-haspopup": "menu" | "dialog";
    onClick?: () => void;
  }) => ReactElement;
}) {
  const t = useT();
  const agent = useAgent();
  const composer = useComposer();
  const directory = useWorkingDirectory();
  const available = useRuntimeCommandsAvailable();
  const folders = useWorkspaceFolders();
  const { folder, projectId } = place;
  const usable = folders.data?.filter(({ cwdMissing }) => !cwdMissing);

  const moveTo = (next: SessionFolder) => agent.startDraft({ place: { folder: next, projectId } });
  const add = () =>
    directory.choose({
      confirmLabel: t("session.directory.use"),
      chosen: (next) => {
        moveTo(next);
        composer.focus();
      },
    });

  const title = folder?.path;
  if (usable?.length === 0) return children({ title, "aria-haspopup": "dialog", onClick: add });
  return (
    <ChoiceMenu
      label={t("composer.folder.choose")}
      icon={Folder}
      placement={placement}
      trigger={children({ title, "aria-haspopup": "menu" })}
      loadingLabel={usable ? undefined : t("common.loading")}
      options={
        usable?.map(({ id, name, path }) => ({
          value: id,
          label: name,
          content: <PathLabel suffix={name} />,
          title: path,
        })) ?? []
      }
      value={folder?.workspaceId}
      onValueChange={(id) => {
        const next = usable?.find((candidate) => candidate.id === id);
        if (next?.path) moveTo({ workspaceId: id, path: next.path, kind: next.kind });
      }}
      onAfterClose={() => composer.focus()}
      action={{
        icon: Plus,
        label: t("composer.folder.add"),
        disabled: !available,
        onOpen: add,
      }}
    />
  );
}
