import * as stylex from "@stylexjs/stylex";
import { useRef, useState, type ReactNode } from "react";
import {
  Dropdown,
  findKeyLabel,
  Label,
  SegmentedControl,
  setCodeWrap,
  Toolbar,
  Tooltip,
  useClampedText,
  useCodeWrap,
  useCopy,
} from "@flame/ui";
import { type } from "@flame/ui/tokens.stylex";
import { type WorkspaceFileMode } from "@/features/workspace/application/navigationState";
import { GoToLine } from "@/features/workspace/ui/files/GoToLine";
import { type LineRange } from "@/lib/highlight/PierreReader";
import { useT } from "@/lib/i18n/index";
import { compactFilePathOverflows, FilePath } from "@/ui/atoms/file-path";
import { Icon } from "@/ui/index";

const styles = stylex.create({
  // The path gives way first, so the actions stay beside it at any length.
  path: { flex: "1 1 0", width: 0, minWidth: 0 },
});

function ShownPath({ path }: { path: string }) {
  const label = useRef<HTMLSpanElement>(null);
  const clipped = useClampedText(label, path, undefined, compactFilePathOverflows);
  return (
    <Tooltip disabled={!clipped}>
      <div
        dir="ltr"
        role={clipped ? "group" : undefined}
        aria-label={clipped ? path : undefined}
        tabIndex={clipped ? 0 : undefined}
        {...stylex.props(styles.path, type.uiSm)}
      >
        <FilePath ref={label} path={path} />
      </div>
      <Tooltip.Content placement="bottom start">
        <bdi dir="ltr">{path}</bdi>
      </Tooltip.Content>
    </Tooltip>
  );
}

export function FileToolbar({
  path,
  copiedPath,
  navigation,
  mode,
  renderer,
  text,
  onOpen,
  onReveal,
  onReturnFocus,
}: {
  path: string;
  copiedPath: string;
  navigation: ReactNode;
  /** A file with one way to read it has nothing to switch. */
  mode?: { value: WorkspaceFileMode; onChange(mode: WorkspaceFileMode): void };
  renderer: ReactNode;
  /** What can be done with the lines of the file. */
  text?: { lines: LineRange; onFind(): void; onGoToLine(line: number): void };
  onOpen?: () => void;
  onReveal?: () => void;
  onReturnFocus(): void;
}) {
  const t = useT();
  const wrapped = useCodeWrap();
  const copy = useCopy(copiedPath, t("file.copyPath"));
  const menu = useRef<HTMLButtonElement>(null);
  const [goingToLine, setGoingToLine] = useState(false);
  return (
    <Toolbar
      label={path}
      actions={
        <>
          {mode && (
            <SegmentedControl
              size="sm"
              aria-label={t("file.mode")}
              value={mode.value}
              onValueChange={mode.onChange}
            >
              <SegmentedControl.Item value="rendered">
                {t("file.mode.rendered")}
              </SegmentedControl.Item>
              <SegmentedControl.Item value="source">{t("file.mode.source")}</SegmentedControl.Item>
            </SegmentedControl>
          )}
          {renderer}
          <Dropdown>
            <Tooltip.Button
              ref={menu}
              aria-label={t("common.more")}
              variant="ghost"
              size="sm"
              isIconOnly
            >
              <Icon name="more" />
            </Tooltip.Button>
            <Dropdown.Popover placement="bottom end" offset={6}>
              <Dropdown.Menu aria-label={t("common.more")}>
                {text && (
                  <>
                    <Dropdown.Section>
                      <Dropdown.Item shortcut={findKeyLabel()} onAfterClose={text.onFind}>
                        <Icon name="text-search" />
                        <Label>{t("find.label")}</Label>
                      </Dropdown.Item>
                      <Dropdown.Item onAfterClose={() => setGoingToLine(true)}>
                        <Icon name="list-ordered" />
                        <Label>{t("file.goToLine")}</Label>
                      </Dropdown.Item>
                    </Dropdown.Section>
                    <Dropdown.Section
                      selectionMode="multiple"
                      selectedKeys={wrapped ? ["wrap"] : []}
                      onSelectionChange={(keys) => setCodeWrap(keys.has("wrap"))}
                    >
                      <Dropdown.Item id="wrap" textValue={t("file.wrap")}>
                        <Icon name="wrap-text" />
                        <Label>{t("file.wrap")}</Label>
                        <Dropdown.ItemIndicator placement="end" />
                      </Dropdown.Item>
                    </Dropdown.Section>
                  </>
                )}
                <Dropdown.Section>
                  <Dropdown.Item onClick={() => void copy()}>
                    <Icon name="copy" />
                    <Label>{t("file.copyPath")}</Label>
                  </Dropdown.Item>
                  {onReveal && (
                    <Dropdown.Item onClick={onReveal}>
                      <Icon name="folder-open" />
                      <Label>{t("file.reveal")}</Label>
                    </Dropdown.Item>
                  )}
                  {onOpen && (
                    <Dropdown.Item onClick={onOpen}>
                      <Icon name="open" />
                      <Label>{t("file.openElsewhere")}</Label>
                    </Dropdown.Item>
                  )}
                </Dropdown.Section>
              </Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
          {text && (
            <GoToLine
              open={goingToLine}
              onOpenChange={setGoingToLine}
              anchor={menu}
              lines={text.lines}
              onGo={text.onGoToLine}
              onClosed={onReturnFocus}
            />
          )}
        </>
      }
    >
      {navigation}
      <ShownPath path={path} />
    </Toolbar>
  );
}
