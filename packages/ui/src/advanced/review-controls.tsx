import { Fold, UnfoldVertical } from "@flame/icons/react";
import type { ComponentProps, ReactNode } from "react";
import { CodeMenu } from "./code-menu";
import { Dropdown } from "../basic/dropdown";
import { DiffLayoutButton } from "./diff-layout";
import { MoreMenu } from "./more-menu";
import { ReviewJump } from "./review-jump";
import type { ReviewFile } from "./review";
import type { ReviewView } from "./review-view";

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
  view: ReviewView;
  actions?: ReactNode;
  menu?: ReactNode;
  menuPending?: boolean;
}

export function ReviewControls({
  files,
  labels,
  view,
  actions,
  menu,
  menuPending,
}: ReviewControlsProps) {
  const reading = files.length > 0;
  const foldable = files.filter(({ patch }) => patch !== undefined);
  return (
    <>
      {reading && (
        <>
          <ReviewJump
            files={files}
            labels={labels.jump}
            onJump={(path) => {
              view.reader.current?.focus();
              view.reader.current?.reveal(path);
            }}
          />
          <DiffLayoutButton
            label={labels.split}
            canSplit={view.canSplit}
            split={view.split}
            onChange={view.setSplit}
          />
        </>
      )}
      {actions}
      {(reading || menu) && (
        <CodeMenu
          label={labels.more}
          isPending={menuPending}
          find={
            reading
              ? {
                  label: labels.find,
                  onFind: () => view.reader.current?.find?.(),
                }
              : undefined
          }
          wrapLabel={reading ? labels.wrap : undefined}
        >
          {foldable.length > 1 && (
            <Dropdown.Section>
              <MoreMenu.Item
                icon={Fold}
                label={labels.fold}
                disabled={foldable.every(view.isCollapsed)}
                onClick={() => view.foldAll(foldable, true)}
              />
              <MoreMenu.Item
                icon={UnfoldVertical}
                label={labels.unfold}
                disabled={!foldable.some(view.isCollapsed)}
                onClick={() => view.foldAll(foldable, false)}
              />
            </Dropdown.Section>
          )}
          {menu && <Dropdown.Section>{menu}</Dropdown.Section>}
        </CodeMenu>
      )}
    </>
  );
}
