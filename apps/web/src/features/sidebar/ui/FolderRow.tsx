import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { Icon } from "@/ui/index";
import { FolderName, NavRow, type NavRowProps } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import type { WorkFolder, WorkSignal } from "@/features/navigation/public/workIndex";
import { color } from "@flame/ui/tokens.stylex";
import { WorkMark } from "./WorkMark";

const styles = stylex.create({
  missing: { color: color.warningSoftForeground },
});

export function FolderRow({
  folder,
  active,
  open,
  signal,
  onToggle,
  onNewSession,
}: {
  folder: WorkFolder;
  active: NavRowProps["active"];
  open: boolean;
  signal: WorkSignal | undefined;
  onToggle: () => void;
  onNewSession: () => void;
}) {
  const t = useT();
  const showPath = !!folder.path && folder.name !== folder.path;
  return (
    <NavRow
      icon={iconGlyph(open ? "folder-open" : "folder")}
      active={active}
      expanded={open}
      onClick={onToggle}
      preview={showPath ? { facts: [{ value: folder.path, dir: "ltr" }] } : undefined}
      aria-label={folder.cwdMissing ? `${folder.name} — ${t("folder.row.missing")}` : undefined}
      trailing={
        folder.cwdMissing ? (
          <Icon name="alert" size="sm" {...stylex.props(styles.missing)} />
        ) : (
          signal && <WorkMark signal={signal} />
        )
      }
      action={
        !folder.cwdMissing && {
          label: t("workIndex.row.newSession", { name: folder.name }),
          icon: iconGlyph("compose"),
          onClick: onNewSession,
        }
      }
    >
      <FolderName suffix={folder.name} />
    </NavRow>
  );
}
