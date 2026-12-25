import type { ReactNode, RefObject } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  ChevronDown,
  Columns,
  Copy,
  Ellipsis,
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

const command = (glyph: typeof Copy, label: ReactNode) => (
  <>
    <Icon glyph={glyph} size="md" />
    <Label>{label}</Label>
  </>
);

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
        <Dropdown>
          <Tooltip.Button
            aria-label={t("more")}
            variant="ghost"
            size="sm"
            isIconOnly
          >
            <Icon glyph={Ellipsis} />
          </Tooltip.Button>
          <Dropdown.Popover placement="bottom end" offset={6}>
            <Dropdown.Menu aria-label={t("more")}>
              {reading && (
                <Dropdown.Item
                  shortcut={findKeyLabel()}
                  onAfterClose={() => reader.current?.find?.()}
                >
                  {command(TextSearch, t("find"))}
                </Dropdown.Item>
              )}
              {reading && (
                <Dropdown.Section
                  selectionMode="multiple"
                  selectedKeys={wrapped ? ["wrap"] : []}
                  onSelectionChange={(keys) => setCodeWrap(keys.has("wrap"))}
                >
                  <Dropdown.Item id="wrap" textValue={t("wrap")}>
                    {command(WrapText, t("wrap"))}
                    <Dropdown.ItemIndicator placement="end" />
                  </Dropdown.Item>
                </Dropdown.Section>
              )}
              {reading && foldable.length > 1 && (
                <Dropdown.Section>
                  <Dropdown.Item
                    disabled={foldable.every(({ collapsed }) => collapsed)}
                    onClick={() => foldAll(true)}
                  >
                    {command(Fold, t("files.fold"))}
                  </Dropdown.Item>
                  <Dropdown.Item
                    disabled={!foldable.some(({ collapsed }) => collapsed)}
                    onClick={() => foldAll(false)}
                  >
                    {command(UnfoldVertical, t("files.unfold"))}
                  </Dropdown.Item>
                </Dropdown.Section>
              )}
              <Dropdown.Section>
                {onCopyLink && (
                  <Dropdown.Item onClick={onCopyLink}>
                    {command(Copy, t("link.copy"))}
                  </Dropdown.Item>
                )}
                {onRemove && (
                  <Dropdown.Item onClick={onRemove}>
                    {command(Trash, t("remove"))}
                  </Dropdown.Item>
                )}
              </Dropdown.Section>
            </Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown>
      )}
    </RecordActions>
  );
}
