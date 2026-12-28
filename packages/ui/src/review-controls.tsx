import { Columns, Fold, UnfoldVertical } from "@flame/icons/react";
import type { ComponentProps, ReactNode } from "react";
import { CodeMenu } from "./code-menu";
import { Dropdown } from "./dropdown";
import { Icon } from "./font-scale";
import { MoreMenu } from "./more-menu";
import { ReviewJump } from "./review-jump";
import type { ReviewFile } from "./review";
import { ToggleButton } from "./toggle-button";
import { Tooltip } from "./tooltip";

export interface ReviewControlsProps {
  files: readonly ReviewFile[];
  labels: {
    jump: ComponentProps<typeof ReviewJump>["labels"];
    split: string;
    more: string;
    find: string;
    wrap: string;
    fold: string;
    unfold: string;
  };
  split: boolean;
  onSplitChange(split: boolean): void;
  onFoldsChange(folds: ReadonlyMap<string, boolean>): void;
  onJump(path: string): void;
  onFind(): void;
  actions?: ReactNode;
  menu?: ReactNode;
  menuPending?: boolean;
}

export function ReviewControls({
  files,
  labels,
  split,
  onSplitChange,
  onFoldsChange,
  onJump,
  onFind,
  actions,
  menu,
  menuPending,
}: ReviewControlsProps) {
  const reading = files.length > 0;
  const foldable = files.filter(({ patch }) => patch !== undefined);
  const foldAll = (folded: boolean) =>
    onFoldsChange(new Map(files.map(({ path }) => [path, folded])));
  return (
    <>
      {reading && (
        <>
          <ReviewJump files={files} labels={labels.jump} onJump={onJump} />
          <Tooltip>
            <ToggleButton
              aria-label={labels.split}
              variant="ghost"
              size="sm"
              isIconOnly
              pressed={split}
              onPressedChange={onSplitChange}
            >
              <Icon glyph={Columns} size="md" />
            </ToggleButton>
            <Tooltip.Content>{labels.split}</Tooltip.Content>
          </Tooltip>
        </>
      )}
      {actions}
      {(reading || menu) && (
        <CodeMenu
          label={labels.more}
          isPending={menuPending}
          find={reading ? { label: labels.find, onFind } : undefined}
          wrapLabel={reading ? labels.wrap : undefined}
        >
          {foldable.length > 1 && (
            <Dropdown.Section>
              <MoreMenu.Item
                icon={Fold}
                label={labels.fold}
                disabled={foldable.every(({ collapsed }) => collapsed)}
                onClick={() => foldAll(true)}
              />
              <MoreMenu.Item
                icon={UnfoldVertical}
                label={labels.unfold}
                disabled={!foldable.some(({ collapsed }) => collapsed)}
                onClick={() => foldAll(false)}
              />
            </Dropdown.Section>
          )}
          {menu && <Dropdown.Section>{menu}</Dropdown.Section>}
        </CodeMenu>
      )}
    </>
  );
}
