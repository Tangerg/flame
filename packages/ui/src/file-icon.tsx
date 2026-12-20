import { File, Folder, FolderOpen, Link } from "@flame/icons/react";
import { createContext, use } from "react";
import { Icon, type IconGlyph } from "./font-scale";
import type { IconSize } from "./icon-scale";

// The host owns file recognition, including its language registry.
export const FileIconContext = createContext<(path: string) => IconGlyph>(
  () => File,
);

export function FileIcon({
  path,
  type = "file",
  expanded,
  size = "sm",
  className,
}: {
  path: string;
  type?: "file" | "dir" | "symlink";
  expanded?: boolean;
  size?: IconSize;
  className?: string;
}) {
  const fileGlyph = use(FileIconContext);
  const glyph =
    type === "dir"
      ? expanded
        ? FolderOpen
        : Folder
      : type === "symlink"
        ? Link
        : fileGlyph(path);
  return <Icon glyph={glyph} size={size} className={className} />;
}
