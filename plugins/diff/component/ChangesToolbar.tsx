import { type ReactNode } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  ChevronDown,
  Columns,
  Copy,
  Ellipsis,
  Fold,
  Refresh,
  Terminal,
  TextSearch,
  UnfoldVertical,
  WrapText,
} from "@flame/icons/react";
import type { ComparisonMode } from "@flame/runtime-client/wire";
import {
  Button,
  DiffStat,
  Dropdown,
  findKeyLabel,
  Icon,
  Label,
  ReviewJump,
  setCodeWrap,
  ToggleButton,
  Toolbar,
  Tooltip,
  useCodeWrap,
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
  onFoldAll,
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
  onFoldAll(folded: boolean): void;
  openTerminal?: () => void;
}) {
  const wrapped = useCodeWrap();
  const copyPatch = useCopy(accepted?.patch ?? "", t("patch.copy"));
  const reading = files.length > 0;
  const added = accepted && total(accepted.files, "addedLines");
  const removed = accepted && total(accepted.files, "deletedLines");
  const foldable = files.filter(({ patch }) => patch !== undefined);
  const command = (glyph: typeof Copy, label: ReactNode) => (
    <>
      <Icon glyph={glyph} size="md" />
      <Label>{label}</Label>
    </>
  );
  return (
    <Toolbar
      label={t("panel.title")}
      actions={
        <>
          {reading && (
            <>
              <ReviewJump
                files={files}
                labels={{
                  open: t("jump.open"),
                  find: t("jump.find"),
                  clear: t("jump.clear"),
                  none: t("jump.none"),
                }}
                onJump={onJump}
              />
              <Tooltip>
                <ToggleButton
                  aria-label={t("layout.split")}
                  variant="ghost"
                  size="sm"
                  isIconOnly
                  pressed={split}
                  onPressedChange={onSplit}
                >
                  <Icon glyph={Columns} size="md" />
                </ToggleButton>
                <Tooltip.Content>{t("layout.split")}</Tooltip.Content>
              </Tooltip>
            </>
          )}
          <Dropdown>
            <Tooltip.Button
              aria-label={t("more")}
              variant="ghost"
              size="sm"
              isIconOnly
              isPending={refreshing}
            >
              <Icon glyph={Ellipsis} />
            </Tooltip.Button>
            <Dropdown.Popover placement="bottom end" offset={6}>
              <Dropdown.Menu aria-label={t("more")}>
                {reading && (
                  <Dropdown.Item
                    shortcut={findKeyLabel()}
                    onAfterClose={onFind}
                  >
                    {command(TextSearch, t("find"))}
                  </Dropdown.Item>
                )}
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
                {foldable.length > 1 && (
                  <Dropdown.Section>
                    <Dropdown.Item
                      disabled={foldable.every(({ collapsed }) => collapsed)}
                      onClick={() => onFoldAll(true)}
                    >
                      {command(Fold, t("files.fold"))}
                    </Dropdown.Item>
                    <Dropdown.Item
                      disabled={!foldable.some(({ collapsed }) => collapsed)}
                      onClick={() => onFoldAll(false)}
                    >
                      {command(UnfoldVertical, t("files.unfold"))}
                    </Dropdown.Item>
                  </Dropdown.Section>
                )}
                <Dropdown.Section>
                  {accepted?.patch && (
                    <Dropdown.Item onClick={() => void copyPatch()}>
                      {command(
                        Copy,
                        t(
                          accepted.patches.size < accepted.files.length
                            ? "patch.copyText"
                            : "patch.copy",
                        ),
                      )}
                    </Dropdown.Item>
                  )}
                  {openTerminal && (
                    <Dropdown.Item onClick={openTerminal}>
                      {command(Terminal, t("terminal.open"))}
                    </Dropdown.Item>
                  )}
                  <Dropdown.Item onClick={onRefresh}>
                    {command(Refresh, t("common.refresh"))}
                  </Dropdown.Item>
                </Dropdown.Section>
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
        </>
      }
    >
      <Dropdown>
        <Button
          variant="ghost"
          size="sm"
          aria-label={`${t("mode.label")}: ${t(`mode.${mode}`)}`}
        >
          {t(`mode.${mode}`)}
          <Icon glyph={ChevronDown} size="sm" />
        </Button>
        <Dropdown.Popover placement="bottom start" offset={6}>
          <Dropdown.Menu
            aria-label={t("mode.label")}
            selectionMode="single"
            selectedKeys={[mode]}
            onSelectionChange={([key]) => {
              const next = MODES.find((value) => value === key);
              if (next) onMode(next);
            }}
          >
            {MODES.map((value) => (
              <Dropdown.Item key={value} id={value}>
                {t(`mode.${value}`)}
                <Dropdown.ItemIndicator placement="end" />
              </Dropdown.Item>
            ))}
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
      {reading && (added || removed) ? (
        <DiffStat added={added} removed={removed} />
      ) : null}
    </Toolbar>
  );
}
