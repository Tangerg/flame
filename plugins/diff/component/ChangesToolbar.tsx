import type { Translate } from "@flame/component-sdk";
import { Copy, Refresh, Terminal } from "@flame/icons/react";
import type { ComparisonMode } from "@flame/runtime-client/wire";
import {
  ChoiceMenu,
  DiffStat,
  MoreMenu,
  ReviewControls,
  Toolbar,
  useCopy,
  type ReviewFile,
} from "@flame/ui";
import type { VisualDiff } from "./visualDiff";

const MODES: readonly ComparisonMode[] = ["all", "staged", "unstaged", "base"];

// A total is stated only when every text file reports that count.
function total(
  files: VisualDiff["files"],
  count: "addedLines" | "deletedLines",
): number | undefined {
  return files.reduce<number | undefined>(
    (sum, file) =>
      file.binary
        ? sum
        : sum === undefined || file[count] === undefined
          ? undefined
          : sum + file[count],
    0,
  );
}

export function ChangesToolbar({
  t,
  mode,
  onMode,
  accepted,
  files,
  onJump,
  onFind,
  split,
  onSplit,
  refreshing,
  onRefresh,
  onFoldsChange,
  openTerminal,
}: {
  t: Translate;
  mode: ComparisonMode;
  onMode(mode: ComparisonMode): void;
  /** The comparison that was chosen, once it has been read. */
  accepted: VisualDiff | undefined;
  /** The files on the page, which stay there while another comparison is read. */
  files: readonly ReviewFile[];
  onJump(path: string): void;
  onFind(): void;
  split: boolean;
  onSplit(split: boolean): void;
  refreshing: boolean;
  onRefresh(): void;
  onFoldsChange(folds: ReadonlyMap<string, boolean>): void;
  openTerminal?: () => void;
}) {
  const copyPatch = useCopy(accepted?.patch ?? "", t("patch.copy"));
  const reading = files.length > 0;
  const added = accepted && total(accepted.files, "addedLines");
  const removed = accepted && total(accepted.files, "deletedLines");
  return (
    <Toolbar
      label={t("panel.title")}
      actions={
        <ReviewControls
          files={files}
          labels={{
            jump: {
              open: t("jump.open"),
              find: t("jump.find"),
              clear: t("jump.clear"),
              none: t("jump.none"),
            },
            split: t("layout.split"),
            more: t("more"),
            find: t("find"),
            wrap: t("wrap"),
            fold: t("files.fold"),
            unfold: t("files.unfold"),
          }}
          onJump={onJump}
          onFind={onFind}
          split={split}
          onSplitChange={onSplit}
          onFoldsChange={onFoldsChange}
          menuPending={refreshing}
          menu={
            <>
              {accepted?.patch && (
                <MoreMenu.Item
                  icon={Copy}
                  label={t(
                    accepted.patches.size < accepted.files.length
                      ? "patch.copyText"
                      : "patch.copy",
                  )}
                  onClick={() => void copyPatch()}
                />
              )}
              {openTerminal && (
                <MoreMenu.Item
                  icon={Terminal}
                  label={t("terminal.open")}
                  onClick={openTerminal}
                />
              )}
              <MoreMenu.Item
                icon={Refresh}
                label={t("common.refresh")}
                onClick={onRefresh}
              />
            </>
          }
        />
      }
    >
      <ChoiceMenu
        label={t("mode.label")}
        value={mode}
        onValueChange={onMode}
        options={MODES.map((value) => ({ value, label: t(`mode.${value}`) }))}
      />
      {reading && (added || removed) ? (
        <DiffStat added={added} removed={removed} />
      ) : null}
    </Toolbar>
  );
}
