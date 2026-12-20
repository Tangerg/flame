import { fileKind, type FileKind } from "@/lib/fileKind";
import { basename, fileExtension } from "@/lib/path";
import { iconGlyph, type IconName } from "@/ui/icons/icon";

const KIND_ICON: Record<FileKind, IconName> = {
  image: "file-image",
  document: "file-text",
  code: "file-code",
  file: "file",
};

const FILENAME_ICON: ReadonlyMap<string, IconName> = new Map([
  ["readme", "file-text"],
  ["license", "file-text"],
  ["changelog", "file-text"],
  [".gitignore", "file-list"],
  ["go.mod", "file-list"],
  ["go.sum", "file-list"],
  ["go.work", "file-list"],
  ["go.work.sum", "file-list"],
]);

const EXTENSION_ICON: ReadonlyMap<string, IconName> = new Map([
  ["diff", "file-diff"],
  ["patch", "file-diff"],
  ["sh", "file-terminal"],
  ["bash", "file-terminal"],
  ["zsh", "file-terminal"],
  ["fish", "file-terminal"],
  ["ksh", "file-terminal"],
  ["ps1", "file-terminal"],
  ["bat", "file-terminal"],
  ["cmd", "file-terminal"],
  ["pdf", "file-pdf"],
  ["zip", "file-archive"],
  ["tar", "file-archive"],
  ["gz", "file-archive"],
  ["tgz", "file-archive"],
  ["bz2", "file-archive"],
  ["xz", "file-archive"],
  ["7z", "file-archive"],
  ["rar", "file-archive"],
  ["mp3", "file-music"],
  ["wav", "file-music"],
  ["ogg", "file-music"],
  ["flac", "file-music"],
  ["m4a", "file-music"],
  ["aac", "file-music"],
  ["opus", "file-music"],
  ["mp4", "file-video"],
  ["webm", "file-video"],
  ["mov", "file-video"],
  ["mkv", "file-video"],
  ["avi", "file-video"],
  ["m4v", "file-video"],
  ["csv", "file-spreadsheet"],
  ["tsv", "file-spreadsheet"],
  ["xls", "file-spreadsheet"],
  ["xlsx", "file-spreadsheet"],
  ["ods", "file-spreadsheet"],
  ["json", "file-braces"],
  ["jsonc", "file-braces"],
  ["json5", "file-braces"],
  ["jsonl", "file-braces"],
  ["ndjson", "file-braces"],
]);

export function fileIconName(path: string): IconName {
  return (
    FILENAME_ICON.get(basename(path).toLowerCase()) ??
    EXTENSION_ICON.get(fileExtension(path)) ??
    KIND_ICON[fileKind(path)]
  );
}

export function fileIconGlyph(path: string) {
  return iconGlyph(fileIconName(path));
}
