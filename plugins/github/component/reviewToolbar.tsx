import type { RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  ChevronDown,
  Columns,
  Copy,
  Fold,
  Refresh,
  TextSearch,
  Trash,
  UnfoldVertical,
  WrapText,
} from "@flame/icons/react";
import {
  Button,
  Dropdown,
  findKeyLabel,
  Icon,
  Label,
  MoreMenu,
  RecordActions,
  RecordMeta,
  ReviewJump,
  SegmentedControl,
  setCodeWrap,
  ToggleButton,
  Tooltip,
  useCodeWrap,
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
  const wrapped = useCodeWrap();
  const reading = part === "changes" && files.length > 0;
  const foldable = files.filter(({ patch }) => patch !== undefined);
  const foldAll = (folded: boolean) =>
    place.setFolds(new Map(files.map(({ path }) => [path, folded])));
  const nameOf = (version: Version) =>
    t("version.name", { count: versions.indexOf(version) + 1 });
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
        <Dropdown>
          <Button
            variant="ghost"
            size="sm"
            isPending={isSwitching}
            aria-label={`${t("version.label")}: ${nameOf(selected)}`}
          >
            {nameOf(selected)}
            <Icon glyph={ChevronDown} size="sm" />
          </Button>
          <Dropdown.Popover placement="bottom end" offset={6}>
            <Dropdown.Menu
              aria-label={t("version.label")}
              selectionMode="single"
              selectedKeys={[selected.id]}
              onSelectionChange={([key]) => {
                if (key !== undefined) onVersion(String(key));
              }}
            >
              {versions.toReversed().map((version) => (
                <Dropdown.Item
                  key={version.id}
                  id={version.id}
                  textValue={nameOf(version)}
                >
                  <Label>{nameOf(version)}</Label>
                  <RecordMeta>{shortCommit(version.headSha)}</RecordMeta>
                  <Dropdown.ItemIndicator placement="end" />
                </Dropdown.Item>
              ))}
            </Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown>
      )}
      {reading && (
        <>
          <ReviewJump
            files={files}
            labels={{
              open: t("jump.open"),
              find: t("jump.find"),
              clear: t("common.clearSearch"),
              none: t("common.noMatches"),
            }}
            onJump={(path) => {
              reader.current?.focus();
              reader.current?.reveal(path);
            }}
          />
          <Tooltip>
            <ToggleButton
              aria-label={t("layout.split")}
              variant="ghost"
              size="sm"
              isIconOnly
              pressed={place.split}
              onPressedChange={place.setSplit}
            >
              <Icon glyph={Columns} size="md" />
            </ToggleButton>
            <Tooltip.Content>{t("layout.split")}</Tooltip.Content>
          </Tooltip>
        </>
      )}
      {selected && (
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
      )}
      {(reading || onCopyLink || onRemove) && (
        <MoreMenu label={t("more")}>
          {reading && (
            <MoreMenu.Item
              shortcut={findKeyLabel()}
              onAfterClose={() => reader.current?.find?.()}
              icon={TextSearch}
              label={t("find")}
            />
          )}
          {reading && (
            <Dropdown.Section
              selectionMode="multiple"
              selectedKeys={wrapped ? ["wrap"] : []}
              onSelectionChange={(keys) => setCodeWrap(keys.has("wrap"))}
            >
              <Dropdown.Item id="wrap" textValue={t("wrap")}>
                <Icon glyph={WrapText} size="md" />
                <Label>{t("wrap")}</Label>
                <Dropdown.ItemIndicator placement="end" />
              </Dropdown.Item>
            </Dropdown.Section>
          )}
          {reading && foldable.length > 1 && (
            <Dropdown.Section>
              <MoreMenu.Item
                disabled={foldable.every(({ collapsed }) => collapsed)}
                onClick={() => foldAll(true)}
                icon={Fold}
                label={t("files.fold")}
              />
              <MoreMenu.Item
                disabled={!foldable.some(({ collapsed }) => collapsed)}
                onClick={() => foldAll(false)}
                icon={UnfoldVertical}
                label={t("files.unfold")}
              />
            </Dropdown.Section>
          )}
          <Dropdown.Section>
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
          </Dropdown.Section>
        </MoreMenu>
      )}
    </RecordActions>
  );
}
