import type { RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import { Copy, Refresh, Trash } from "@flame/icons/react";
import {
  ChoiceMenu,
  Icon,
  MoreMenu,
  RecordActions,
  ReviewControls,
  SegmentedControl,
  Tooltip,
  type ReviewFile,
  type ReviewReader,
} from "@flame/ui";
import type { ReadingPlace } from "./changes";
import type { Version } from "./operations";
import { shortCommit } from "./references";

export const PARTS = ["overview", "changes"] as const;
export type Part = (typeof PARTS)[number];

export function ReviewToolbar({
  part,
  onPart,
  files,
  place,
  reader,
  versions,
  selected,
  onVersion,
  isSwitching,
  refresh,
  onCopyLink,
  onRemove,
  t,
}: {
  part: Part;
  onPart(part: Part): void;
  /** The files on the page. */
  files: readonly ReviewFile[];
  place: ReadingPlace;
  reader: RefObject<ReviewReader | null>;
  versions: readonly Version[];
  selected: Version | undefined;
  onVersion(id: string): void;
  /** Another version was chosen and is being read. */
  isSwitching: boolean;
  refresh: { onClick(): void; isPending: boolean; disabled: boolean };
  onCopyLink?(): void;
  onRemove?(): void;
  t: Translate;
}) {
  return (
    <RecordActions>
      {selected && (
        <SegmentedControl
          size="sm"
          aria-label={t("part.label")}
          value={part}
          onValueChange={onPart}
        >
          {PARTS.map((value) => (
            <SegmentedControl.Item key={value} value={value}>
              {t(`part.${value}`)}
            </SegmentedControl.Item>
          ))}
        </SegmentedControl>
      )}
      {selected && versions.length > 1 && (
        <ChoiceMenu
          label={t("version.label")}
          placement="bottom end"
          value={selected.id}
          onValueChange={onVersion}
          isPending={isSwitching}
          options={versions.toReversed().map((version, index) => ({
            value: version.id,
            label: t("version.name", { count: versions.length - index }),
            detail: shortCommit(version.headSha),
          }))}
        />
      )}
      <ReviewControls
        files={part === "changes" ? files : []}
        labels={{
          jump: {
            open: t("jump.open"),
            find: t("jump.find"),
            clear: t("common.clearSearch"),
            none: t("common.noMatches"),
          },
          split: t("layout.split"),
          more: t("more"),
          find: t("find"),
          wrap: t("wrap"),
          fold: t("files.fold"),
          unfold: t("files.unfold"),
        }}
        onJump={(path) => {
          reader.current?.focus();
          reader.current?.reveal(path);
        }}
        onFind={() => reader.current?.find?.()}
        split={place.split}
        onSplitChange={place.setSplit}
        onFoldsChange={place.setFolds}
        actions={
          selected && (
            <Tooltip.Button
              aria-label={t("refresh")}
              variant="ghost"
              size="sm"
              isIconOnly
              focusableWhenDisabled
              {...refresh}
            >
              <Icon glyph={Refresh} />
            </Tooltip.Button>
          )
        }
        menu={
          (onCopyLink || onRemove) && (
            <>
              {onCopyLink && (
                <MoreMenu.Item
                  onClick={onCopyLink}
                  icon={Copy}
                  label={t("link.copy")}
                />
              )}
              {onRemove && (
                <MoreMenu.Item
                  onClick={onRemove}
                  icon={Trash}
                  label={t("remove")}
                />
              )}
            </>
          )
        }
      />
    </RecordActions>
  );
}
