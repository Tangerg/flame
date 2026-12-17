import { ButtonPrimitive } from "@flame/ui";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { createContext, Fragment, use, type ReactNode, type RefObject } from "react";
import { openWorkspaceFile } from "@/features/workspace/public/navigation";
import { fileIconName, Icon } from "@/ui/index";
import {
  parseWorkspaceFileMention,
  workspaceFileMentionLabel,
} from "@/features/agent/public/fileRefs";

interface FileReferencePresentation {
  origin: RefObject<HTMLElement | null>;
  onOpen: () => void;
}

export const FileReferencePresentationContext = createContext<FileReferencePresentation | null>(
  null,
);

export function FileRefLink({
  path,
  line,
  label,
  children,
  title,
}: {
  path: string;
  line: number;
  title?: string;
} & ({ label: string; children?: never } | { label?: never; children: ReactNode })) {
  const workspaceAccess = useWorkspace();

  const presentation = use(FileReferencePresentationContext);
  const isMention = label !== undefined && parseWorkspaceFileMention(label) === path;
  return (
    <ButtonPrimitive
      render={<span />}
      nativeButton={false}
      data-slot="file-reference"
      data-file-reference-authored-label={label === undefined ? "" : undefined}
      data-markdown-copy={isMention ? "file-mention" : undefined}
      data-markdown-copy-text={isMention ? label : undefined}
      title={title ?? (isMention ? path : undefined)}
      aria-label={label}
      onClick={(event) => {
        const selection = event.currentTarget.ownerDocument.getSelection();
        if (
          event.detail > 0 &&
          selection &&
          !selection.isCollapsed &&
          selection.containsNode(event.currentTarget, true)
        )
          return;
        openWorkspaceFile(
          workspaceAccess,
          path,
          line,
          presentation?.origin.current ?? event.currentTarget,
        );
        presentation?.onOpen();
      }}
    >
      {label === undefined ? (
        children
      ) : (
        <>
          <Icon name={fileIconName(path)} size="sm" />
          {(isMention ? workspaceFileMentionLabel(path) : label)
            .split("/")
            .map((segment, index, segments) => (
              <Fragment key={index}>
                {index > 0 && "/"}
                {index > 0 && (index > 1 || !label.startsWith("/")) && <wbr />}
                {index === segments.length - 1 ? (
                  <span data-slot="file-reference-name">{segment}</span>
                ) : (
                  segment
                )}
              </Fragment>
            ))}
        </>
      )}
    </ButtonPrimitive>
  );
}
