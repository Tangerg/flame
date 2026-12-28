import * as stylex from "@stylexjs/stylex";
import { Copy, ExternalLink, FolderOpen } from "@flame/icons/react";
import { useRef, type ReactNode } from "react";
import {
  CodeMenu,
  Dropdown,
  MoreMenu,
  SegmentedControl,
  Toolbar,
  Tooltip,
  useClampedText,
  useCopy,
} from "@flame/ui";
import { type } from "@flame/ui/tokens.stylex";
import { type WorkspaceFileMode } from "@/features/workspace/application/navigationState";
import { type LineRange } from "@/lib/highlight/PierreReader";
import { useT } from "@/lib/i18n/index";
import { compactFilePathOverflows, FilePath } from "@/ui/atoms/file-path";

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
  const copy = useCopy(copiedPath, t("file.copyPath"));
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
          <CodeMenu
            label={t("common.more")}
            find={text && { label: t("find.label"), onFind: text.onFind }}
            line={
              text && {
                label: t("file.goToLine"),
                ...text.lines,
                onGo: text.onGoToLine,
                onReturnFocus,
              }
            }
            wrapLabel={text && t("file.wrap")}
          >
            <Dropdown.Section>
              <MoreMenu.Item icon={Copy} label={t("file.copyPath")} onClick={() => void copy()} />
              {onReveal && (
                <MoreMenu.Item icon={FolderOpen} label={t("file.reveal")} onClick={onReveal} />
              )}
              {onOpen && (
                <MoreMenu.Item
                  icon={ExternalLink}
                  label={t("file.openElsewhere")}
                  onClick={onOpen}
                />
              )}
            </Dropdown.Section>
          </CodeMenu>
        </>
      }
    >
      {navigation}
      <ShownPath path={path} />
    </Toolbar>
  );
}
