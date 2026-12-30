import type { ComponentPropsWithRef, ReactNode } from "react";
import { ButtonPrimitive } from "./button-primitive";
import { FileIcon } from "./file-icon";
import { pathText } from "./file-path";

export type FileReferenceProps = Omit<
  ComponentPropsWithRef<"span">,
  "children" | "onClick"
> & {
  /** Decides the icon. */
  path: string;
  onOpen(origin: HTMLElement): void;
} & (
    | {
        /** How the text names the file. It stands with its icon, its name before its folders. */
        label: string;
        children?: undefined;
      }
    | {
        /** The author's own words for the file, which read as a link. */
        children: ReactNode;
        label?: undefined;
      }
  );

/** A file that a text speaks of. It opens with a press, and its words can be selected. */
export function FileReference({
  path,
  label,
  children,
  onOpen,
  ...props
}: FileReferenceProps) {
  const cut = label === undefined ? 0 : label.lastIndexOf("/") + 1;
  return (
    <ButtonPrimitive
      {...props}
      render={<span />}
      nativeButton={false}
      data-slot="file-reference"
      data-authored={label === undefined ? "" : undefined}
      onClick={(event) => {
        const origin = event.currentTarget;
        const selection = origin.ownerDocument.getSelection();
        // The press that ends a selection of these words does not open the file.
        const isSelecting =
          event.detail > 0 &&
          selection &&
          !selection.isCollapsed &&
          selection.containsNode(origin, true);
        if (!isSelecting) onOpen(origin);
      }}
    >
      {label === undefined ? (
        children
      ) : (
        <>
          <span data-slot="file-reference-icon">
            <FileIcon path={path} />
          </span>
          {pathText(label.slice(0, cut))}
          <span data-slot="file-reference-name">{label.slice(cut)}</span>
        </>
      )}
    </ButtonPrimitive>
  );
}
