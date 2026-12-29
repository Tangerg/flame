import { basename } from "@/lib/path";

export interface FileRef {
  path: string;
  line: number;
  column: number;
}

type RefSegment = string | FileRef;

const FILE_EXT = new Set([
  "ts",
  "tsx",
  "js",
  "jsx",
  "mjs",
  "cjs",
  "go",
  "py",
  "rs",
  "java",
  "kt",
  "kts",
  "c",
  "cc",
  "cpp",
  "cxx",
  "h",
  "hpp",
  "cs",
  "rb",
  "php",
  "swift",
  "scala",
  "sh",
  "bash",
  "zsh",
  "md",
  "mdx",
  "json",
  "jsonc",
  "yaml",
  "yml",
  "toml",
  "ini",
  "env",
  "sql",
  "html",
  "htm",
  "css",
  "scss",
  "sass",
  "less",
  "vue",
  "svelte",
  "txt",
  "log",
  "proto",
  "gradle",
  "xml",
  "gql",
  "graphql",
  "tf",
  "lua",
  "dart",
  "ex",
  "exs",
  "clj",
  "hs",
  "ml",
  "pl",
  "r",
  "mod",
  "sum",
  "lock",
  "cfg",
  "conf",
]);

const FILE_PATH_CHARACTERS = String.raw`\p{L}\p{M}\p{N}._/-`;
const NON_BARE_FILE_CHARACTER = new RegExp(String.raw`[^${FILE_PATH_CHARACTERS}]`, "u");
const QUOTED_FILE_MENTION = /^@"((?:[^"\\]|\\["\\])+)"$/u;
const FILE_MENTION = /(?<!\S)@(?:"(?:[^"\\]|\\["\\])+"|\S+)/gu;

const TOKEN = new RegExp(
  String.raw`(?<![@${FILE_PATH_CHARACTERS}])([${FILE_PATH_CHARACTERS}]+)(?::(\d+))?(?::(\d+))?`,
  "gu",
);

const INLINE_ADDRESS = new RegExp(
  String.raw`^([${FILE_PATH_CHARACTERS}]+):([0-9]+)(?::([0-9]+)|-([0-9]+))?$`,
  "u",
);

const WORKSPACE_FILE_HREF = /^([^?#]+)#L([0-9]+)(?:-L([0-9]+))?$/;
const INVALID_FILE_HREF_SEGMENT = /[/:\\\p{Cc}]/u;

const HAS_LETTER = /\p{L}/u;
const HAS_ASCII_LETTER = /[A-Za-z]/;

const ROOTED = /^\.{0,2}\//;
const RELATIVE = /^\.{1,2}\//;

function hasFileExtension(name: string): boolean {
  const dot = name.lastIndexOf(".");
  if (dot <= 0 || dot === name.length - 1) return false;
  return FILE_EXT.has(name.slice(dot + 1).toLowerCase());
}

function isFileRef(path: string): boolean {
  if (path.startsWith("//")) return false;
  if (!path.includes("/")) return hasFileExtension(path);
  if (!HAS_LETTER.test(path)) return false;
  const segments = path.split("/").filter(Boolean);
  return ROOTED.test(path) || segments.length >= 3 || hasFileExtension(segments.at(-1) ?? "");
}

// Prose has no marker. Writers name products like files ("Node.js"), join alternatives with
// slashes ("DATA/HEADERS", "增/删/改") and write URL paths ("/api/v1"), and a bare name is
// ambiguous in a monorepo. A prose reference needs a directory or a line, and a path without
// an extension needs explicit relative syntax.
function isProseFileRef(path: string, hasLine: boolean): boolean {
  if (!isFileRef(path)) return false;
  if (!path.includes("/")) return hasLine;
  if (hasFileExtension(path.slice(path.lastIndexOf("/") + 1))) return true;
  return RELATIVE.test(path) && HAS_ASCII_LETTER.test(path);
}

function isBareFileMention(path: string): boolean {
  return !NON_BARE_FILE_CHARACTER.test(path) && isFileRef(path);
}

export function formatWorkspaceFileMention(path: string): string {
  if (isBareFileMention(path)) return `@${path}`;
  return `@"${path.replace(/["\\]/g, (char) => `\\${char}`)}"`;
}

export function workspaceFileMentionLabel(path: string): string {
  return `@${basename(path)}`;
}

export function parseWorkspaceFileMention(token: string): string | null {
  const quoted = QUOTED_FILE_MENTION.exec(token);
  if (quoted?.[0] === token) return quoted[1]!.replace(/\\(["\\])/g, "$1");
  if (!token.startsWith("@")) return null;
  const path = token.slice(1);
  return isBareFileMention(path) ? path : null;
}

/** Text, and the files mentioned in it the way a draft writes them. */
export function splitWorkspaceFileMentions(text: string): (string | { path: string })[] {
  const parts: (string | { path: string })[] = [];
  let last = 0;
  for (const { 0: token, index } of text.matchAll(FILE_MENTION)) {
    const path = parseWorkspaceFileMention(token);
    if (path === null || formatWorkspaceFileMention(path) !== token) continue;
    if (index > last) parts.push(text.slice(last, index));
    parts.push({ path });
    last = index + token.length;
  }
  if (last < text.length) parts.push(text.slice(last));
  return parts;
}

export function parseFileRefs(text: string): RefSegment[] {
  const out: RefSegment[] = [];
  let last = 0;
  for (const m of text.matchAll(TOKEN)) {
    const rawPath = m[1]!;
    const path = m[2] || /\/\.{1,2}$/.test(rawPath) ? rawPath : rawPath.replace(/\.+$/, "");
    if (!isProseFileRef(path, m[2] !== undefined)) continue;
    const start = m.index;
    if (start > last) out.push(text.slice(last, start));
    out.push({ path, line: m[2] ? Number(m[2]) : 0, column: m[3] ? Number(m[3]) : 0 });
    last = start + m[0].length - (rawPath.length - path.length);
  }
  if (last < text.length) out.push(text.slice(last));
  return out.length > 0 ? out : [text];
}

function isPositiveFilePosition(value: number): boolean {
  return Number.isSafeInteger(value) && value > 0;
}

function parseLineRangeStart(first: string | undefined, last: string | undefined): number | null {
  const line = Number(first);
  if (!isPositiveFilePosition(line)) return null;
  if (last !== undefined) {
    const endLine = Number(last);
    if (!isPositiveFilePosition(endLine) || endLine < line) return null;
  }
  return line;
}

export function parseInlineFileRef(value: string): FileRef | null {
  const match = INLINE_ADDRESS.exec(value);
  if (!match || match[0] !== value) return null;
  const [, path, lineText, columnText, endText] = match;
  if (!path || !isFileRef(path)) return null;

  const line = parseLineRangeStart(lineText, endText);
  const column = columnText === undefined ? 0 : Number(columnText);
  if (line === null || (columnText !== undefined && !isPositiveFilePosition(column))) return null;
  return { path, line, column };
}

export function parseWorkspaceFileHref(href: string): FileRef | null {
  const match = WORKSPACE_FILE_HREF.exec(href);
  if (!match || match[0] !== href) return null;
  const [, encodedPath, first, last] = match;
  const line = parseLineRangeStart(first, last);
  if (!encodedPath || line === null) return null;

  let segments: string[];
  try {
    segments = encodedPath.split("/").map(decodeURIComponent);
  } catch (error) {
    if (error instanceof URIError) return null;
    throw error;
  }
  if (segments.some((segment) => segment === ".." || INVALID_FILE_HREF_SEGMENT.test(segment))) {
    return null;
  }

  const pathname = segments.join("/");
  const path = pathname.startsWith("./") ? pathname.slice(2) : pathname;
  if (!path || path.startsWith("/") || !isFileRef(pathname)) return null;
  return { path, line, column: 0 };
}

/** Prose references omit unspecified positions. A quoted range has explicit endpoints. */
export function formatFileRef(ref: FileRef, endLine?: number): string {
  if (ref.line <= 0 && endLine === undefined) return ref.path;
  const suffix =
    endLine !== undefined && endLine !== ref.line
      ? `-${endLine}`
      : ref.column > 0
        ? `:${ref.column}`
        : "";
  return `${ref.path}:${ref.line}${suffix}`;
}
