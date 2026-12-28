import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { useId } from "react";
import { Icon } from "@/ui/index";
import { PathLabel } from "@/ui/atoms/path-label";
import { NavRow } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { type WorkFolder, type WorkSignal } from "@/features/navigation/public/workIndex";
import { color } from "@flame/ui/tokens.stylex";
import { WorkMark } from "./WorkMark";
const styles = stylex.create({
  path: { whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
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
  active: boolean;
  open: boolean;
  signal: WorkSignal | undefined;
  onToggle: () => void;
  onNewSession: () => void;
}) {
  const t = useT();
  const pathId = useId();
  const showPath = !!folder.path && folder.name !== folder.path;
  return (
    <NavRow
      icon={iconGlyph(open ? "folder-open" : "folder")}
      active={active}
      expanded={open}
      onClick={onToggle}
      preview={
        showPath ? (
          <span dir="ltr" {...stylex.props(styles.path)}>
            {folder.path}
          </span>
        ) : undefined
      }
      aria-describedby={showPath ? pathId : undefined}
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
      <PathLabel suffix={folder.name} />
      {showPath && (
        <span id={pathId} dir="ltr" hidden>
          {folder.path}
        </span>
      )}
    </NavRow>
  );
}
