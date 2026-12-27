import { type ReactElement } from "react";
import { useAgent } from "@/features/agent/public/agent";
import { type SessionFolder, type SessionPlace } from "@/features/agent/public/session";
import { useComposer } from "@/features/composer/public/composer";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { useWorkingDirectory } from "@/features/navigation/public/workingDirectory";
import { useWorkspaceFolders } from "@/features/workspace/public/queries";
import { useT } from "@/lib/i18n/index";
import { PathLabel } from "@/ui/atoms/path-label";
import { PlaceMenu, type MenuPlacement } from "./PlaceMenu";

/** Chooses the folder a draft will work in. With no known folder the trigger asks for one. */
export function FolderPicker({
  place,
  placement,
  children,
}: {
  place: SessionPlace;
  placement: MenuPlacement;
  children: (menu: boolean, props: { title?: string; onClick?: () => void }) => ReactElement;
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
  if (usable?.length === 0) return children(false, { title, onClick: add });
  return (
    <PlaceMenu
      label={t("composer.folder.choose")}
      icon="folder"
      placement={placement}
      trigger={children(true, { title })}
      options={usable?.map(({ id, name, path }) => ({
        id,
        name,
        label: <PathLabel suffix={name} />,
        title: path,
      }))}
      selected={folder?.workspaceId}
      onSelect={(id) => {
        const next = usable?.find((candidate) => candidate.id === id);
        if (next?.path) moveTo({ workspaceId: id, path: next.path, kind: next.kind });
      }}
      action={{
        icon: "plus",
        label: t("composer.folder.add"),
        asks: true,
        disabled: !available,
        run: add,
      }}
    />
  );
}
