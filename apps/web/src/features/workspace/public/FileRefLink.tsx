import { FileReference } from "@flame/ui";
import { useWorkspace } from "./workspace";
import { createContext, use, type ReactNode, type RefObject } from "react";
import { openWorkspaceFile } from "./navigation";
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
  const open = (origin: HTMLElement) => {
    openWorkspaceFile(workspaceAccess, path, line, presentation?.origin.current ?? origin);
    presentation?.onOpen();
  };
  if (label === undefined) {
    return (
      <FileReference path={path} title={title} onOpen={open}>
        {children}
      </FileReference>
    );
  }
  const isMention = parseWorkspaceFileMention(label) === path;
  return (
    <FileReference
      path={path}
      label={isMention ? workspaceFileMentionLabel(path) : label}
      aria-label={label}
      title={title ?? (isMention ? path : undefined)}
      data-markdown-copy={isMention ? "file-mention" : undefined}
      data-markdown-copy-text={isMention ? label : undefined}
      onOpen={open}
    />
  );
}
